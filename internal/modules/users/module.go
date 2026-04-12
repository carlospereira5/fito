// Package users — módulo de gestión de usuarios para el agente Aria.
package users

import (
	"context"
	"fmt"
	"strings"

	charm "github.com/charmbracelet/log"

	"fito/internal/agent"
	agentllm "fito/internal/agent/llm"
	"fito/internal/domain"
)

// Module gestiona el CRUD de usuarios vía herramientas del agente.
type Module struct {
	repo   domain.UserRepository
	logger *charm.Logger
}

func New() *Module { return &Module{} }

func (m *Module) Name() string     { return "users" }
func (m *Module) Schema() []string { return nil }

func (m *Module) Init(deps agent.PortDeps) error {
	m.repo = deps.Users
	m.logger = deps.Logger
	return nil
}

// PromptSection inyecta la lista de usuarios en el system prompt para que el agente
// pueda referirse a ellos por nombre sin necesidad de una consulta explícita.
func (m *Module) PromptSection(ctx context.Context, _ string) string {
	users, err := m.repo.GetAllUsers(ctx)
	if err != nil || len(users) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n## USUARIOS REGISTRADOS\n")
	for _, u := range users {
		fmt.Fprintf(&b, "- ID %d: %s\n", u.ID, u.Name)
	}
	return b.String()
}

// ── Read tools ────────────────────────────────────────────────────────────────

func (m *Module) ReadTools() []agentllm.ToolDef {
	return []agentllm.ToolDef{
		{
			Name:        "get_all_users",
			Description: "Retorna la lista completa de usuarios registrados.",
		},
		{
			Name:        "get_user_by_id",
			Description: "Retorna un usuario por su ID numérico.",
			Parameters: []agentllm.ParamDef{
				{Name: "id", Type: "integer", Description: "ID del usuario."},
			},
			Required: []string{"id"},
		},
	}
}

func (m *Module) Read(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	switch tool {
	case "get_all_users":
		users, err := m.repo.GetAllUsers(ctx)
		if err != nil {
			return nil, fmt.Errorf("get_all_users: %w", err)
		}
		list := make([]map[string]any, len(users))
		for i, u := range users {
			list[i] = map[string]any{"id": u.ID, "name": u.Name}
		}
		return map[string]any{"users": list, "total": len(list)}, nil

	case "get_user_by_id":
		id := int64(args["id"].(float64))
		u, err := m.repo.GetUserByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("get_user_by_id: %w", err)
		}
		return map[string]any{"id": u.ID, "name": u.Name}, nil
	}
	return nil, fmt.Errorf("users: herramienta desconocida %q", tool)
}

// ── Write tools ───────────────────────────────────────────────────────────────

func (m *Module) WriteTools() []agentllm.ToolDef {
	return []agentllm.ToolDef{
		{
			Name:        "create_user",
			Description: "Crea un nuevo usuario con el nombre indicado.",
			Parameters: []agentllm.ParamDef{
				{Name: "name", Type: "string", Description: "Nombre completo del usuario."},
			},
			Required: []string{"name"},
		},
		{
			Name:        "update_user",
			Description: "Actualiza el nombre de un usuario existente.",
			Parameters: []agentllm.ParamDef{
				{Name: "id", Type: "integer", Description: "ID del usuario a actualizar."},
				{Name: "name", Type: "string", Description: "Nuevo nombre del usuario."},
			},
			Required: []string{"id", "name"},
		},
		{
			Name:        "delete_user",
			Description: "Elimina un usuario. Borra en cascada sus deudas y tareas.",
			Parameters: []agentllm.ParamDef{
				{Name: "id", Type: "integer", Description: "ID del usuario a eliminar."},
			},
			Required: []string{"id"},
		},
	}
}

func (m *Module) Write(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	switch tool {
	case "create_user":
		name, _ := args["name"].(string)
		id, err := m.repo.CreateUser(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("create_user: %w", err)
		}
		m.logger.Info("Usuario creado", "id", id, "name", name)
		return map[string]any{"ok": true, "id": id, "name": name}, nil

	case "update_user":
		id := int64(args["id"].(float64))
		name, _ := args["name"].(string)
		if err := m.repo.UpdateUser(ctx, id, name); err != nil {
			return nil, fmt.Errorf("update_user: %w", err)
		}
		return map[string]any{"ok": true, "id": id, "name": name}, nil

	case "delete_user":
		id := int64(args["id"].(float64))
		if err := m.repo.DeleteUser(ctx, id); err != nil {
			return nil, fmt.Errorf("delete_user: %w", err)
		}
		m.logger.Info("Usuario eliminado", "id", id)
		return map[string]any{"ok": true, "id": id}, nil
	}
	return nil, fmt.Errorf("users: herramienta desconocida %q", tool)
}
