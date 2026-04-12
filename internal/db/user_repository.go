package db

import (
	"context"
	"database/sql"
	"fmt"

	"fito/internal/domain"
)

type UserRepo struct {
	store *SQLite
}

func NewUserRepo(store *SQLite) *UserRepo {
	return &UserRepo{store: store}
}

func (r *UserRepo) GetUserByID(ctx context.Context, id int64) (domain.User, error) {
	var u domain.User
	err := r.store.Db.QueryRowContext(ctx, `SELECT id, name FROM users WHERE id = ?`, id).
		Scan(&u.ID, &u.Name)
	if err == sql.ErrNoRows {
		return u, fmt.Errorf("db: user %d not found", id)
	}
	if err != nil {
		return u, fmt.Errorf("db: get user %d: %w", id, err)
	}
	return u, nil
}

func (r *UserRepo) GetAllUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := r.store.Db.QueryContext(ctx, `SELECT id, name FROM users`)
	if err != nil {
		return nil, fmt.Errorf("db: get all users: %w", err)
	}
	defer rows.Close()

	var users []domain.User
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.Name); err != nil {
			return nil, fmt.Errorf("db: scan user: %w", err)
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (r *UserRepo) CreateUser(ctx context.Context, name string) (int64, error) {
	result, err := r.store.Db.ExecContext(ctx, `INSERT INTO users (name) VALUES (?)`, name)
	if err != nil {
		return 0, fmt.Errorf("db: create user: %w", err)
	}
	return result.LastInsertId()
}

func (r *UserRepo) UpdateUser(ctx context.Context, id int64, name string) error {
	result, err := r.store.Db.ExecContext(ctx, `UPDATE users SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		return fmt.Errorf("db: update user %d: %w", id, err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("db: update user %d rows affected: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("db: user %d not found", id)
	}
	return nil
}

func (r *UserRepo) DeleteUser(ctx context.Context, id int64) error {
	result, err := r.store.Db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("db: delete user %d: %w", id, err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("db: delete user %d rows affected: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("db: user %d not found", id)
	}
	return nil
}
