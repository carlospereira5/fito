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
	db       agent.PortDB
	logger   *charm.Logger
}

func New() *Module { return &Module{} }

func (m *Module) Name() string     { return "debts" }
func (m *Module) Schema() []string { return nil }

func (m *Module) Init(deps agent.PortDeps) error {
	m.debts = deps.Debts
	m.payments = deps.Payments
	m.users = deps.Users
	m.db = deps.DB
	m.logger = deps.Logger
	return nil
}

// PromptSection inyecta las deudas pendientes en el system prompt.
// Usa una sola query con GROUP BY para calcular pagos — sin N+1.
func (m *Module) PromptSection(ctx context.Context, _ string) string {
	rows, err := m.db.QueryContext(ctx, `
		SELECT
			d.id,
			d.user_id,
			d.debt_name,
			d.total_amount,
			d.state,
			COALESCE(SUM(p.amount_int), 0) AS total_paid
		FROM debts d
		LEFT JOIN debts_payments p ON p.debt_id = d.id
		WHERE d.state IN ('PENDING', 'PARTIAL')
		GROUP BY d.id
		ORDER BY d.id
	`)
	if err != nil {
		return ""
	}
	defer rows.Close()

	type pendingDebt struct {
		id         int64
		userID     int64
		name       string
		totalCents int64
		state      string
		paidCents  int64
	}

	var pending []pendingDebt
	for rows.Next() {
		var pd pendingDebt
		if err := rows.Scan(&pd.id, &pd.userID, &pd.name, &pd.totalCents, &pd.state, &pd.paidCents); err != nil {
			continue
		}
		pending = append(pending, pd)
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
	b.WriteString("\n## DEUDAS PENDIENTES\n")
	for _, pd := range pending {
		name := userNames[pd.userID]
		if name == "" {
			name = fmt.Sprintf("usuario %d", pd.userID)
		}
		total := fromCents(pd.totalCents)
		paid := fromCents(pd.paidCents)
		remaining := total.Sub(paid)
		fmt.Fprintf(&b, "- Deuda #%d (%s): total $%s, pagado $%s, saldo $%s — %s\n",
			pd.id, name,
			total.StringFixed(0),
			paid.StringFixed(0),
			remaining.StringFixed(0),
			pd.name,
		)
	}
	return b.String()
}
