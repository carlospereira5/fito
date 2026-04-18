package db

import (
	"context"
	"encoding/json"
	"fmt"

	"fito/internal/loyverse"
)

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
			status = "DONE"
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
		if _, err := s.Db.ExecContext(ctx, query,
			r.ReceiptNumber, r.ReceiptType, status, moneyInt, string(liJSON),
			r.CreatedAt.Format(timeFormat), receiptDate.UTC().Format(timeFormat),
		); err != nil {
			s.Logger.Error("Error en upsert de receipt", "receipt_id", r.ReceiptNumber, "err", err)
			return fmt.Errorf("db: upsert receipt %s: %w", r.ReceiptNumber, err)
		}
	}
	return nil
}
