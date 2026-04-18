// Package accounting — módulo de reportes de ventas (read-only, mirror de Loyverse).
package accounting

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	charm "github.com/charmbracelet/log"

	"fito/internal/agent"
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

func (m *Module) PromptSection(_ context.Context, _ string) string { return "" }

// resolveCategoryID devuelve categoryID directamente si está presente.
// Si solo hay category_name, hace lookup en la DB. Si no se encuentra, retorna error descriptivo.
func (m *Module) resolveCategoryID(ctx context.Context, args map[string]any) (string, error) {
	if id, _ := args["category_id"].(string); id != "" {
		return id, nil
	}
	name, _ := args["category_name"].(string)
	if name == "" {
		return "", nil
	}
	var id string
	err := m.db.QueryRowContext(ctx,
		`SELECT id FROM categories WHERE LOWER(name) = LOWER(?)`, name,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("categoría %q no encontrada", name)
	}
	if err != nil {
		return "", fmt.Errorf("resolving category name: %w", err)
	}
	return id, nil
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
		categoryID, err := m.resolveCategoryID(ctx, args)
		if err != nil {
			return nil, fmt.Errorf("accounting: %w", err)
		}
		if categoryID != "" {
			return m.querySalesSummaryByCategory(ctx, since, until, categoryID)
		}
		return m.querySalesSummary(ctx, since, until)

	case "get_product_sales":
		limit := 20
		if v, ok := args["limit"].(float64); ok && v > 0 {
			limit = int(v)
		}
		categoryID, err := m.resolveCategoryID(ctx, args)
		if err != nil {
			return nil, fmt.Errorf("accounting: %w", err)
		}
		return m.queryProductSales(ctx, since, until, limit, categoryID)

	case "get_category_sales":
		return m.queryCategorySales(ctx, since, until)
	}
	return nil, fmt.Errorf("accounting: herramienta desconocida %q", tool)
}
