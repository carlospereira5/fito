package debts

import "fito/internal/domain"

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
