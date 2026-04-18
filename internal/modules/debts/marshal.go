package debts

import (
	"fito/internal/domain"
	"github.com/shopspring/decimal"
)

// fromCents convierte centavos×100 (almacenados en DB) a decimal.Decimal.
func fromCents(i int64) decimal.Decimal {
	return decimal.NewFromInt(i).Shift(-2)
}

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
