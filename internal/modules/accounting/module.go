// Package accounting — módulo de reportes de ventas (read-only, mirror de Loyverse).
package accounting

import (
	"context"
	"fmt"
	"time"

	charm "github.com/charmbracelet/log"

	"fito/internal/agent"
	agentllm "fito/internal/agent/llm"
)

// santiagoLoc es la zona horaria del negocio. Los receipts de Loyverse se almacenan
// en UTC, pero los límites de fecha que manda el LLM son en hora local Santiago.
// Sin la conversión, ventas nocturnas (>21:00 Santiago = >00:00 UTC del día siguiente)
// quedan fuera del rango y los totales no coinciden con Loyverse web.
var santiagoLoc *time.Location

func init() {
	var err error
	santiagoLoc, err = time.LoadLocation("America/Santiago")
	if err != nil {
		santiagoLoc = time.FixedZone("CLT", -4*60*60)
	}
}

// toUTCBounds convierte dos fechas YYYY-MM-DD (en zona Santiago) a strings RFC3339 UTC
// listos para un BETWEEN en SQLite. until se extiende hasta el último segundo del día.
func toUTCBounds(sinceDate, untilDate string) (since, until string, err error) {
	s, err := time.ParseInLocation("2006-01-02", sinceDate, santiagoLoc)
	if err != nil {
		return "", "", fmt.Errorf("fecha 'since' inválida %q: %w", sinceDate, err)
	}
	u, err := time.ParseInLocation("2006-01-02", untilDate, santiagoLoc)
	if err != nil {
		return "", "", fmt.Errorf("fecha 'until' inválida %q: %w", untilDate, err)
	}
	u = u.Add(24*time.Hour - time.Second) // 23:59:59 Santiago
	return s.UTC().Format(time.RFC3339), u.UTC().Format(time.RFC3339), nil
}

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
			Description: "Resumen de ventas en un período: ventas brutas, reembolsos, ventas netas y contadores. " +
				"since y until en formato YYYY-MM-DD (hora local Santiago). Solo boletas DONE.",
			Parameters: []agentllm.ParamDef{
				{Name: "since", Type: "string", Description: "Fecha de inicio en formato YYYY-MM-DD."},
				{Name: "until", Type: "string", Description: "Fecha de fin en formato YYYY-MM-DD (incluye todo el día)."},
				{Name: "category_id", Type: "string", Description: "ID de categoría para filtrar el resumen a los productos de esa categoría. Si se omite, incluye todas las categorías."},
			},
			Required: []string{"since", "until"},
		},
		{
			Name: "get_product_sales",
			Description: "Top productos por unidades vendidas en un período. " +
				"since y until en formato YYYY-MM-DD (hora local Santiago). Solo boletas DONE.",
			Parameters: []agentllm.ParamDef{
				{Name: "since", Type: "string", Description: "Fecha de inicio en formato YYYY-MM-DD."},
				{Name: "until", Type: "string", Description: "Fecha de fin en formato YYYY-MM-DD (incluye todo el día)."},
				{Name: "limit", Type: "integer", Description: "Máximo de productos a retornar. Default 20."},
				{Name: "category_id", Type: "string", Description: "ID de categoría para filtrar. Si se omite, retorna todos los productos."},
			},
			Required: []string{"since", "until"},
		},
		{
			Name: "get_category_sales",
			Description: "Ventas agrupadas por categoría en un período. " +
				"since y until en formato YYYY-MM-DD (hora local Santiago). Solo boletas DONE.",
			Parameters: []agentllm.ParamDef{
				{Name: "since", Type: "string", Description: "Fecha de inicio en formato YYYY-MM-DD."},
				{Name: "until", Type: "string", Description: "Fecha de fin en formato YYYY-MM-DD (incluye todo el día)."},
			},
			Required: []string{"since", "until"},
		},
	}
}

func (m *Module) Read(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	sinceRaw, _ := args["since"].(string)
	untilRaw, _ := args["until"].(string)

	// Convertir fechas locales Santiago → UTC para comparación correcta con
	// los timestamps UTC almacenados en la DB. Sin esto, ventas nocturnas
	// (>21:00 Santiago = >00:00 UTC del día siguiente) quedan fuera del rango.
	since, until, err := toUTCBounds(sinceRaw, untilRaw)
	if err != nil {
		return nil, fmt.Errorf("accounting: %w", err)
	}

	switch tool {
	case "get_sales_summary":
		categoryID, _ := args["category_id"].(string)
		if categoryID != "" {
			return m.querySalesSummaryByCategory(ctx, since, until, categoryID)
		}
		return m.querySalesSummary(ctx, since, until)

	case "get_product_sales":
		limit := 20
		if v, ok := args["limit"].(float64); ok && v > 0 {
			limit = int(v)
		}
		categoryID, _ := args["category_id"].(string)
		return m.queryProductSales(ctx, since, until, limit, categoryID)

	case "get_category_sales":
		return m.queryCategorySales(ctx, since, until)
	}
	return nil, fmt.Errorf("accounting: herramienta desconocida %q", tool)
}

