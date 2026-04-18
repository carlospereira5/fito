package db

import (
	"context"
	"fmt"
)

// Migrate se encarga de crear el esquema inicial de la base de datos.
func (s *SQLite) MigrateContext(ctx context.Context) error {
	s.Logger.Info("Ejecutando migraciones...")

	// Usamos 'IF NOT EXISTS' para que sea idempotente (se pueda ejecutar mil veces)
	queries := []string{ // Metadata para Sincronización Incremental
		`CREATE TABLE IF NOT EXISTS sync_meta (
		key TEXT PRIMARY KEY,
		last_sync_at TEXT NOT NULL
	)STRICT;`, `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY,
		name TEXT NOT NULL
	)STRICT;`, `
	CREATE TABLE IF NOT EXISTS debts (
		id INTEGER PRIMARY KEY,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		debt_name TEXT NOT NULL,
		total_amount INTEGER NOT NULL,
		state TEXT NOT NULL,
		description TEXT DEFAULT ''
	)STRICT;`, `
	CREATE TABLE IF NOT EXISTS debts_payments (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		debt_id    INTEGER NOT NULL REFERENCES debts(id) ON DELETE CASCADE,
		amount_int INTEGER NOT NULL,
		notes      TEXT NOT NULL DEFAULT '',
		paid_at    TEXT NOT NULL,
		created_at TEXT NOT NULL
	)STRICT;`, `
	CREATE TABLE IF NOT EXISTS tasks (
		id INTEGER PRIMARY KEY,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		task_name TEXT NOT NULL,
		deadline TEXT NOT NULL,
		status TEXT NOT NULL,
		description TEXT DEFAULT ''
	)STRICT;
	`, `
	CREATE TABLE IF NOT EXISTS items (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		category_id TEXT,
		cost_int INTEGER DEFAULT 0,  -- Costo * 100
		price_int INTEGER DEFAULT 0, -- Precio * 100
		stock_int INTEGER DEFAULT 0      -- Stock * 100
	)STRICT;`, `
	CREATE TABLE IF NOT EXISTS categories (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL
	)STRICT;`, `

	CREATE TABLE IF NOT EXISTS receipts (
		id TEXT PRIMARY KEY,
		receipt_type TEXT NOT NULL DEFAULT 'SALE',
		status TEXT NOT NULL DEFAULT 'DONE',
		total_money_int INTEGER DEFAULT 0,
		line_items_json TEXT NOT NULL,
		created_at TEXT NOT NULL,
		receipt_date TEXT NOT NULL
	)STRICT;`, `
	CREATE TABLE IF NOT EXISTS shifts (
		id TEXT PRIMARY KEY,
		opened_at TEXT NOT NULL,
		closed_at TEXT,
		starting_cash_int INTEGER NOT NULL DEFAULT 0,
		cash_payments_int INTEGER NOT NULL DEFAULT 0,
		cash_refunds_int  INTEGER NOT NULL DEFAULT 0,
		paid_in_int       INTEGER NOT NULL DEFAULT 0,
		paid_out_int      INTEGER NOT NULL DEFAULT 0,
		expected_cash_int INTEGER NOT NULL DEFAULT 0,
		actual_cash_int   INTEGER NOT NULL DEFAULT 0,
		gross_sales_int   INTEGER NOT NULL DEFAULT 0,
		refunds_int       INTEGER NOT NULL DEFAULT 0,
		discounts_int     INTEGER NOT NULL DEFAULT 0,
		net_sales_int     INTEGER NOT NULL DEFAULT 0,
		payments_json     TEXT NOT NULL DEFAULT '[]'
	) STRICT;`, `
	CREATE TABLE IF NOT EXISTS payments (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		shift_id TEXT NOT NULL REFERENCES shifts(id) ON DELETE CASCADE,
		type TEXT NOT NULL DEFAULT '',
		money_amount_int INTEGER NOT NULL,
		comment TEXT NOT NULL DEFAULT '',
		employee_id TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		UNIQUE(shift_id, created_at, type, money_amount_int)
	)STRICT;`}

	for _, query := range queries {
		_, err := s.Db.ExecContext(ctx, query)
		if err != nil {
			return fmt.Errorf("error ejecutando migracion: %w", err)
		}
	}
	s.Logger.Info("Migraciones completadas con éxito")
	return nil
}
