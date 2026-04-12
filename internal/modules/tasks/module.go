// Package tasks — módulo de gestión de tareas para el agente Aria.
package tasks

import (
	"context"
	"fmt"
	"strings"

	charm "github.com/charmbracelet/log"

	"fito/internal/agent"
	agentllm "fito/internal/agent/llm"
	"fito/internal/domain"
)

// Module gestiona el CRUD de tareas vía herramientas del agente.
type Module struct {
	repo   domain.TaskRepository
	users  domain.UserRepository
	logger *charm.Logger
}

func New() *Module { return &Module{} }

func (m *Module) Name() string     { return "tasks" }
func (m *Module) Schema() []string { return nil }

func (m *Module) Init(deps agent.PortDeps) error {
	m.repo = deps.Tasks
	m.users = deps.Users
	m.logger = deps.Logger
	return nil
}

// PromptSection inyecta las tareas pendientes en el system prompt.
func (m *Module) PromptSection(ctx context.Context, _ string) string {
	tasks, err := m.repo.GetAll(ctx)
	if err != nil {
		return ""
	}
	pending := make([]domain.Task, 0, len(tasks))
	for _, t := range tasks {
		if t.Status == "PENDING" || t.Status == "IN_PROGRESS" {
			pending = append(pending, t)
		}
	}
	if len(pending) == 0 {
		return ""
	}

	userNames := make(map[int64]string)
	if users, err := m.users.GetAllUsers(ctx); err == nil {
		for _, u := range users {
			userNames[u.ID] = u.Name
		}
	}

	var b strings.Builder
	b.WriteString("\n## TAREAS PENDIENTES\n")
	for _, t := range pending {
		name := userNames[t.UserID]
		if name == "" {
			name = fmt.Sprintf("usuario %d", t.UserID)
		}
		deadline := t.Deadline.Format("02/01/2006")
		fmt.Fprintf(&b, "- ID %d [%s]: %s (vence %s, estado: %s)\n",
			t.ID, name, t.Name, deadline, t.Status)
	}
	return b.String()
}

// ── Read tools ────────────────────────────────────────────────────────────────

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

func (m *Module) Read(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	switch tool {
	case "get_all_tasks":
		tasks, err := m.repo.GetAll(ctx)
		if err != nil {
			return nil, fmt.Errorf("get_all_tasks: %w", err)
		}
		return map[string]any{"tasks": marshalTasks(tasks), "total": len(tasks)}, nil

	case "get_task_by_id":
		id := int64(args["id"].(float64))
		t, err := m.repo.GetByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("get_task_by_id: %w", err)
		}
		return marshalTask(t), nil

	case "get_tasks_by_user":
		userID := int64(args["user_id"].(float64))
		tasks, err := m.repo.GetByUser(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("get_tasks_by_user: %w", err)
		}
		return map[string]any{"tasks": marshalTasks(tasks), "total": len(tasks)}, nil
	}
	return nil, fmt.Errorf("tasks: herramienta desconocida %q", tool)
}

// ── Write tools ───────────────────────────────────────────────────────────────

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

func (m *Module) Write(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	switch tool {
	case "create_task":
		userID := int64(args["user_id"].(float64))
		name, _ := args["name"].(string)
		deadline, _ := args["deadline"].(string)
		description, _ := args["description"].(string)
		id, err := m.repo.Create(ctx, userID, name, deadline, description)
		if err != nil {
			return nil, fmt.Errorf("create_task: %w", err)
		}
		m.logger.Info("Tarea creada", "id", id, "user_id", userID, "name", name)
		return map[string]any{"ok": true, "id": id, "name": name, "user_id": userID, "deadline": deadline}, nil

	case "update_task_status":
		id := int64(args["id"].(float64))
		status, _ := args["status"].(string)
		if err := m.repo.UpdateStatus(ctx, id, status); err != nil {
			return nil, fmt.Errorf("update_task_status: %w", err)
		}
		return map[string]any{"ok": true, "id": id, "status": status}, nil

	case "delete_task":
		id := int64(args["id"].(float64))
		if err := m.repo.Delete(ctx, id); err != nil {
			return nil, fmt.Errorf("delete_task: %w", err)
		}
		return map[string]any{"ok": true, "id": id}, nil
	}
	return nil, fmt.Errorf("tasks: herramienta desconocida %q", tool)
}

// ── helpers ───────────────────────────────────────────────────────────────────

func marshalTask(t domain.Task) map[string]any {
	return map[string]any{
		"id":          t.ID,
		"user_id":     t.UserID,
		"name":        t.Name,
		"deadline":    t.Deadline.Format("2006-01-02"),
		"status":      t.Status,
		"description": t.Description,
	}
}

func marshalTasks(tasks []domain.Task) []map[string]any {
	out := make([]map[string]any, len(tasks))
	for i, t := range tasks {
		out[i] = marshalTask(t)
	}
	return out
}
