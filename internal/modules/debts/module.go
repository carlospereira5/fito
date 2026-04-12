// Package debts — módulo de gestión de deudas y pagos para el agente Aria.
package debts

import (
	"context"
	"fmt"
	"strings"

	charm "github.com/charmbracelet/log"

	"fito/internal/agent"
	agentllm "fito/internal/agent/llm"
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
		totalPaidDec := domain.FromCents(totalPaid)
		remaining := d.TotalAmount.Sub(totalPaidDec)
		fmt.Fprintf(&b, "- Deuda #%d (%s): total $%s, pagado $%s, saldo $%s — %s\n",
			d.ID, userName,
			d.TotalAmount.StringFixed(0),
			totalPaidDec.StringFixed(0),
			remaining.StringFixed(0),
			d.Name,
		)
	}
	return b.String()
}

// ── Read tools ────────────────────────────────────────────────────────────────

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

func (m *Module) Read(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	switch tool {
	case "get_all_debts":
		debts, err := m.debts.GetAll(ctx)
		if err != nil {
			return nil, fmt.Errorf("get_all_debts: %w", err)
		}
		return map[string]any{"debts": marshalDebts(debts), "total": len(debts)}, nil

	case "get_debt_by_id":
		id := int64(args["id"].(float64))
		d, err := m.debts.GetByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("get_debt_by_id: %w", err)
		}
		result := marshalDebt(d)
		// Enriquecer con total pagado.
		totalPaid, _ := m.payments.GetTotalPaid(ctx, id)
		result["total_paid"] = domain.FromCents(totalPaid).StringFixed(0)
		result["remaining"] = d.TotalAmount.Sub(domain.FromCents(totalPaid)).StringFixed(0)
		return result, nil

	case "get_debts_by_user":
		userID := int64(args["user_id"].(float64))
		debts, err := m.debts.GetByUser(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("get_debts_by_user: %w", err)
		}
		return map[string]any{"debts": marshalDebts(debts), "total": len(debts)}, nil

	case "get_debt_payments":
		debtID := int64(args["debt_id"].(float64))
		pmts, err := m.payments.GetByDebt(ctx, debtID)
		if err != nil {
			return nil, fmt.Errorf("get_debt_payments: %w", err)
		}
		list := make([]map[string]any, len(pmts))
		for i, p := range pmts {
			list[i] = map[string]any{
				"id":         p.ID,
				"debt_id":    p.DebtID,
				"amount":     p.Amount.StringFixed(0),
				"notes":      p.Notes,
				"paid_at":    p.PaidAt.Format("2006-01-02"),
				"created_at": p.CreatedAt.Format("2006-01-02"),
			}
		}
		return map[string]any{"payments": list, "total": len(list)}, nil
	}
	return nil, fmt.Errorf("debts: herramienta desconocida %q", tool)
}

// ── Write tools ───────────────────────────────────────────────────────────────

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

func (m *Module) Write(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	switch tool {
	case "create_debt":
		userID := int64(args["user_id"].(float64))
		name, _ := args["name"].(string)
		amountFloat, _ := args["amount"].(float64)
		amountCents := int64(amountFloat * 100)
		description, _ := args["description"].(string)

		id, err := m.debts.Create(ctx, userID, name, amountCents, description)
		if err != nil {
			return nil, fmt.Errorf("create_debt: %w", err)
		}
		m.logger.Info("Deuda creada", "id", id, "user_id", userID, "amount_cents", amountCents)
		return map[string]any{"ok": true, "id": id, "user_id": userID, "name": name, "amount": amountFloat}, nil

	case "add_debt_payment":
		debtID := int64(args["debt_id"].(float64))
		amountFloat, _ := args["amount"].(float64)
		amountCents := int64(amountFloat * 100)
		notes, _ := args["notes"].(string)
		paidAt, _ := args["paid_at"].(string)
		if paidAt == "" {
			paidAt = "now"
		}

		id, err := m.payments.Create(ctx, debtID, amountCents, notes, paidAt)
		if err != nil {
			return nil, fmt.Errorf("add_debt_payment: %w", err)
		}
		// Recalcular saldo para actualizar estado automáticamente.
		if debt, err := m.debts.GetByID(ctx, debtID); err == nil {
			if totalPaid, err := m.payments.GetTotalPaid(ctx, debtID); err == nil {
				var newState string
				switch {
				case totalPaid >= domain.ToCents(debt.TotalAmount):
					newState = "PAID"
				case totalPaid > 0:
					newState = "PARTIAL"
				default:
					newState = "PENDING"
				}
				_ = m.debts.UpdateState(ctx, debtID, newState)
			}
		}
		m.logger.Info("Pago registrado", "payment_id", id, "debt_id", debtID, "amount_cents", amountCents)
		return map[string]any{"ok": true, "id": id, "debt_id": debtID, "amount": amountFloat}, nil

	case "update_debt_state":
		id := int64(args["id"].(float64))
		state, _ := args["state"].(string)
		if err := m.debts.UpdateState(ctx, id, state); err != nil {
			return nil, fmt.Errorf("update_debt_state: %w", err)
		}
		return map[string]any{"ok": true, "id": id, "state": state}, nil

	case "delete_debt":
		id := int64(args["id"].(float64))
		if err := m.debts.Delete(ctx, id); err != nil {
			return nil, fmt.Errorf("delete_debt: %w", err)
		}
		m.logger.Info("Deuda eliminada", "id", id)
		return map[string]any{"ok": true, "id": id}, nil
	}
	return nil, fmt.Errorf("debts: herramienta desconocida %q", tool)
}

// ── helpers ───────────────────────────────────────────────────────────────────

func marshalDebt(d domain.Debt) map[string]any {
	return map[string]any{
		"id":           d.ID,
		"user_id":      d.UserID,
		"name":         d.Name,
		"total_amount": d.TotalAmount.StringFixed(0),
		"state":        d.State,
		"description":  d.Description,
	}
}

func marshalDebts(debts []domain.Debt) []map[string]any {
	out := make([]map[string]any, len(debts))
	for i, d := range debts {
		out[i] = marshalDebt(d)
	}
	return out
}
