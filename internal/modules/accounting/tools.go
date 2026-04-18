package accounting

import agentllm "fito/internal/agent/llm"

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
