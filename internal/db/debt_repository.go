package db

import (
	"context"
	"database/sql"
	"fmt"

	"fito/internal/domain"
	"github.com/shopspring/decimal"
)

type DebtRepo struct {
	store *SQLite
}

func NewDebtRepo(store *SQLite) *DebtRepo {
	return &DebtRepo{store: store}
}

func (r *DebtRepo) Create(ctx context.Context, userID int64, name string, totalAmount int64, description string) (int64, error) {
	result, err := r.store.Db.ExecContext(ctx,
		`INSERT INTO debts (user_id, debt_name, total_amount, state, description) VALUES (?, ?, ?, 'PENDING', ?)`,
		userID, name, totalAmount, description,
	)
	if err != nil {
		return 0, fmt.Errorf("db: create debt: %w", err)
	}
	return result.LastInsertId()
}

func (r *DebtRepo) GetByID(ctx context.Context, id int64) (domain.Debt, error) {
	var d domain.Debt
	var totalAmountInt int64
	err := r.store.Db.QueryRowContext(ctx,
		`SELECT id, user_id, debt_name, total_amount, state, description FROM debts WHERE id = ?`, id,
	).Scan(&d.ID, &d.UserID, &d.Name, &totalAmountInt, &d.State, &d.Description)
	if err == sql.ErrNoRows {
		return d, fmt.Errorf("db: debt %d not found", id)
	}
	if err != nil {
		return d, fmt.Errorf("db: get debt %d: %w", id, err)
	}
	d.TotalAmount = fromCents(totalAmountInt)
	return d, nil
}

func (r *DebtRepo) GetByUser(ctx context.Context, userID int64) ([]domain.Debt, error) {
	rows, err := r.store.Db.QueryContext(ctx,
		`SELECT id, user_id, debt_name, total_amount, state, description FROM debts WHERE user_id = ?`, userID,
	)
	if err != nil {
		return nil, fmt.Errorf("db: get debts by user %d: %w", userID, err)
	}
	defer rows.Close()
	return scanDebts(rows)
}

func (r *DebtRepo) GetAll(ctx context.Context) ([]domain.Debt, error) {
	rows, err := r.store.Db.QueryContext(ctx,
		`SELECT id, user_id, debt_name, total_amount, state, description FROM debts`,
	)
	if err != nil {
		return nil, fmt.Errorf("db: get all debts: %w", err)
	}
	defer rows.Close()
	return scanDebts(rows)
}

func (r *DebtRepo) UpdateState(ctx context.Context, id int64, state string) error {
	result, err := r.store.Db.ExecContext(ctx,
		`UPDATE debts SET state = ? WHERE id = ?`, state, id,
	)
	if err != nil {
		return fmt.Errorf("db: update debt state %d: %w", id, err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("db: update debt state %d rows affected: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("db: debt %d not found", id)
	}
	return nil
}

func (r *DebtRepo) Delete(ctx context.Context, id int64) error {
	result, err := r.store.Db.ExecContext(ctx, `DELETE FROM debts WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("db: delete debt %d: %w", id, err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("db: delete debt %d rows affected: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("db: debt %d not found", id)
	}
	return nil
}

func scanDebts(rows *sql.Rows) ([]domain.Debt, error) {
	var debts []domain.Debt
	for rows.Next() {
		var d domain.Debt
		var totalAmountInt int64
		if err := rows.Scan(&d.ID, &d.UserID, &d.Name, &totalAmountInt, &d.State, &d.Description); err != nil {
			return nil, fmt.Errorf("db: scan debt: %w", err)
		}
		d.TotalAmount = fromCents(totalAmountInt)
		debts = append(debts, d)
	}
	return debts, rows.Err()
}

// --- DebtPaymentRepo ---

type DebtPaymentRepo struct {
	store *SQLite
}

func NewDebtPaymentRepo(store *SQLite) *DebtPaymentRepo {
	return &DebtPaymentRepo{store: store}
}

func (r *DebtPaymentRepo) Create(ctx context.Context, debtID int64, amount int64, notes string, paidAt string) (int64, error) {
	result, err := r.store.Db.ExecContext(ctx,
		`INSERT INTO debts_payments (debt_id, amount_int, notes, paid_at, created_at) VALUES (?, ?, ?, ?, datetime('now'))`,
		debtID, amount, notes, paidAt,
	)
	if err != nil {
		return 0, fmt.Errorf("db: create debt payment: %w", err)
	}
	return result.LastInsertId()
}

func (r *DebtPaymentRepo) GetByDebt(ctx context.Context, debtID int64) ([]domain.DebtPayment, error) {
	rows, err := r.store.Db.QueryContext(ctx,
		`SELECT id, debt_id, amount_int, notes, paid_at, created_at FROM debts_payments WHERE debt_id = ? ORDER BY paid_at DESC`,
		debtID,
	)
	if err != nil {
		return nil, fmt.Errorf("db: get payments for debt %d: %w", debtID, err)
	}
	defer rows.Close()

	var payments []domain.DebtPayment
	for rows.Next() {
		var p domain.DebtPayment
		var amountInt int64
		var paidAt, createdAt string
		if err := rows.Scan(&p.ID, &p.DebtID, &amountInt, &p.Notes, &paidAt, &createdAt); err != nil {
			return nil, fmt.Errorf("db: scan debt payment: %w", err)
		}
		p.Amount = fromCents(amountInt)
		p.PaidAt, _ = parseTime(paidAt)
		p.CreatedAt, _ = parseTime(createdAt)
		payments = append(payments, p)
	}
	return payments, rows.Err()
}

func (r *DebtPaymentRepo) GetTotalPaid(ctx context.Context, debtID int64) (decimal.Decimal, error) {
	var total int64
	err := r.store.Db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(amount_int), 0) FROM debts_payments WHERE debt_id = ?`, debtID,
	).Scan(&total)
	if err != nil {
		return decimal.Zero, fmt.Errorf("db: get total paid for debt %d: %w", debtID, err)
	}
	return fromCents(total), nil
}
