package debts

import (
	"context"
	"fmt"
)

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

		debt, err := m.debts.GetByID(ctx, debtID)
		if err != nil {
			return nil, fmt.Errorf("add_debt_payment: %w", err)
		}
		totalPaid, err := m.payments.GetTotalPaid(ctx, debtID)
		if err != nil {
			return nil, fmt.Errorf("add_debt_payment: %w", err)
		}
		pending := debt.TotalAmount.Sub(totalPaid)
		payment := fromCents(amountCents)
		if payment.GreaterThan(pending) {
			return nil, fmt.Errorf("add_debt_payment: el pago ($%s) supera el saldo pendiente ($%s)",
				payment.StringFixed(2), pending.StringFixed(2))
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
				case totalPaid.GreaterThanOrEqual(debt.TotalAmount):
					newState = "PAID"
				case totalPaid.IsPositive():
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
