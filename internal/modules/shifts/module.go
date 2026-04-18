// Package shifts — módulo de turnos (read-only, mirror de Loyverse).
package shifts

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	charm "github.com/charmbracelet/log"

	"fito/internal/agent"
	agentllm "fito/internal/agent/llm"
)

var santiagoLoc *time.Location

func init() {
	var err error
	santiagoLoc, err = time.LoadLocation("America/Santiago")
	if err != nil {
		santiagoLoc = time.FixedZone("CLT", -4*60*60)
	}
}

func toUTCBounds(sinceDate, untilDate string) (since, until string, err error) {
	s, err := time.ParseInLocation("2006-01-02", sinceDate, santiagoLoc)
	if err != nil {
		return "", "", fmt.Errorf("fecha 'since' inválida %q: %w", sinceDate, err)
	}
	u, err := time.ParseInLocation("2006-01-02", untilDate, santiagoLoc)
	if err != nil {
		return "", "", fmt.Errorf("fecha 'until' inválida %q: %w", untilDate, err)
	}
	u = u.Add(24*time.Hour - time.Second)
	return s.UTC().Format(time.RFC3339), u.UTC().Format(time.RFC3339), nil
}

func parseTS(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func centsToString(cents int64) string {
	return fmt.Sprintf("%d", cents/100)
}

// paymentTypeEntry es el shape del JSON almacenado en shifts.payments_json.
// MoneyAmount está en centavos (toCents aplicado al hacer upsert).
type paymentTypeEntry struct {
	PaymentTypeID string `json:"payment_type_id"`
	MoneyAmount   int64  `json:"money_amount"`
}

// Module provee consultas de turnos directamente desde el mirror SQLite.
type Module struct {
	db     agent.PortDB
	logger *charm.Logger
}

func New() *Module { return &Module{} }

func (m *Module) Name() string     { return "shifts" }
func (m *Module) Schema() []string { return nil }

func (m *Module) Init(deps agent.PortDeps) error {
	m.db = deps.DB
	m.logger = deps.Logger
	return nil
}

func (m *Module) PromptSection(_ context.Context, _ string) string { return "" }

// ── Read tools ────────────────────────────────────────────────────────────────

func (m *Module) ReadTools() []agentllm.ToolDef {
	return []agentllm.ToolDef{
		{
			Name: "get_shifts",
			Description: "Lista turnos en un rango de fechas con sus datos de caja. " +
				"since y until en formato YYYY-MM-DD (hora local Santiago).",
			Parameters: []agentllm.ParamDef{
				{Name: "since", Type: "string", Description: "Fecha de inicio en formato YYYY-MM-DD."},
				{Name: "until", Type: "string", Description: "Fecha de fin en formato YYYY-MM-DD (incluye todo el día)."},
			},
			Required: []string{"since", "until"},
		},
		{
			Name: "get_shift_detail",
			Description: "Detalle completo de un turno: datos de caja (efectivo esperado, real, movimientos) " +
				"y resumen de ventas calculado desde nuestras boletas.",
			Parameters: []agentllm.ParamDef{
				{Name: "shift_id", Type: "string", Description: "ID del turno."},
			},
			Required: []string{"shift_id"},
		},
		{
			Name:        "list_shift_payments",
			Description: "Lista el desglose de pagos por tipo de medio de pago de un turno (efectivo, tarjeta, etc.).",
			Parameters: []agentllm.ParamDef{
				{Name: "shift_id", Type: "string", Description: "ID del turno."},
			},
			Required: []string{"shift_id"},
		},
	}
}

func (m *Module) Read(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	switch tool {
	case "get_shifts":
		sinceRaw, _ := args["since"].(string)
		untilRaw, _ := args["until"].(string)
		since, until, err := toUTCBounds(sinceRaw, untilRaw)
		if err != nil {
			return nil, fmt.Errorf("shifts: %w", err)
		}
		return m.queryShifts(ctx, since, until)

	case "get_shift_detail":
		shiftID, _ := args["shift_id"].(string)
		return m.queryShiftDetail(ctx, shiftID)

	case "list_shift_payments":
		shiftID, _ := args["shift_id"].(string)
		return m.queryShiftPayments(ctx, shiftID)
	}
	return nil, fmt.Errorf("shifts: herramienta desconocida %q", tool)
}

// ── queries ───────────────────────────────────────────────────────────────────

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
	// Datos de caja del shift (solo lo que no se puede calcular desde receipts).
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
		"id":             id,
		"opened_at":      parseTS(openedAt).Format("2006-01-02 15:04"),
		"closed_at":      nil,
		"starting_cash":  centsToString(startingCashInt),
		"cash_payments":  centsToString(cashPaymentsInt),
		"cash_refunds":   centsToString(cashRefundsInt),
		"paid_in":        centsToString(paidInInt),
		"paid_out":       centsToString(paidOutInt),
		"expected_cash":  centsToString(expectedCashInt),
		"actual_cash":    centsToString(actualCashInt),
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
	// Leer payments_json directamente del shift en lugar de una tabla separada.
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
