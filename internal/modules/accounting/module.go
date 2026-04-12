// Package accounting — módulo de reportes de ventas (read-only, mirror de Loyverse).
package accounting

import (
	"context"
	"fmt"

	charm "github.com/charmbracelet/log"

	"fito/internal/agent"
	agentllm "fito/internal/agent/llm"
)

// Module provee reportes de ventas aggregados directamente desde el mirror SQLite.
// Todas las queries usan json_each para descomponer line_items_json sin cargar
// los recibos en memoria Go.
type Module struct {
	db     agent.PortDB
	logger *charm.Logger
}

func New() *Module { return &Module{} }

func (m *Module) Name() string     { return "accounting" }
func (m *Module) Schema() []string { return nil }

func (m *Module) Init(deps agent.PortDeps) error {
	m.db = deps.DB
	m.logger = deps.Logger
	return nil
}

// PromptSection — los reportes son de consulta bajo demanda, no necesitan contexto fijo.
func (m *Module) PromptSection(_ context.Context, _ string) string { return "" }

// ── Read tools ────────────────────────────────────────────────────────────────

func (m *Module) ReadTools() []agentllm.ToolDef {
	return []agentllm.ToolDef{
		{
			Name: "get_sales_summary",
			Description: "Resumen de ventas en un período: total recaudado, cantidad de boletas y ticket promedio. " +
				"since y until en RFC3339 (ej: 2026-01-01T00:00:00Z). Solo considera boletas DONE.",
			Parameters: []agentllm.ParamDef{
				{Name: "since", Type: "string", Description: "Inicio del período en RFC3339."},
				{Name: "until", Type: "string", Description: "Fin del período en RFC3339."},
			},
			Required: []string{"since", "until"},
		},
		{
			Name: "get_product_sales",
			Description: "Top productos por unidades vendidas en un período, con ingresos estimados (qty × precio actual). " +
				"since y until en RFC3339. Solo boletas DONE.",
			Parameters: []agentllm.ParamDef{
				{Name: "since", Type: "string", Description: "Inicio del período en RFC3339."},
				{Name: "until", Type: "string", Description: "Fin del período en RFC3339."},
				{Name: "limit", Type: "integer", Description: "Máximo de productos a retornar. Default 20."},
			},
			Required: []string{"since", "until"},
		},
		{
			Name: "get_category_sales",
			Description: "Ventas agrupadas por categoría en un período: unidades vendidas e ingresos estimados. " +
				"since y until en RFC3339. Solo boletas DONE.",
			Parameters: []agentllm.ParamDef{
				{Name: "since", Type: "string", Description: "Inicio del período en RFC3339."},
				{Name: "until", Type: "string", Description: "Fin del período en RFC3339."},
			},
			Required: []string{"since", "until"},
		},
	}
}

func (m *Module) Read(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	since, _ := args["since"].(string)
	until, _ := args["until"].(string)

	switch tool {
	case "get_sales_summary":
		return m.querySalesSummary(ctx, since, until)

	case "get_product_sales":
		limit := 20
		if v, ok := args["limit"].(float64); ok && v > 0 {
			limit = int(v)
		}
		return m.queryProductSales(ctx, since, until, limit)

	case "get_category_sales":
		return m.queryCategorySales(ctx, since, until)
	}
	return nil, fmt.Errorf("accounting: herramienta desconocida %q", tool)
}

// ── queries ───────────────────────────────────────────────────────────────────

func (m *Module) querySalesSummary(ctx context.Context, since, until string) (map[string]any, error) {
	const q = `
SELECT
    COUNT(*)                           AS total_receipts,
    COALESCE(SUM(total_money_int), 0)  AS total_revenue_int,
    COALESCE(AVG(total_money_int), 0)  AS avg_ticket_int
FROM receipts
WHERE status = 'DONE'
    AND receipt_date BETWEEN ? AND ?`

	var totalReceipts int
	var totalRevenueInt, avgTicketInt int64
	if err := m.db.QueryRowContext(ctx, q, since, until).
		Scan(&totalReceipts, &totalRevenueInt, &avgTicketInt); err != nil {
		return nil, fmt.Errorf("get_sales_summary: %w", err)
	}

	return map[string]any{
		"since":          since,
		"until":          until,
		"total_receipts": totalReceipts,
		"total_revenue":  centsToString(totalRevenueInt),
		"avg_ticket":     centsToString(avgTicketInt),
	}, nil
}

func (m *Module) queryProductSales(ctx context.Context, since, until string, limit int) (map[string]any, error) {
	const q = `
SELECT
    i.name                                                                           AS product_name,
    i.id                                                                             AS product_id,
    SUM(CAST(json_extract(li.value, '$.quantity') AS REAL))                         AS total_qty,
    CAST(SUM(CAST(json_extract(li.value, '$.quantity') AS REAL) * i.price_int) AS INTEGER) AS revenue_int
FROM receipts r,
    json_each(r.line_items_json) li
JOIN items i ON i.id = json_extract(li.value, '$.item_id')
WHERE r.status = 'DONE'
    AND r.receipt_date BETWEEN ? AND ?
GROUP BY i.id, i.name
ORDER BY total_qty DESC
LIMIT ?`

	rows, err := m.db.QueryContext(ctx, q, since, until, limit)
	if err != nil {
		return nil, fmt.Errorf("get_product_sales: %w", err)
	}
	defer rows.Close()

	var products []map[string]any
	for rows.Next() {
		var name, id string
		var qty float64
		var revenueInt int64
		if err := rows.Scan(&name, &id, &qty, &revenueInt); err != nil {
			return nil, fmt.Errorf("get_product_sales scan: %w", err)
		}
		products = append(products, map[string]any{
			"product_id":   id,
			"product_name": name,
			"units_sold":   qty,
			"revenue":      centsToString(revenueInt),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get_product_sales rows: %w", err)
	}
	return map[string]any{"products": products, "total": len(products), "since": since, "until": until}, nil
}

func (m *Module) queryCategorySales(ctx context.Context, since, until string) (map[string]any, error) {
	const q = `
SELECT
    COALESCE(c.name, 'Sin categoría')                                                AS category,
    SUM(CAST(json_extract(li.value, '$.quantity') AS REAL))                          AS total_qty,
    CAST(SUM(CAST(json_extract(li.value, '$.quantity') AS REAL) * i.price_int) AS INTEGER) AS revenue_int
FROM receipts r,
    json_each(r.line_items_json) li
JOIN items i ON i.id = json_extract(li.value, '$.item_id')
LEFT JOIN categories c ON c.id = i.category_id
WHERE r.status = 'DONE'
    AND r.receipt_date BETWEEN ? AND ?
GROUP BY i.category_id
ORDER BY revenue_int DESC`

	rows, err := m.db.QueryContext(ctx, q, since, until)
	if err != nil {
		return nil, fmt.Errorf("get_category_sales: %w", err)
	}
	defer rows.Close()

	var categories []map[string]any
	for rows.Next() {
		var category string
		var qty float64
		var revenueInt int64
		if err := rows.Scan(&category, &qty, &revenueInt); err != nil {
			return nil, fmt.Errorf("get_category_sales scan: %w", err)
		}
		categories = append(categories, map[string]any{
			"category":   category,
			"units_sold": qty,
			"revenue":    centsToString(revenueInt),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get_category_sales rows: %w", err)
	}
	return map[string]any{"categories": categories, "total": len(categories), "since": since, "until": until}, nil
}

// centsToString convierte centavos a string de pesos (sin decimales para CLP).
func centsToString(cents int64) string {
	return fmt.Sprintf("%d", cents/100)
}
