package db

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"fito/internal/loyverse"

	"github.com/shopspring/decimal"
)

// Helper para convertir decimal.Decimal a cents (int64) con redondeo bancario
func toCents(d decimal.Decimal) int64 {
	// Round(0) redondea al entero más cercano antes de extraer la parte entera
	return d.Mul(decimal.NewFromInt(100)).Round(0).IntPart()
}

// Helper para convertir cents (int64) a decimal.Decimal
func fromCents(i int64) decimal.Decimal {
	// Shift64 es más eficiente que Div(100) en esta librería
	return decimal.NewFromInt(i).Shift(-2)
}

const timeFormat = time.RFC3339

// parseTime parsea un string RFC3339 a time.Time. Retorna zero value si falla.
func parseTime(s string) (time.Time, error) {
	return time.Parse(timeFormat, s)
}

// UpsertCategories inserta o actualiza el catálogo de categorías desde Loyverse.
func (s *SQLite) UpsertCategories(ctx context.Context, cats []loyverse.Category) error {
	if len(cats) == 0 {
		return nil
	}
	query := `INSERT INTO categories (id, name) VALUES (?, ?)
	      ON CONFLICT(id) DO UPDATE SET name = excluded.name`
	for _, c := range cats {
		if _, err := s.Db.ExecContext(ctx, query, c.ID, c.Name); err != nil {
			return fmt.Errorf("db: upsert category %s: %w", c.ID, err)
		}
	}
	return nil
}

// UpsertItems inserta o actualiza el catálogo de items desde Loyverse.
// Usa item.Cost para el costo de compra y Variant[0].DefaultPrice para el precio de venta.
// No toca la columna stock_int — se actualiza por separado con UpsertStockLevels.
func (s *SQLite) UpsertItems(ctx context.Context, items []loyverse.Item) error {
	if len(items) == 0 {
		return nil
	}

	query := `INSERT INTO items (id, name, category_id, cost_int, price_int, stock_int)
	      VALUES (?, ?, ?, ?, ?, 0)
	      ON CONFLICT(id) DO UPDATE SET
	      name = excluded.name,
	      category_id = excluded.category_id,
	      cost_int = excluded.cost_int,
	      price_int = excluded.price_int`
	for _, item := range items {
		costInt := toCents(item.Cost)
		priceInt := int64(0)
		if len(item.Variants) > 0 && item.Variants[0].DefaultPrice.IsPositive() {
			priceInt = toCents(item.Variants[0].DefaultPrice)
		}
		if _, err := s.Db.ExecContext(ctx, query, item.ID, item.ItemName, item.CategoryID, costInt, priceInt); err != nil {
			s.Logger.Error("Error en upsert de ítem", "item_id", item.ID, "err", err)
			return fmt.Errorf("db: upsert item %s: %w", item.ID, err)
		}
	}
	return nil
}

// UpsertStockLevels actualiza el stock de cada ítem a partir de los niveles de inventario.
// Requiere los items para construir internamente el mapa variantID → itemID.
func (s *SQLite) UpsertStockLevels(ctx context.Context, items []loyverse.Item, levels []loyverse.InventoryLevel) error {
	if len(levels) == 0 {
		return nil
	}
	varToItem := make(map[string]string, len(items))
	for _, it := range items {
		for _, v := range it.Variants {
			varToItem[v.VariantID] = it.ID
		}
	}

	query := `UPDATE items SET stock_int = ? WHERE id = ?`
	for _, lvl := range levels {
		itemID, ok := varToItem[lvl.VariantID]
		if !ok {
			continue // Variante sin item mapeado (ej: item eliminado)
		}
		if _, err := s.Db.ExecContext(ctx, query, toCents(lvl.InStock), itemID); err != nil {
			return fmt.Errorf("db: update stock item %s: %w", itemID, err)
		}
	}
	// Limpiar negativos residuales: items sin tracking en Loyverse pueden quedar
	// con stock negativo del estado anterior. 0 es el valor correcto para items sin seguimiento.
	if _, err := s.Db.ExecContext(ctx, "UPDATE items SET stock_int = 0 WHERE stock_int < 0"); err != nil {
		return fmt.Errorf("db: reset negative stock: %w", err)
	}

	return nil
}

// UpsertReceipts inserta o actualiza recibos.
func (s *SQLite) UpsertReceipts(ctx context.Context, receipts []loyverse.Receipt) error {
	if len(receipts) == 0 {
		return nil
	}

	query := `INSERT INTO receipts (id, receipt_type, status, total_money_int, line_items_json, created_at, receipt_date)
	      VALUES (?, ?, ?, ?, ?, ?, ?)
	      ON CONFLICT(id) DO UPDATE SET
	      receipt_type    = excluded.receipt_type,
	      status          = excluded.status,
	      total_money_int = excluded.total_money_int,
	      line_items_json = excluded.line_items_json,
	      created_at      = excluded.created_at,
	      receipt_date    = excluded.receipt_date`
	for _, r := range receipts {
		moneyInt := toCents(r.TotalMoney)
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
		if _, err := s.Db.ExecContext(ctx, query, r.ReceiptNumber, r.ReceiptType, status, moneyInt, string(liJSON), r.CreatedAt.Format(timeFormat), receiptDate.UTC().Format(timeFormat)); err != nil {
			s.Logger.Error("Error en upsert de receipt", "receipt_id", r.ReceiptNumber, "err", err)
			return fmt.Errorf("db: upsert receipt %s: %w", r.ReceiptNumber, err)
		}
	}
	return nil
}

