package debts

import agentllm "fito/internal/agent/llm"

func (m *Module) ReadTools() []agentllm.ToolDef {
	return []agentllm.ToolDef{
		{
			Name:        "get_all_debts",
			Description: "Retorna todas las deudas. Estado puede ser PENDING, PARTIAL o PAID.",
		},
		{
			Name:        "get_debt_by_id",
			Description: "Retorna una deuda específica con su detalle completo.",
			Parameters: []agentllm.ParamDef{
				{Name: "id", Type: "integer", Description: "ID de la deuda."},
			},
			Required: []string{"id"},
		},
		{
			Name:        "get_debts_by_user",
			Description: "Retorna todas las deudas asociadas a un usuario.",
			Parameters: []agentllm.ParamDef{
				{Name: "user_id", Type: "integer", Description: "ID del usuario."},
			},
			Required: []string{"user_id"},
		},
		{
			Name:        "get_debt_payments",
			Description: "Retorna el historial de pagos de una deuda.",
			Parameters: []agentllm.ParamDef{
				{Name: "debt_id", Type: "integer", Description: "ID de la deuda."},
			},
			Required: []string{"debt_id"},
		},
	}
}

func (m *Module) WriteTools() []agentllm.ToolDef {
	return []agentllm.ToolDef{
		{
			Name:        "create_debt",
			Description: "Registra una nueva deuda para un usuario. amount en pesos (CLP enteros).",
			Parameters: []agentllm.ParamDef{
				{Name: "user_id", Type: "integer", Description: "ID del usuario deudor."},
				{Name: "name", Type: "string", Description: "Nombre o concepto de la deuda (ej: 'Préstamo personal')."},
				{Name: "amount", Type: "number", Description: "Monto total de la deuda en pesos CLP."},
				{Name: "description", Type: "string", Description: "Descripción opcional con más detalle."},
			},
			Required: []string{"user_id", "name", "amount"},
		},
		{
			Name:        "add_debt_payment",
			Description: "Registra un pago parcial o total sobre una deuda. amount en pesos CLP.",
			Parameters: []agentllm.ParamDef{
				{Name: "debt_id", Type: "integer", Description: "ID de la deuda."},
				{Name: "amount", Type: "number", Description: "Monto pagado en pesos CLP."},
				{Name: "notes", Type: "string", Description: "Nota opcional sobre el pago."},
				{Name: "paid_at", Type: "string", Description: "Fecha del pago en formato YYYY-MM-DDT00:00:00Z. Si no se indica, usar fecha actual."},
			},
			Required: []string{"debt_id", "amount"},
		},
		{
			Name:        "update_debt_state",
			Description: "Actualiza el estado de una deuda. Estados: PENDING, PARTIAL, PAID.",
			Parameters: []agentllm.ParamDef{
				{Name: "id", Type: "integer", Description: "ID de la deuda."},
				{Name: "state", Type: "string", Description: "Nuevo estado.", Enum: []string{"PENDING", "PARTIAL", "PAID"}},
			},
			Required: []string{"id", "state"},
		},
		{
			Name:        "delete_debt",
			Description: "Elimina una deuda y todos sus pagos registrados.",
			Parameters: []agentllm.ParamDef{
				{Name: "id", Type: "integer", Description: "ID de la deuda."},
			},
			Required: []string{"id"},
		},
	}
}
