package shifts

import agentllm "fito/internal/agent/llm"

func (m *Module) ReadTools() []agentllm.ToolDef {
	return []agentllm.ToolDef{
		{
			Name: "get_shifts",
			Description: "Lista turnos en un rango de fechas con sus datos de caja. " +
				"since y until en formato YYYY-MM-DD (hora local Santiago).",
			Parameters: []agentllm.ParamDef{
				{Name: "since", Type: "string", Description: "Fecha de inicio en formato YYYY-MM-DD."},
				{Name: "until", Type: "string", Description: "Fecha de fin en formato YYYY-MM-DD (incluye todo el día)."},
			},
			Required: []string{"since", "until"},
		},
		{
			Name: "get_shift_detail",
			Description: "Detalle completo de un turno: datos de caja (efectivo esperado, real, movimientos) " +
				"y resumen de ventas calculado desde nuestras boletas.",
			Parameters: []agentllm.ParamDef{
				{Name: "shift_id", Type: "string", Description: "ID del turno."},
			},
			Required: []string{"shift_id"},
		},
		{
			Name:        "list_shift_payments",
			Description: "Lista el desglose de pagos por tipo de medio de pago de un turno (efectivo, tarjeta, etc.).",
			Parameters: []agentllm.ParamDef{
				{Name: "shift_id", Type: "string", Description: "ID del turno."},
			},
			Required: []string{"shift_id"},
		},
	}
}
