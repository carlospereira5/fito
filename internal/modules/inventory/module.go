// Package inventory — módulo de consulta de inventario (read-only, mirror de Loyverse).
package inventory

import (
	"context"
	"fmt"
	"time"

	charm "github.com/charmbracelet/log"

	"fito/internal/agent"
	agentllm "fito/internal/agent/llm"
	"fito/internal/domain"
)

// Module permite consultar stock y ventas de productos del catálogo de Loyverse.
// Solo lectura — las modificaciones de inventario se hacen en el POS.
type Module struct {
	catalog domain.LoyverseRepository
	db      agent.PortDB
	logger  *charm.Logger
}

func New() *Module { return &Module{} }

func (m *Module) Name() string     { return "inventory" }
func (m *Module) Schema() []string { return nil }

func (m *Module) Init(deps agent.PortDeps) error {
	m.catalog = deps.Catalog
	m.db = deps.DB
	m.logger = deps.Logger
	return nil
}

// PromptSection — el inventario es de consulta bajo demanda, no necesita contexto fijo.
func (m *Module) PromptSection(_ context.Context, _ string) string { return "" }

// ── Read tools ────────────────────────────────────────────────────────────────

func (m *Module) ReadTools() []agentllm.ToolDef {
	return []agentllm.ToolDef{
		{
			Name:        "search_products",
			Description: "Busca productos en el catálogo por nombre (búsqueda parcial, insensible a mayúsculas).",
			Parameters: []agentllm.ParamDef{
				{Name: "query", Type: "string", Description: "Texto a buscar en el nombre del producto."},
			},
			Required: []string{"query"},
		},
		{
			Name:        "get_product_stock",
			Description: "Retorna el stock actual de un producto específico por su ID de Loyverse.",
			Parameters: []agentllm.ParamDef{
				{Name: "product_id", Type: "string", Description: "ID del producto en Loyverse (UUID)."},
			},
			Required: []string{"product_id"},
		},
		{
			Name: "get_units_sold",
			Description: "Retorna las unidades vendidas de un producto en un período. " +
				"since y until en formato YYYY-MM-DD (hora local Santiago).",
			Parameters: []agentllm.ParamDef{
				{Name: "product_id", Type: "string", Description: "ID del producto en Loyverse."},
				{Name: "since", Type: "string", Description: "Fecha de inicio en formato YYYY-MM-DD."},
				{Name: "until", Type: "string", Description: "Fecha de fin en formato YYYY-MM-DD (incluye todo el día)."},
			},
			Required: []string{"product_id", "since", "until"},
		},
	}
}

func (m *Module) Read(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	switch tool {
	case "search_products":
		query, _ := args["query"].(string)
		items, err := m.catalog.SearchItems(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("search_products: %w", err)
		}
		return map[string]any{"products": marshalItems(items), "total": len(items)}, nil

	case "get_product_stock":
		productID, _ := args["product_id"].(string)
		item, err := m.catalog.GetItemByID(ctx, productID)
		if err != nil {
			return nil, fmt.Errorf("get_product_stock: %w", err)
		}
		return marshalItem(item), nil

	case "get_units_sold":
		productID, _ := args["product_id"].(string)
		sinceRaw, _ := args["since"].(string)
		untilRaw, _ := args["until"].(string)
		since, until, err := toUTCBounds(sinceRaw, untilRaw)
		if err != nil {
			return nil, fmt.Errorf("get_units_sold: %w", err)
		}
		return m.queryUnitsSold(ctx, productID, since, until)
	}
	return nil, fmt.Errorf("inventory: herramienta desconocida %q", tool)
}

// queryUnitsSold suma las cantidades vendidas de un producto usando json_each sobre
// la columna line_items_json. Solo considera recibos con status = 'DONE'.
func (m *Module) queryUnitsSold(ctx context.Context, productID, since, until string) (map[string]any, error) {
	const q = `
SELECT
    i.name,
    COALESCE(SUM(CAST(json_extract(li.value, '$.quantity') AS REAL)), 0) AS total_qty
FROM receipts r,
    json_each(r.line_items_json) li
JOIN items i ON i.id = json_extract(li.value, '$.item_id')
WHERE r.status = 'DONE'
    AND r.receipt_date BETWEEN ? AND ?
    AND i.id = ?
GROUP BY i.id, i.name`

	row := m.db.QueryRowContext(ctx, q, since, until, productID)

	var productName string
	var totalQty float64
	if err := row.Scan(&productName, &totalQty); err != nil {
		// Si no hay ventas en el período, retornar cero en lugar de error.
		item, lookupErr := m.catalog.GetItemByID(ctx, productID)
		if lookupErr != nil {
			return nil, fmt.Errorf("get_units_sold: producto %q no encontrado", productID)
		}
		return map[string]any{
			"product_id":   productID,
			"product_name": item.Name,
			"units_sold":   0,
			"since":        since,
			"until":        until,
		}, nil
	}

	return map[string]any{
		"product_id":   productID,
		"product_name": productName,
		"units_sold":   totalQty,
		"since":        since,
		"until":        until,
	}, nil
}

// ── helpers ───────────────────────────────────────────────────────────────────

// toUTCBounds convierte fechas YYYY-MM-DD (Santiago) a RFC3339 UTC para queries SQLite.
// until se extiende al último segundo del día para cubrir ventas nocturnas.
func toUTCBounds(sinceDate, untilDate string) (since, until string, err error) {
	loc, locErr := time.LoadLocation("America/Santiago")
	if locErr != nil {
		loc = time.FixedZone("CLT", -4*60*60)
	}
	s, err := time.ParseInLocation("2006-01-02", sinceDate, loc)
	if err != nil {
		return "", "", fmt.Errorf("fecha 'since' inválida %q: %w", sinceDate, err)
	}
	u, err := time.ParseInLocation("2006-01-02", untilDate, loc)
	if err != nil {
		return "", "", fmt.Errorf("fecha 'until' inválida %q: %w", untilDate, err)
	}
	u = u.Add(24*time.Hour - time.Second)
	return s.UTC().Format(time.RFC3339), u.UTC().Format(time.RFC3339), nil
}

func marshalItem(i domain.Item) map[string]any {
	return map[string]any{
		"id":          i.ID,
		"name":        i.Name,
		"category_id": i.CategoryID,
		"cost":        i.Cost.StringFixed(0),
		"price":       i.Price.StringFixed(0),
		"stock":       i.Stock.String(),
	}
}

func marshalItems(items []domain.Item) []map[string]any {
	out := make([]map[string]any, len(items))
	for i, item := range items {
		out[i] = marshalItem(item)
	}
	return out
}
