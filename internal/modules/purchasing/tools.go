package purchasing

import agentllm "fito/internal/agent/llm"

func (m *Module) ReadTools() []agentllm.ToolDef {
	return []agentllm.ToolDef{
		{
			Name: "get_purchase_recommendation",
			Description: "Calcula recomendación de compra basada en ventas de las últimas 2 semanas. " +
				"Muestra promedio semanal, stock actual y cuánto comprar para cubrir N semanas. " +
				"Usar cuando el usuario pida recomendación de compra, qué pedir al proveedor, o cuánto stock necesita.",
			Parameters: []agentllm.ParamDef{
				{Name: "product_name", Type: "string", Description: "Nombre parcial del producto (búsqueda LIKE). Al menos uno de product_name o category_name es requerido."},
				{Name: "category_name", Type: "string", Description: "Nombre de la categoría para filtrar (búsqueda case-insensitive). Al menos uno de product_name o category_name es requerido."},
				{Name: "weeks_coverage", Type: "integer", Description: "Semanas de cobertura deseadas. Default: 1."},
			},
			Required: []string{},
		},
	}
}
