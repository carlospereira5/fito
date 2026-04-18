package domain

import (
	"context"

	"github.com/shopspring/decimal"
)

type UserRepository interface {
	GetUserByID(ctx context.Context, id int64) (User, error)
	GetAllUsers(ctx context.Context) ([]User, error)
	CreateUser(ctx context.Context, name string) (int64, error)
	UpdateUser(ctx context.Context, id int64, name string) error
	DeleteUser(ctx context.Context, id int64) error
}

type DebtRepository interface {
	Create(ctx context.Context, userID int64, name string, totalAmount int64, description string) (int64, error)
	GetByID(ctx context.Context, id int64) (Debt, error)
	GetByUser(ctx context.Context, userID int64) ([]Debt, error)
	GetAll(ctx context.Context) ([]Debt, error)
	UpdateState(ctx context.Context, id int64, state string) error
	Delete(ctx context.Context, id int64) error
}

type DebtPaymentRepository interface {
	Create(ctx context.Context, debtID int64, amount int64, notes string, paidAt string) (int64, error)
	GetByDebt(ctx context.Context, debtID int64) ([]DebtPayment, error)
	GetTotalPaid(ctx context.Context, debtID int64) (decimal.Decimal, error)
}

type TaskRepository interface {
	Create(ctx context.Context, userID int64, name string, deadline string, description string) (int64, error)
	GetByID(ctx context.Context, id int64) (Task, error)
	GetByUser(ctx context.Context, userID int64) ([]Task, error)
	GetAll(ctx context.Context) ([]Task, error)
	UpdateStatus(ctx context.Context, id int64, status string) error
	Delete(ctx context.Context, id int64) error
}

// LoyverseRepository provee acceso de solo lectura al mirror local de Loyverse.
type LoyverseRepository interface {
	GetItemByID(ctx context.Context, id string) (Item, error)
	GetAllItems(ctx context.Context) ([]Item, error)
	SearchItems(ctx context.Context, query string) ([]Item, error)
	GetAllCategories(ctx context.Context) ([]Category, error)
	GetReceipts(ctx context.Context, since string, until string) ([]Receipt, error)
	GetShifts(ctx context.Context, since string, until string) ([]Shift, error)
}
