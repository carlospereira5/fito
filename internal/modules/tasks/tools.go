package tasks

import agentllm "fito/internal/agent/llm"

func (m *Module) ReadTools() []agentllm.ToolDef {
	return []agentllm.ToolDef{
		{
			Name:        "get_all_tasks",
			Description: "Retorna todas las tareas. Incluye estado (PENDING, IN_PROGRESS, DONE, CANCELLED).",
		},
		{
			Name:        "get_task_by_id",
			Description: "Retorna una tarea específica por su ID.",
			Parameters: []agentllm.ParamDef{
				{Name: "id", Type: "integer", Description: "ID de la tarea."},
			},
			Required: []string{"id"},
		},
		{
			Name:        "get_tasks_by_user",
			Description: "Retorna todas las tareas asignadas a un usuario.",
			Parameters: []agentllm.ParamDef{
				{Name: "user_id", Type: "integer", Description: "ID del usuario."},
			},
			Required: []string{"user_id"},
		},
	}
}

func (m *Module) WriteTools() []agentllm.ToolDef {
	return []agentllm.ToolDef{
		{
			Name:        "create_task",
			Description: "Crea una nueva tarea asignada a un usuario. deadline en formato YYYY-MM-DD.",
			Parameters: []agentllm.ParamDef{
				{Name: "user_id", Type: "integer", Description: "ID del usuario responsable."},
				{Name: "name", Type: "string", Description: "Nombre o descripción corta de la tarea."},
				{Name: "deadline", Type: "string", Description: "Fecha límite en formato YYYY-MM-DDT00:00:00Z."},
				{Name: "description", Type: "string", Description: "Descripción opcional con más detalle."},
			},
			Required: []string{"user_id", "name", "deadline"},
		},
		{
			Name:        "update_task_status",
			Description: "Actualiza el estado de una tarea. Estados válidos: PENDING, IN_PROGRESS, DONE, CANCELLED.",
			Parameters: []agentllm.ParamDef{
				{Name: "id", Type: "integer", Description: "ID de la tarea."},
				{Name: "status", Type: "string", Description: "Nuevo estado.", Enum: []string{"PENDING", "IN_PROGRESS", "DONE", "CANCELLED"}},
			},
			Required: []string{"id", "status"},
		},
		{
			Name:        "delete_task",
			Description: "Elimina una tarea permanentemente.",
			Parameters: []agentllm.ParamDef{
				{Name: "id", Type: "integer", Description: "ID de la tarea a eliminar."},
			},
			Required: []string{"id"},
		},
	}
}
