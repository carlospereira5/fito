package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"fito/internal/domain"
)

type LoyverseRepo struct {
	store *SQLite
}

func NewLoyverseRepo(store *SQLite) *LoyverseRepo {
	return &LoyverseRepo{store: store}
}

func (r *LoyverseRepo) GetItemByID(ctx context.Context, id string) (domain.Item, error) {
	var item domain.Item
	var costInt, priceInt, stockInt int64
	err := r.store.Db.QueryRowContext(ctx,
		`SELECT id, name, COALESCE(category_id, ''), cost_int, price_int, stock_int FROM items WHERE id = ?`, id,
	).Scan(&item.ID, &item.Name, &item.CategoryID, &costInt, &priceInt, &stockInt)
	if err == sql.ErrNoRows {
		return item, fmt.Errorf("db: item %s not found", id)
	}
	if err != nil {
		return item, fmt.Errorf("db: get item %s: %w", id, err)
	}
	item.Cost = fromCents(costInt)
	item.Price = fromCents(priceInt)
	item.Stock = fromCents(stockInt)
	return item, nil
}

func (r *LoyverseRepo) GetAllItems(ctx context.Context) ([]domain.Item, error) {
	rows, err := r.store.Db.QueryContext(ctx,
		`SELECT id, name, COALESCE(category_id, ''), cost_int, price_int, stock_int FROM items ORDER BY name`,
	)
	if err != nil {
		return nil, fmt.Errorf("db: get all items: %w", err)
	}
	defer rows.Close()
	return scanItems(rows)
}

// SearchItems busca items cuyo nombre contenga el query (case-insensitive).
func (r *LoyverseRepo) SearchItems(ctx context.Context, query string) ([]domain.Item, error) {
	rows, err := r.store.Db.QueryContext(ctx,
		`SELECT id, name, COALESCE(category_id, ''), cost_int, price_int, stock_int FROM items WHERE name LIKE ? ORDER BY name`,
		"%"+query+"%",
	)
	if err != nil {
		return nil, fmt.Errorf("db: search items %q: %w", query, err)
	}
	defer rows.Close()
	return scanItems(rows)
}

func (r *LoyverseRepo) GetAllCategories(ctx context.Context) ([]domain.Category, error) {
	rows, err := r.store.Db.QueryContext(ctx, `SELECT id, name FROM categories ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("db: get all categories: %w", err)
	}
	defer rows.Close()

	var cats []domain.Category
	for rows.Next() {
		var c domain.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, fmt.Errorf("db: scan category: %w", err)
		}
		cats = append(cats, c)
	}
	return cats, rows.Err()
}

func (r *LoyverseRepo) GetReceipts(ctx context.Context, since string, until string) ([]domain.Receipt, error) {
	rows, err := r.store.Db.QueryContext(ctx,
		`SELECT id, receipt_type, status, total_money_int, line_items_json, created_at, receipt_date
		 FROM receipts WHERE receipt_date >= ? AND receipt_date <= ? ORDER BY receipt_date DESC`,
		since, until,
	)
	if err != nil {
		return nil, fmt.Errorf("db: get receipts: %w", err)
	}
	defer rows.Close()

	var receipts []domain.Receipt
	for rows.Next() {
		var rec domain.Receipt
		var totalInt int64
		var liJSON, createdAt, receiptDate string
		if err := rows.Scan(&rec.ID, &rec.ReceiptType, &rec.Status, &totalInt, &liJSON, &createdAt, &receiptDate); err != nil {
			return nil, fmt.Errorf("db: scan receipt: %w", err)
		}
		rec.TotalMoney = fromCents(totalInt)
		rec.CreatedAt, _ = parseTime(createdAt)
		rec.ReceiptDate, _ = parseTime(receiptDate)
		if err := json.Unmarshal([]byte(liJSON), &rec.LineItems); err != nil {
			return nil, fmt.Errorf("db: unmarshal line items receipt %s: %w", rec.ID, err)
		}
		receipts = append(receipts, rec)
	}
	return receipts, rows.Err()
}

func (r *LoyverseRepo) GetShifts(ctx context.Context, since string, until string) ([]domain.Shift, error) {
	rows, err := r.store.Db.QueryContext(ctx,
		`SELECT id, opened_at, closed_at, paid_out_int FROM shifts WHERE opened_at >= ? AND opened_at <= ? ORDER BY opened_at DESC`,
		since, until,
	)
	if err != nil {
		return nil, fmt.Errorf("db: get shifts: %w", err)
	}
	defer rows.Close()

	var shifts []domain.Shift
	for rows.Next() {
		var sh domain.Shift
		var paidOutInt int64
		var openedAt string
		var closedAt sql.NullString
		if err := rows.Scan(&sh.ID, &openedAt, &closedAt, &paidOutInt); err != nil {
			return nil, fmt.Errorf("db: scan shift: %w", err)
		}
		sh.OpenedAt, _ = parseTime(openedAt)
		if closedAt.Valid {
			t, _ := parseTime(closedAt.String)
			sh.ClosedAt = &t
		}
		sh.PaidOut = fromCents(paidOutInt)
		shifts = append(shifts, sh)
	}
	return shifts, rows.Err()
}

func (r *LoyverseRepo) GetPaymentsByShift(ctx context.Context, shiftID string) ([]domain.Payment, error) {
	rows, err := r.store.Db.QueryContext(ctx,
		`SELECT id, shift_id, type, money_amount_int, comment, employee_id, created_at
		 FROM payments WHERE shift_id = ? ORDER BY created_at`,
		shiftID,
	)
	if err != nil {
		return nil, fmt.Errorf("db: get payments by shift %s: %w", shiftID, err)
	}
	defer rows.Close()

	var payments []domain.Payment
	for rows.Next() {
		var p domain.Payment
		var amountInt int64
		var createdAt string
		if err := rows.Scan(&p.ID, &p.ShiftID, &p.Type, &amountInt, &p.Comment, &p.EmployeeID, &createdAt); err != nil {
			return nil, fmt.Errorf("db: scan payment: %w", err)
		}
		p.MoneyAmount = fromCents(amountInt)
		p.CreatedAt, _ = parseTime(createdAt)
		payments = append(payments, p)
	}
	return payments, rows.Err()
}

func scanItems(rows *sql.Rows) ([]domain.Item, error) {
	var items []domain.Item
	for rows.Next() {
		var item domain.Item
		var costInt, priceInt, stockInt int64
		if err := rows.Scan(&item.ID, &item.Name, &item.CategoryID, &costInt, &priceInt, &stockInt); err != nil {
			return nil, fmt.Errorf("db: scan item: %w", err)
		}
		item.Cost = fromCents(costInt)
		item.Price = fromCents(priceInt)
		item.Stock = fromCents(stockInt)
		items = append(items, item)
	}
	return items, rows.Err()
}
