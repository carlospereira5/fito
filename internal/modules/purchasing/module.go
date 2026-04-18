package purchasing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"

	charm "github.com/charmbracelet/log"

	"fito/internal/agent"
)

type Module struct {
	db     agent.PortDB
	logger *charm.Logger
}

func New() *Module { return &Module{} }

func (m *Module) Name() string     { return "purchasing" }
func (m *Module) Schema() []string { return nil }

func (m *Module) Init(deps agent.PortDeps) error {
	m.db = deps.DB
	m.logger = deps.Logger
	return nil
}

func (m *Module) PromptSection(_ context.Context, _ string) string { return "" }

func (m *Module) Read(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	switch tool {
	case "get_purchase_recommendation":
		return m.getPurchaseRecommendation(ctx, args)
	}
	return nil, fmt.Errorf("purchasing: herramienta desconocida %q", tool)
}

func (m *Module) getPurchaseRecommendation(ctx context.Context, args map[string]any) (map[string]any, error) {
	productName, _ := args["product_name"].(string)
	categoryName, _ := args["category_name"].(string)

	if productName == "" && categoryName == "" {
		return nil, fmt.Errorf("purchasing: se requiere product_name o category_name")
	}

	weeksCoverage := 1
	if v, ok := args["weeks_coverage"].(float64); ok && v > 0 {
		weeksCoverage = int(v)
	}

	q, queryArgs, err := m.buildQuery(ctx, productName, categoryName)
	if err != nil {
		return nil, err
	}

	rows, err := m.db.QueryContext(ctx, q, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("get_purchase_recommendation: %w", err)
	}
	defer rows.Close()

	var items []map[string]any
	for rows.Next() {
		var id, name string
		var catName sql.NullString
		var sold14d float64
		var stockInt int64

		if err := rows.Scan(&id, &name, &catName, &sold14d, &stockInt); err != nil {
			return nil, fmt.Errorf("get_purchase_recommendation scan: %w", err)
		}

		stockCurrent := float64(stockInt) / 100.0

		if sold14d == 0 && stockCurrent == 0 {
			continue
		}

		weeklyAvg := sold14d / 2.0
		needed := weeklyAvg * float64(weeksCoverage)
		toBuy := math.Ceil(needed) - stockCurrent
		if toBuy < 0 {
			toBuy = 0
		}
		sufficient := toBuy == 0

		cat := ""
		if catName.Valid {
			cat = catName.String
		}

		items = append(items, map[string]any{
			"name":          name,
			"category":      cat,
			"sold_14d":      sold14d,
			"weekly_avg":    weeklyAvg,
			"stock_current": stockCurrent,
			"to_buy":        toBuy,
			"sufficient":    sufficient,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get_purchase_recommendation rows: %w", err)
	}

	m.logger.Info("Recomendación de compra calculada", "items", len(items), "weeks_coverage", weeksCoverage)

	return map[string]any{
		"weeks_coverage": weeksCoverage,
		"period_days":    14,
		"items":          items,
	}, nil
}

// buildQuery arma la query SQL y sus argumentos según los filtros provistos.
// La resolución de category_name a ID se hace aquí para centralizar el acceso a DB.
func (m *Module) buildQuery(ctx context.Context, productName, categoryName string) (string, []any, error) {
	var filterClause string
	var queryArgs []any

	switch {
	case categoryName != "":
		var categoryID string
		err := m.db.QueryRowContext(ctx,
			`SELECT id FROM categories WHERE LOWER(name) = LOWER(?)`, categoryName,
		).Scan(&categoryID)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, fmt.Errorf("categoría %q no encontrada", categoryName)
		}
		if err != nil {
			return "", nil, fmt.Errorf("resolving category name: %w", err)
		}
		filterClause = "AND i.category_id = ?"
		queryArgs = []any{categoryID}

	case productName != "":
		filterClause = "AND LOWER(i.name) LIKE LOWER('%' || ? || '%')"
		queryArgs = []any{productName}
	}

	q := purchaseRecommendationQuery(filterClause)
	return q, queryArgs, nil
}