// UpsertShifts inserta o actualiza los turnos de caja.
func (s *SQLite) UpsertShifts(ctx context.Context, shifts []loyverse.Shift) error {
	if len(shifts) == 0 {
		return nil
	}

	query := `INSERT INTO shifts (
		id, opened_at, closed_at,
		starting_cash_int, cash_payments_int, cash_refunds_int,
		paid_in_int, paid_out_int, expected_cash_int, actual_cash_int,
		gross_sales_int, refunds_int, discounts_int, net_sales_int,
		payments_json
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(id) DO UPDATE SET
		opened_at         = excluded.opened_at,
		closed_at         = excluded.closed_at,
		starting_cash_int = excluded.starting_cash_int,
		cash_payments_int = excluded.cash_payments_int,
		cash_refunds_int  = excluded.cash_refunds_int,
		paid_in_int       = excluded.paid_in_int,
		paid_out_int      = excluded.paid_out_int,
		expected_cash_int = excluded.expected_cash_int,
		actual_cash_int   = excluded.actual_cash_int,
		gross_sales_int   = excluded.gross_sales_int,
		refunds_int       = excluded.refunds_int,
		discounts_int     = excluded.discounts_int,
		net_sales_int     = excluded.net_sales_int,
		payments_json     = excluded.payments_json`

	for _, sh := range shifts {
		var closedAt *string
		if !sh.ClosedAt.IsZero() {
			s := sh.ClosedAt.Format(timeFormat)
			closedAt = &s
		}

		paymentsJSON, err := json.Marshal(sh.Payments)
		if err != nil {
			paymentsJSON = []byte("[]")
		}

		if _, err := s.Db.ExecContext(ctx, query,
			sh.ID,
			sh.OpenedAt.Format(timeFormat),
			closedAt,
			toCents(sh.StartingCash),
			toCents(sh.CashPayments),
			toCents(sh.CashRefunds),
			toCents(sh.PaidIn),
			toCents(sh.PaidOut),
			toCents(sh.ExpectedCash),
			toCents(sh.ActualCash),
			toCents(sh.GrossSales),
			toCents(sh.Refunds),
			toCents(sh.Discounts),
			toCents(sh.NetSales),
			string(paymentsJSON),
		); err != nil {
			return fmt.Errorf("db: upsert shift %s: %w", sh.ID, err)
		}
	}
	return nil
}

func (s *SQLite) GetLastSyncTime(ctx context.Context, key string) (time.Time, error) {
	var lastStr string
	query := `SELECT last_sync_at FROM sync_meta WHERE key = ?`

	err := s.Db.QueryRowContext(ctx, query, key).Scan(&lastStr)
	if err != nil {
		return time.Now().UTC().AddDate(0, 0, -30), nil // primera corrida
	}
	t, err := time.Parse(timeFormat, lastStr)
	if err != nil {
		return time.Now().UTC().AddDate(0, 0, -30), nil
	}
	return t, nil
}

func (s *SQLite) UpdateLastSyncTime(ctx context.Context, key string, t time.Time) error {
	query := `INSERT INTO sync_meta (key, last_sync_at) VALUES (?, ?)
      ON CONFLICT(key) DO UPDATE SET last_sync_at = excluded.last_sync_at`

	_, err := s.Db.ExecContext(ctx, query, key, t.UTC().Format(timeFormat))
	if err != nil {
		s.Logger.Error("Error actualizando cursor de sync", "key", key, "err", err)
	}
	return err
}

func (s *SQLite) UpsertPayments(ctx context.Context, shifts []loyverse.Shift) error {
	query := `INSERT OR IGNORE INTO payments (shift_id, type, money_amount_int, comment, employee_id, created_at)
	VALUES (?, ?, ?, ?, ?, ?)
	`

	for _, sh := range shifts {
		for _, mv := range sh.CashMovements {
			if _, err := s.Db.ExecContext(ctx, query,
				sh.ID,
				mv.Type,
				toCents(mv.MoneyAmount),
				mv.Comment,
				mv.EmployeeID,
				mv.CreatedAt.UTC().Format(timeFormat),
			); err != nil {
				return fmt.Errorf("db: upsert payment shift %s: %w", sh.ID, err)
			}
		}
	}
	return nil
}
