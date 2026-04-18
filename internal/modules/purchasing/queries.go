package purchasing

// purchaseRecommendationQuery retorna la query SQL para calcular recomendación de compra.
// filterClause es una cláusula AND adicional para filtrar por producto o categoría.
// Los valores de stock_int se dividen por 100 en Go, no aquí, para mantener la convención
// de que toda conversión de centavos ocurre en la capa de aplicación.
func purchaseRecommendationQuery(filterClause string) string {
	return `
SELECT
    i.id,
    i.name,
    c.name AS category_name,
    COALESCE(SUM(CAST(json_extract(li.value, '$.quantity') AS REAL)), 0) AS sold_14d,
    i.stock_int
FROM items i
LEFT JOIN categories c ON c.id = i.category_id
LEFT JOIN receipts r ON (
    r.receipt_type = 'SALE'
    AND r.status = 'DONE'
    AND r.receipt_date >= datetime('now', '-14 days')
)
LEFT JOIN json_each(r.line_items_json) li ON json_extract(li.value, '$.item_id') = i.id
WHERE 1=1
    ` + filterClause + `
GROUP BY i.id, i.name, c.name, i.stock_int
ORDER BY sold_14d DESC`
}
