package db

import (
	"context"
	"fmt"
)

// Migrate se encarga de crear el esquema inicial de la base de datos.
func (s *SQLite) MigrateContext(ctx context.Context) error {
	s.Logger.Info("Ejecutando migraciones...")

	// Ejemplo: Crear una tabla de configuración inicial
	// Usamos 'IF NOT EXISTS' para que sea idempotente (se pueda ejecutar mil veces)
	querys := []string{`
	CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL
	)STRICT;`, `
	CREATE TABLE IF NOT EXISTS debts (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	debt_name TEXT NOT NULL,
	total_amount INTEGER NOT NULL,
	total_payments INTEGER NOT NULL, -- Deberia ser un array de payments, pero por el momento se dejará asi.
	state TEXT NOT NULL,
	description TEXT DEFAULT ''
	)STRICT;
	`, `
	CREATE TABLE IF NOT EXISTS tasks (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	task_name TEXT NOT NULL,
	deadline TEXT NOT NULL,
	status TEXT NOT NULL,
	description TEXT DEFAULT ''
	)STRICT;
	`,
	}

	for _, query := range querys {
		_, err := s.Db.ExecContext(ctx, query)
		if err != nil {
			return fmt.Errorf("error ejecutando migracion: %w", err)
		}
	}
	s.Logger.Info("Migraciones completadas con éxito")
	return nil
}