// ── queries ───────────────────────────────────────────────────────────────────

func (m *Module) querySalesSummary(ctx context.Context, since, until string) (map[string]any, error) {
	// Separamos SALE y REFUND para calcular ventas netas = gross - refunds,
	// igual que Loyverse web. COALESCE(receipt_date, created_at) garantiza
	// compatibilidad con registros viejos sin receipt_date.
	const q = `
SELECT
    COUNT(CASE WHEN receipt_type = 'SALE'   THEN 1 END)                                   AS sales_count,
    COUNT(CASE WHEN receipt_type = 'REFUND' THEN 1 END)                                   AS refund_count,
    COALESCE(SUM(CASE WHEN receipt_type = 'SALE'   THEN total_money_int ELSE 0 END), 0)   AS gross_sales_int,
    COALESCE(SUM(CASE WHEN receipt_type = 'REFUND' THEN total_money_int ELSE 0 END), 0)   AS refunds_int
FROM receipts
WHERE status = 'DONE'
    AND COALESCE(receipt_date, created_at) BETWEEN ? AND ?`

	var salesCount, refundCount int
	var grossSalesInt, refundsInt int64
	if err := m.db.QueryRowContext(ctx, q, since, until).
		Scan(&salesCount, &refundCount, &grossSalesInt, &refundsInt); err != nil {
		return nil, fmt.Errorf("get_sales_summary: %w", err)
	}
	netSalesInt := grossSalesInt - refundsInt

	return map[string]any{
		"since":        since,
		"until":        until,
		"sales_count":  salesCount,
		"refund_count": refundCount,
		"gross_sales":  centsToString(grossSalesInt),
		"refunds":      centsToString(refundsInt),
		"net_sales":    centsToString(netSalesInt),
	}, nil
}

func (m *Module) querySalesSummaryByCategory(ctx context.Context, since, until, categoryID string) (map[string]any, error) {
	const q = `
SELECT
    COUNT(DISTINCT r.id)                                                              AS sales_count,
    CAST(SUM(CAST(json_extract(li.value, '$.quantity') AS REAL) * i.price_int) AS INTEGER) AS gross_sales_int
FROM receipts r,
    json_each(r.line_items_json) li
JOIN items i ON i.id = json_extract(li.value, '$.item_id')
WHERE r.status = 'DONE'
    AND r.receipt_type = 'SALE'
    AND COALESCE(r.receipt_date, r.created_at) BETWEEN ? AND ?
    AND i.category_id = ?`

	var salesCount int
	var grossSalesInt int64
	if err := m.db.QueryRowContext(ctx, q, since, until, categoryID).
		Scan(&salesCount, &grossSalesInt); err != nil {
		return nil, fmt.Errorf("get_sales_summary by category: %w", err)
	}

	return map[string]any{
		"since":        since,
		"until":        until,
		"category_id":  categoryID,
		"sales_count":  salesCount,
		"refund_count": 0,
		"gross_sales":  centsToString(grossSalesInt),
		"refunds":      "0",
		"net_sales":    centsToString(grossSalesInt),
		"note":         "refunds_not_filtered",
	}, nil
}

func (m *Module) queryProductSales(ctx context.Context, since, until string, limit int, categoryID string) (map[string]any, error) {
	base := `
SELECT
    i.name                                                                           AS product_name,
    i.id                                                                             AS product_id,
    SUM(CAST(json_extract(li.value, '$.quantity') AS REAL))                         AS total_qty,
    CAST(SUM(CAST(json_extract(li.value, '$.quantity') AS REAL) * i.price_int) AS INTEGER) AS revenue_int
FROM receipts r,
    json_each(r.line_items_json) li
JOIN items i ON i.id = json_extract(li.value, '$.item_id')
WHERE r.status = 'DONE'
    AND r.receipt_type = 'SALE'
    AND COALESCE(r.receipt_date, r.created_at) BETWEEN ? AND ?`

	var q string
	var queryArgs []any
	if categoryID != "" {
		q = base + `
    AND i.category_id = ?
GROUP BY i.id, i.name
ORDER BY total_qty DESC
LIMIT ?`
		queryArgs = []any{since, until, categoryID, limit}
	} else {
		q = base + `
GROUP BY i.id, i.name
ORDER BY total_qty DESC
LIMIT ?`
		queryArgs = []any{since, until, limit}
	}

	rows, err := m.db.QueryContext(ctx, q, queryArgs...)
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
	result := map[string]any{"products": products, "total": len(products), "since": since, "until": until}
	if categoryID != "" {
		result["category_id"] = categoryID
	}
	return result, nil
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
    AND r.receipt_type = 'SALE'
    AND COALESCE(r.receipt_date, r.created_at) BETWEEN ? AND ?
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
