package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// ToCents convierte decimal.Decimal a enteros (cents × 100) para almacenar en la DB.
func ToCents(d decimal.Decimal) int64 {
	return d.Mul(decimal.NewFromInt(100)).Round(0).IntPart()
}

// FromCents convierte enteros (cents × 100) leídos de la DB a decimal.Decimal.
func FromCents(i int64) decimal.Decimal {
	return decimal.NewFromInt(i).Shift(-2)
}

// --- Entidades del negocio ---

type User struct {
	ID   int64
	Name string
}

type Debt struct {
	ID          int64
	UserID      int64
	Name        string
	TotalAmount decimal.Decimal
	State       string
	Description string
}

type DebtPayment struct {
	ID        int64
	DebtID    int64
	Amount    decimal.Decimal
	Notes     string
	PaidAt    time.Time
	CreatedAt time.Time
}

type Task struct {
	ID          int64
	UserID      int64
	Name        string
	Deadline    time.Time
	Status      string
	Description string
}

// --- Entidades espejo de Loyverse (read-only) ---

type Item struct {
	ID         string
	Name       string
	CategoryID string
	Cost       decimal.Decimal
	Price      decimal.Decimal
	Stock      decimal.Decimal
}

type Category struct {
	ID   string
	Name string
}

type LineItem struct {
	ItemID   string
	Quantity decimal.Decimal
}

type Receipt struct {
	ID          string
	ReceiptType string
	Status      string
	TotalMoney  decimal.Decimal
	LineItems   []LineItem
	CreatedAt   time.Time
	ReceiptDate time.Time
}

type Shift struct {
	ID           string
	OpenedAt     time.Time
	ClosedAt     *time.Time
	StartingCash decimal.Decimal
	CashPayments decimal.Decimal
	CashRefunds  decimal.Decimal
	PaidIn       decimal.Decimal
	PaidOut      decimal.Decimal
	ExpectedCash decimal.Decimal
	ActualCash   decimal.Decimal
	GrossSales   decimal.Decimal
	Refunds      decimal.Decimal
	Discounts    decimal.Decimal
	NetSales     decimal.Decimal
	PaymentsJSON string
}

type Payment struct {
	ID          int64
	ShiftID     string
	Type        string
	MoneyAmount decimal.Decimal
	Comment     string
	EmployeeID  string
	CreatedAt   time.Time
}
