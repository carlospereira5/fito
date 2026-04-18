package db

import (
	"time"

	"github.com/shopspring/decimal"
)

func toCents(d decimal.Decimal) int64 {
	return d.Mul(decimal.NewFromInt(100)).Round(0).IntPart()
}

func fromCents(i int64) decimal.Decimal {
	return decimal.NewFromInt(i).Shift(-2)
}

const timeFormat = time.RFC3339

func parseTime(s string) (time.Time, error) {
	return time.Parse(timeFormat, s)
}
