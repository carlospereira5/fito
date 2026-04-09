package db

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"fito/internal/loyverse"

	"github.com/shopspring/decimal"
)

const timeFormat = time.RFC3339

// UpsertCategories inserta o actualiza el catálogo de categorías desde Loyverse.
func (s *SQLite) UpsertCategories(ctx context.Context, cats []loyverse.Category) error {
	if len(cats) == 0 {
		return nil
	}
	tx, err := s.Db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := `INSERT INTO categories (id, name) VALUES (?, ?)
	      ON CONFLICT(id) DO UPDATE SET name = excluded.name`
	for _, c := range cats {
		if _, err := tx.ExecContext(ctx, q, c.ID, c.Name); err != nil {
			return fmt.Errorf("db: upsert category %s: %w", c.ID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.cache.invalidate()
	return nil
}

// UpsertItems inserta o actualiza el catálogo de items desde Loyverse.
// Usa item.Cost para el costo de compra y Variant[0].DefaultPrice para el precio de venta.
// No toca la columna stock — se actualiza por separado con UpsertStockLevels.
func (s *SQLStore) UpsertItems(ctx context.Context, items []loyverse.Item) error {
	if len(items) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := `INSERT INTO items (id, name, category_id, cost_int, price_int, stock)
	      VALUES (?, ?, ?, ?, ?, 0)
	      ON CONFLICT(id) DO UPDATE SET
	      name = excluded.name,
	      category_id = excluded.category_id,
	      cost_int = excluded.cost_int,
	      price_int = excluded.price_int`
	for _, item := range items {
		costInt := toCents(decimal.NewFromFloat(item.Cost))
		priceInt := int64(0)
		if len(item.Variants) > 0 && item.Variants[0].DefaultPrice > 0 {
			priceInt = toCents(decimal.NewFromFloat(item.Variants[0].DefaultPrice))
		}
		if _, err := tx.ExecContext(ctx, q, item.ID, item.ItemName, item.CategoryID, costInt, priceInt); err != nil {
			s.logger.Error("Error en upsert de ítem", "item_id", item.ID, "err", err)
			return fmt.Errorf("db: upsert item %s: %w", item.ID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.cache.invalidate()
	return nil
}

// UpsertStockLevels actualiza el stock de cada ítem a partir de los niveles de inventario.
// Requiere los items para construir internamente el mapa variantID → itemID.
func (s *SQLStore) UpsertStockLevels(ctx context.Context, items []loyverse.Item, levels []loyverse.InventoryLevel) error {
	if len(levels) == 0 {
		return nil
	}
	varToItem := make(map[string]string, len(items))
	for _, it := range items {
		for _, v := range it.Variants {
			varToItem[v.VariantID] = it.ID
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := `UPDATE items SET stock = ? WHERE id = ?`
	for _, lvl := range levels {
		itemID, ok := varToItem[lvl.VariantID]
		if !ok {
			continue // Variante sin item mapeado (ej: item eliminado)
		}
		if _, err := tx.ExecContext(ctx, q, lvl.InStock, itemID); err != nil {
			return fmt.Errorf("db: update stock item %s: %w", itemID, err)
		}
	}
	// Limpiar negativos residuales: items sin tracking en Loyverse pueden quedar
	// con stock negativo del estado anterior. 0 es el valor correcto para items sin seguimiento.
	if _, err := tx.ExecContext(ctx, "UPDATE items SET stock = 0 WHERE stock < 0"); err != nil {
		return fmt.Errorf("db: reset negative stock: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.cache.invalidate()
	return nil
}

// UpsertReceipts inserta o actualiza recibos. Guarda line_items_json para el motor FIFO.
func (s *SQLStore) UpsertReceipts(ctx context.Context, receipts []loyverse.Receipt) error {
	if len(receipts) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := `INSERT INTO receipts (id, receipt_type, status, total_money_int, line_items_json, created_at, receipt_date)
	      VALUES (?, ?, ?, ?, ?, ?, ?)
	      ON CONFLICT(id) DO UPDATE SET
	      receipt_type    = excluded.receipt_type,
	      status          = excluded.status,
	      total_money_int = excluded.total_money_int,
	      line_items_json = excluded.line_items_json,
	      created_at      = excluded.created_at,
	      receipt_date    = excluded.receipt_date`
	for _, r := range receipts {
		moneyInt := toCents(decimal.NewFromFloat(r.TotalMoney))
		status := r.Status
		if status == "" {
			status = "DONE" // fallback defensivo si Loyverse omite el campo
		}
		// receipt_date es el tiempo real de la transacción.
		// Para ventas online es igual a created_at; para offline es el momento real del POS.
		receiptDate := r.ReceiptDate
		if receiptDate.IsZero() {
			receiptDate = r.CreatedAt
		}
		liJSON, err := json.Marshal(r.LineItems)
		if err != nil {
			return fmt.Errorf("db: marshal line items receipt %s: %w", r.ReceiptNumber, err)
		}
		if _, err := tx.ExecContext(ctx, q, r.ReceiptNumber, r.ReceiptType, status, moneyInt, string(liJSON), r.CreatedAt.Format(timeFormat), receiptDate.UTC().Format(timeFormat)); err != nil {
			s.logger.Error("Error en upsert de receipt", "receipt_id", r.ReceiptNumber, "err", err)
			return fmt.Errorf("db: upsert receipt %s: %w", r.ReceiptNumber, err)
		}
	}
	return tx.Commit()
}

// UpsertShifts inserta o actualiza los turnos de caja.
func (s *SQLStore) UpsertShifts(ctx context.Context, shifts []loyverse.Shift) error {
	if len(shifts) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := `INSERT INTO shifts (id, opened_at, closed_at, paid_out_int)
	      VALUES (?, ?, ?, ?)
	      ON CONFLICT(id) DO UPDATE SET
	      opened_at    = excluded.opened_at,
	      closed_at    = excluded.closed_at,
	      paid_out_int = excluded.paid_out_int`
	for _, sh := range shifts {
		paidOutInt := toCents(decimal.NewFromFloat(sh.PaidOut))
		var closedAt *string
		if !sh.ClosedAt.IsZero() {
			s := sh.ClosedAt.Format(timeFormat)
			closedAt = &s
		}
		if _, err := tx.ExecContext(ctx, q, sh.ID, sh.OpenedAt.Format(timeFormat), closedAt, paidOutInt); err != nil {
			return fmt.Errorf("db: upsert shift %s: %w", sh.ID, err)
		}
	}
	return tx.Commit()
}
