package accounting

import (
	"context"
	"fmt"
)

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
