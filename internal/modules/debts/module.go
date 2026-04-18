// Package debts — módulo de gestión de deudas y pagos para el agente Aria.
package debts

import (
	"context"
	"fmt"
	"strings"

	charm "github.com/charmbracelet/log"

	"fito/internal/agent"
	"fito/internal/domain"
)

// Module gestiona deudas y sus pagos vía herramientas del agente.
type Module struct {
	debts    domain.DebtRepository
	payments domain.DebtPaymentRepository
	users    domain.UserRepository
	logger   *charm.Logger
}

func New() *Module { return &Module{} }

func (m *Module) Name() string     { return "debts" }
func (m *Module) Schema() []string { return nil }

func (m *Module) Init(deps agent.PortDeps) error {
	m.debts = deps.Debts
	m.payments = deps.Payments
	m.users = deps.Users
	m.logger = deps.Logger
	return nil
}

// PromptSection inyecta las deudas pendientes con nombres de usuario en el system prompt.
func (m *Module) PromptSection(ctx context.Context, _ string) string {
	all, err := m.debts.GetAll(ctx)
	if err != nil {
		return ""
	}
	pending := make([]domain.Debt, 0, len(all))
	for _, d := range all {
		if d.State == "PENDING" || d.State == "PARTIAL" {
			pending = append(pending, d)
		}
	}
	if len(pending) == 0 {
		return ""
	}

	// Construir mapa userID → name para evitar N+1.
	userNames := make(map[int64]string)
	if users, err := m.users.GetAllUsers(ctx); err == nil {
		for _, u := range users {
			userNames[u.ID] = u.Name
		}
	}

	var b strings.Builder
	b.WriteString("\n## DEUDAS PENDIENTES\n")
	for _, d := range pending {
		userName := userNames[d.UserID]
		if userName == "" {
			userName = fmt.Sprintf("usuario %d", d.UserID)
		}
		totalPaid, _ := m.payments.GetTotalPaid(ctx, d.ID)
		remaining := d.TotalAmount.Sub(totalPaid)
		fmt.Fprintf(&b, "- Deuda #%d (%s): total $%s, pagado $%s, saldo $%s — %s\n",
			d.ID, userName,
			d.TotalAmount.StringFixed(0),
			totalPaid.StringFixed(0),
			remaining.StringFixed(0),
			d.Name,
		)
	}
	return b.String()
}
