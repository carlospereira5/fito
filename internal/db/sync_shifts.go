package db

import (
	"context"
	"encoding/json"
	"fmt"

	"fito/internal/loyverse"
)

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
