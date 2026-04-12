package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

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
	ID       string
	OpenedAt time.Time
	ClosedAt *time.Time // nil = turno abierto
	PaidOut  decimal.Decimal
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
