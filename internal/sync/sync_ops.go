// Package sync — sync_ops.go contiene las operaciones concretas de sincronización.
// Separado de service.go para mantener el tamaño de archivos bajo 200 líneas.
package sync

import (
	"context"
	"time"
)

// syncCategories hace un full-sync del catálogo de categorías (API sin filtro de fechas).
func (s *Service) syncCategories(ctx context.Context) {
	cats, err := s.client.GetAllCategories(ctx)
	if err != nil {
		s.logger.Error("Error obteniendo categorías de Loyverse", "err", err)
		return
	}
	if err := s.store.UpsertCategories(ctx, cats); err != nil {
		s.logger.Error("Error guardando categorías en SQLite", "err", err)
		return
	}
	s.logger.Info("Categorías sincronizadas", "cantidad", len(cats))
}

// syncItemsAndStock hace un full-sync del catálogo y luego actualiza los niveles de stock.
// Items y niveles de inventario no tienen filtro de fecha en la API de Loyverse.
func (s *Service) syncItemsAndStock(ctx context.Context) {
	items, err := s.client.GetAllItems(ctx)
	if err != nil {
		s.logger.Error("Error obteniendo items de Loyverse", "err", err)
		return
	}
	if err := s.store.UpsertItems(ctx, items); err != nil {
		s.logger.Error("Error guardando items en SQLite", "err", err)
		return
	}
	levels, err := s.client.GetInventoryLevels(ctx)
	if err != nil {
		s.logger.Error("Error obteniendo niveles de inventario", "err", err)
		return
	}
	if err := s.store.UpsertStockLevels(ctx, items, levels); err != nil {
		s.logger.Error("Error actualizando stock en SQLite", "err", err)
		return
	}
	s.logger.Info("Items y stock sincronizados", "items", len(items), "niveles", len(levels))
}

// syncShifts sincroniza turnos de caja incrementalmente con ventana de solapamiento.
func (s *Service) syncShifts(ctx context.Context) {
	lastSync, err := s.store.GetLastSyncTime(ctx, "shifts")
	if err != nil {
		s.logger.Error("Error obteniendo cursor de turnos", "err", err)
		return
	}
	now := time.Now().UTC()

	// Solapamiento 24h + clamp para no exceder los 30 días de la API de Loyverse.
	thirtyDaysAgo := now.AddDate(0, 0, -30)
	since := lastSync.Add(-overlapWindow)
	if since.Before(thirtyDaysAgo) {
		since = thirtyDaysAgo
	}

	shifts, err := s.client.GetAllShifts(ctx, since, now)
	if err != nil {
		s.logger.Error("Error obteniendo turnos de Loyverse", "err", err)
		return
	}

	// Siempre avanzar el cursor, haya o no turnos nuevos.
	defer func() { _ = s.store.UpdateLastSyncTime(ctx, "shifts", now) }()

	if len(shifts) == 0 {
		return
	}
	if err := s.store.UpsertShifts(ctx, shifts); err != nil {
		s.logger.Error("Error guardando turnos en SQLite", "err", err)
		return
	}
	s.logger.Info("Turnos sincronizados", "cantidad", len(shifts))
}

// syncReceipts sincroniza recibos incrementalmente con ventana de solapamiento.
// Después de guardar, dispara el motor FIFO para items con stock potencialmente en 0.
func (s *Service) syncReceipts(ctx context.Context) {
	lastSync, err := s.store.GetLastSyncTime(ctx, "receipts")
	if err != nil {
		s.logger.Error("Error obteniendo cursor de recibos", "err", err)
		return
	}
	now := time.Now().UTC()

	// Solapamiento 24h + clamp para no exceder los 30 días de la API de Loyverse.
	thirtyDaysAgo := now.AddDate(0, 0, -30)
	since := lastSync.Add(-overlapWindow)
	if since.Before(thirtyDaysAgo) {
		since = thirtyDaysAgo
	}

	s.logger.Debug("Buscando recibos", "desde", since.Format(time.RFC3339))

	receipts, err := s.client.GetAllReceipts(ctx, since, now)
	if err != nil {
		s.logger.Error("Error obteniendo recibos de Loyverse", "err", err)
		return
	}

	// Cursor = now, no la fecha del último recibo (evita gaps si hay recibos desordenados).
	defer func() { _ = s.store.UpdateLastSyncTime(ctx, "receipts", now) }()

	if len(receipts) == 0 {
		s.logger.Debug("No hay recibos nuevos")
		return
	}

	if err := s.store.UpsertReceipts(ctx, receipts); err != nil {
		s.logger.Error("Error guardando recibos en SQLite", "err", err)
		return
	}
	s.logger.Info("Recibos sincronizados", "cantidad", len(receipts))

	// Gatillo FIFO: revisar items vendidos para detectar stock en 0 e inyectar lotes.
	soldItems := make(map[string]bool)
	for _, r := range receipts {
		if r.ReceiptType == "SALE" {
			for _, li := range r.LineItems {
				soldItems[li.ItemID] = true
			}
		}
	}
	for itemID := range soldItems {
		if err := s.fifo.InjectIfStockEmpty(ctx, itemID); err != nil {
			s.logger.Error("Error procesando lote FIFO", "item_id", itemID, "err", err)
		}
	}
	if len(soldItems) > 0 {
		s.logger.Debug("Gatillo FIFO ejecutado", "items_únicos", len(soldItems))
	}
}
