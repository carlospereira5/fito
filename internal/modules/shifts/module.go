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
			Description: "Lista turnos en un rango de fechas. " +
				"since y until en formato YYYY-MM-DD (hora local Santiago). " +
				"Retorna cada turno con sus totales financieros del shift de Loyverse.",
			Parameters: []agentllm.ParamDef{
				{Name: "since", Type: "string", Description: "Fecha de inicio en formato YYYY-MM-DD."},
				{Name: "until", Type: "string", Description: "Fecha de fin en formato YYYY-MM-DD (incluye todo el día)."},
			},
			Required: []string{"since", "until"},
		},
		{
			Name: "get_shift_detail",
			Description: "Detalle completo de un turno: todos los campos financieros de Loyverse " +
				"más validación contra boletas cuando el turno está cerrado.",
			Parameters: []agentllm.ParamDef{
				{Name: "shift_id", Type: "string", Description: "ID del turno."},
			},
			Required: []string{"shift_id"},
		},
		{
			Name:        "list_shift_payments",
			Description: "Lista todos los movimientos de caja (cash movements) de un turno.",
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
SELECT
    id,
    opened_at,
    closed_at,
    gross_sales_int,
    net_sales_int,
    actual_cash_int,
    expected_cash_int,
    paid_out_int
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
		var grossSalesInt, netSalesInt, actualCashInt, expectedCashInt, paidOutInt int64

		if err := rows.Scan(&id, &openedAt, &closedAt, &grossSalesInt, &netSalesInt,
			&actualCashInt, &expectedCashInt, &paidOutInt); err != nil {
			return nil, fmt.Errorf("get_shifts scan: %w", err)
		}

		sh := map[string]any{
			"id":            id,
			"opened_at":     parseTS(openedAt).Format("2006-01-02 15:04"),
			"closed_at":     nil,
			"gross_sales":   centsToString(grossSalesInt),
			"net_sales":     centsToString(netSalesInt),
			"actual_cash":   centsToString(actualCashInt),
			"expected_cash": centsToString(expectedCashInt),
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
SELECT
    id, opened_at, closed_at,
    starting_cash_int, cash_payments_int, cash_refunds_int,
    paid_in_int, paid_out_int,
    expected_cash_int, actual_cash_int,
    gross_sales_int, refunds_int, discounts_int, net_sales_int,
    payments_json
FROM shifts WHERE id = ?`

	var id, openedAt string
	var closedAt sql.NullString
	var startingCashInt, cashPaymentsInt, cashRefundsInt int64
	var paidInInt, paidOutInt int64
	var expectedCashInt, actualCashInt int64
	var grossSalesInt, refundsInt, discountsInt, netSalesInt int64
	var paymentsJSON string

	if err := m.db.QueryRowContext(ctx, qShift, shiftID).Scan(
		&id, &openedAt, &closedAt,
		&startingCashInt, &cashPaymentsInt, &cashRefundsInt,
		&paidInInt, &paidOutInt,
		&expectedCashInt, &actualCashInt,
		&grossSalesInt, &refundsInt, &discountsInt, &netSalesInt,
		&paymentsJSON,
	); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("get_shift_detail: turno %q no encontrado", shiftID)
		}
		return nil, fmt.Errorf("get_shift_detail: %w", err)
	}

	var rawPayments []paymentTypeEntry
	if err := json.Unmarshal([]byte(paymentsJSON), &rawPayments); err != nil {
		rawPayments = nil
	}
	paymentsBreakdown := make([]map[string]any, 0, len(rawPayments))
	for _, p := range rawPayments {
		paymentsBreakdown = append(paymentsBreakdown, map[string]any{
			"payment_type_id": p.PaymentTypeID,
			"money_amount":    centsToString(p.MoneyAmount),
		})
	}

	result := map[string]any{
		"id":                 id,
		"opened_at":          parseTS(openedAt).Format("2006-01-02 15:04"),
		"closed_at":          nil,
		"starting_cash":      centsToString(startingCashInt),
		"cash_payments":      centsToString(cashPaymentsInt),
		"cash_refunds":       centsToString(cashRefundsInt),
		"paid_in":            centsToString(paidInInt),
		"paid_out":           centsToString(paidOutInt),
		"expected_cash":      centsToString(expectedCashInt),
		"actual_cash":        centsToString(actualCashInt),
		"gross_sales":        centsToString(grossSalesInt),
		"refunds":            centsToString(refundsInt),
		"discounts":          centsToString(discountsInt),
		"net_sales":          centsToString(netSalesInt),
		"payments_breakdown": paymentsBreakdown,
	}

	if closedAt.Valid {
		result["closed_at"] = parseTS(closedAt.String).Format("2006-01-02 15:04")

		const qReceipts = `
SELECT COUNT(*), COALESCE(SUM(total_money_int), 0)
FROM receipts
WHERE status = 'DONE' AND receipt_type = 'SALE'
AND COALESCE(receipt_date, created_at) BETWEEN ? AND ?`

		var receiptCount int
		var receiptTotalInt int64
		if err := m.db.QueryRowContext(ctx, qReceipts, openedAt, closedAt.String).
			Scan(&receiptCount, &receiptTotalInt); err != nil {
			return nil, fmt.Errorf("get_shift_detail receipts: %w", err)
		}
		result["validation"] = map[string]any{
			"loyverse_gross_sales":   centsToString(grossSalesInt),
			"calculated_gross_sales": centsToString(receiptTotalInt),
			"match":                  grossSalesInt == receiptTotalInt,
			"receipt_count":          receiptCount,
		}
	}

	return result, nil
}

func (m *Module) queryShiftPayments(ctx context.Context, shiftID string) (map[string]any, error) {
	const q = `
SELECT id, type, money_amount_int, comment, created_at
FROM payments
WHERE shift_id = ?
ORDER BY created_at`

	rows, err := m.db.QueryContext(ctx, q, shiftID)
	if err != nil {
		return nil, fmt.Errorf("list_shift_payments: %w", err)
	}
	defer rows.Close()

	var payments []map[string]any
	for rows.Next() {
		var id int64
		var pType, createdAt string
		var amountInt int64
		var comment string

		if err := rows.Scan(&id, &pType, &amountInt, &comment, &createdAt); err != nil {
			return nil, fmt.Errorf("list_shift_payments scan: %w", err)
		}
		payments = append(payments, map[string]any{
			"id":           id,
			"type":         pType,
			"money_amount": centsToString(amountInt),
			"comment":      comment,
			"created_at":   parseTS(createdAt).Format("2006-01-02 15:04"),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list_shift_payments rows: %w", err)
	}
	return map[string]any{"shift_id": shiftID, "payments": payments, "total": len(payments)}, nil
}
