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
	db     agent.PortDB
	logger *charm.Logger
}

func New() *Module { return &Module{} }

func (m *Module) Name() string     { return "tasks" }
func (m *Module) Schema() []string { return nil }

func (m *Module) Init(deps agent.PortDeps) error {
	m.repo = deps.Tasks
	m.users = deps.Users
	m.db = deps.DB
	m.logger = deps.Logger
	return nil
}

// PromptSection inyecta solo las tareas activas en el system prompt.
// Filtra directamente en la query — no carga tareas DONE/CANCELLED.
func (m *Module) PromptSection(ctx context.Context, _ string) string {
	rows, err := m.db.QueryContext(ctx, `
		SELECT t.id, t.user_id, t.task_name, t.deadline, t.status
		FROM tasks t
		WHERE t.status IN ('PENDING', 'IN_PROGRESS')
		ORDER BY t.deadline ASC
	`)
	if err != nil {
		return ""
	}
	defer rows.Close()

	type activeTask struct {
		id       int64
		userID   int64
		name     string
		deadline string
		status   string
	}

	var pending []activeTask
	for rows.Next() {
		var at activeTask
		if err := rows.Scan(&at.id, &at.userID, &at.name, &at.deadline, &at.status); err != nil {
			continue
		}
		pending = append(pending, at)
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
	for _, at := range pending {
		name := userNames[at.userID]
		if name == "" {
			name = fmt.Sprintf("usuario %d", at.userID)
		}
		fmt.Fprintf(&b, "- ID %d [%s]: %s (vence %s, estado: %s)\n",
			at.id, name, at.name, at.deadline[:10], at.status)
	}
	return b.String()
}
