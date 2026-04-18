// Package tasks — módulo de gestión de tareas para el agente Aria.
package tasks

import (
	"context"
	"fmt"
	"strings"

	charm "github.com/charmbracelet/log"

	"fito/internal/agent"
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
