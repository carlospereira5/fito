package shifts

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

func (m *Module) queryShifts(ctx context.Context, since, until string) (map[string]any, error) {
	const q = `
SELECT id, opened_at, closed_at,
    expected_cash_int, actual_cash_int, paid_in_int, paid_out_int
FROM shifts
WHERE opened_at BETWEEN ? AND ?
ORDER BY opened_at DESC`

	rows, err := m.db.QueryContext(ctx, q, since, until)
	if err != nil {
		return nil, fmt.Errorf("get_shifts: %w", err)
	}
	defer rows.Close()

	var shifts []map[string]any
	for rows.Next() {
		var id, openedAt string
		var closedAt sql.NullString
		var expectedCashInt, actualCashInt, paidInInt, paidOutInt int64

		if err := rows.Scan(&id, &openedAt, &closedAt,
			&expectedCashInt, &actualCashInt, &paidInInt, &paidOutInt); err != nil {
			return nil, fmt.Errorf("get_shifts scan: %w", err)
		}
		sh := map[string]any{
			"id":            id,
			"opened_at":     parseTS(openedAt).Format("2006-01-02 15:04"),
			"closed_at":     nil,
			"expected_cash": centsToString(expectedCashInt),
			"actual_cash":   centsToString(actualCashInt),
			"paid_in":       centsToString(paidInInt),
			"paid_out":      centsToString(paidOutInt),
		}
		if closedAt.Valid {
			sh["closed_at"] = parseTS(closedAt.String).Format("2006-01-02 15:04")
		}
		shifts = append(shifts, sh)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get_shifts rows: %w", err)
	}
	return map[string]any{"shifts": shifts, "total": len(shifts)}, nil
}

func (m *Module) queryShiftDetail(ctx context.Context, shiftID string) (map[string]any, error) {
	const qShift = `
SELECT id, opened_at, closed_at,
    starting_cash_int, cash_payments_int, cash_refunds_int,
    paid_in_int, paid_out_int, expected_cash_int, actual_cash_int
FROM shifts WHERE id = ?`

	var id, openedAt string
	var closedAt sql.NullString
	var startingCashInt, cashPaymentsInt, cashRefundsInt int64
	var paidInInt, paidOutInt, expectedCashInt, actualCashInt int64

	if err := m.db.QueryRowContext(ctx, qShift, shiftID).Scan(
		&id, &openedAt, &closedAt,
		&startingCashInt, &cashPaymentsInt, &cashRefundsInt,
		&paidInInt, &paidOutInt, &expectedCashInt, &actualCashInt,
	); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("get_shift_detail: turno %q no encontrado", shiftID)
		}
		return nil, fmt.Errorf("get_shift_detail: %w", err)
	}

	result := map[string]any{
		"id":            id,
		"opened_at":     parseTS(openedAt).Format("2006-01-02 15:04"),
		"closed_at":     nil,
		"starting_cash": centsToString(startingCashInt),
		"cash_payments": centsToString(cashPaymentsInt),
		"cash_refunds":  centsToString(cashRefundsInt),
		"paid_in":       centsToString(paidInInt),
		"paid_out":      centsToString(paidOutInt),
		"expected_cash": centsToString(expectedCashInt),
		"actual_cash":   centsToString(actualCashInt),
	}

	if closedAt.Valid {
		result["closed_at"] = parseTS(closedAt.String).Format("2006-01-02 15:04")

		// Ventas calculadas desde nuestros receipts en la ventana del turno.
		const qSales = `
SELECT
    COUNT(CASE WHEN receipt_type = 'SALE'   THEN 1 END) AS sales_count,
    COUNT(CASE WHEN receipt_type = 'REFUND' THEN 1 END) AS refund_count,
    COALESCE(SUM(CASE WHEN receipt_type = 'SALE'   THEN total_money_int ELSE 0 END), 0) AS gross_int,
    COALESCE(SUM(CASE WHEN receipt_type = 'REFUND' THEN total_money_int ELSE 0 END), 0) AS refunds_int
FROM receipts
WHERE status = 'DONE'
    AND COALESCE(receipt_date, created_at) BETWEEN ? AND ?`

		var salesCount, refundCount int
		var grossInt, refundsInt int64
		if err := m.db.QueryRowContext(ctx, qSales, openedAt, closedAt.String).
			Scan(&salesCount, &refundCount, &grossInt, &refundsInt); err != nil {
			return nil, fmt.Errorf("get_shift_detail sales: %w", err)
		}
		result["sales"] = map[string]any{
			"sales_count":  salesCount,
			"refund_count": refundCount,
			"gross_sales":  centsToString(grossInt),
			"refunds":      centsToString(refundsInt),
			"net_sales":    centsToString(grossInt - refundsInt),
		}
	}

	return result, nil
}

func (m *Module) queryShiftPayments(ctx context.Context, shiftID string) (map[string]any, error) {
	var paymentsJSON string
	if err := m.db.QueryRowContext(ctx,
		`SELECT payments_json FROM shifts WHERE id = ?`, shiftID,
	).Scan(&paymentsJSON); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("list_shift_payments: turno %q no encontrado", shiftID)
		}
		return nil, fmt.Errorf("list_shift_payments: %w", err)
	}

	var raw []paymentTypeEntry
	if err := json.Unmarshal([]byte(paymentsJSON), &raw); err != nil {
		raw = nil
	}

	payments := make([]map[string]any, 0, len(raw))
	for _, p := range raw {
		payments = append(payments, map[string]any{
			"payment_type_id": p.PaymentTypeID,
			"money_amount":    centsToString(p.MoneyAmount),
		})
	}
	return map[string]any{"shift_id": shiftID, "payments": payments, "total": len(payments)}, nil
}
