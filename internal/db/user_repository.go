package db

import (
	"context"
	"database/sql"
	"fmt"

	"fito/internal/domain"

	"github.com/charmbracelet/log"
)

type UserRepo struct {
	Store  *SQLite
	Logger *log.Logger
}

func NewUserRepo(store *SQLite, logger *log.Logger) *UserRepo {
	return &UserRepo{Store: store, Logger: logger}
}

// GetUserByID busca un usuario por su ID y lo mapea al struct domain.User.
func (r *UserRepo) GetUserByID(ctx context.Context, id int64) (domain.User, error) {
	// Armamos la consulta...
	query := `SELECT id, name FROM users WHERE id = ?`
	// Ejecutamos la consulta. QueryRowContext es para cuando esperamos exactamente 1 fila.
	row := r.Store.Db.QueryRowContext(ctx, query, id)

	// Creamos un struct temporal para almacenar los datos de la consulta.
	var u = domain.User{}
	// Mapeo: Pasamos punteros a los campos del struct u.
	// El orden en Scan DEBE coincidir con el orden en el SELECT.
	err := row.Scan(&u.Id, &u.Name)
	if err != nil {
		// Es importante distinguir entre "no encontrado" y un error técnico.
		if err == sql.ErrNoRows {
			return u, fmt.Errorf("escaneando usuario: %w", err)
		}
		return u, fmt.Errorf("error escaneando usuario: %w", err)
	}
	// Retornamos el usuario!
	return u, nil
}

// GetAllUsers lista todos los usuarios mapeándolos a un slice de structs.
func (r *UserRepo) GetAllUsers(ctx context.Context) ([]domain.User, error) {
	// Preparamos la consulta...
	query := `SELECT id, name FROM users`

	// QueryContext se usa para múltiples filas.
	rows, err := r.Store.Db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("error consultando usuarios: %w", err)
	}
	// IMPORTANTE: Siempre cerrar el cursor de filas para no dejar conexiones abiertas.
	defer rows.Close()

	// Creamos un slice de Users para almacenarlos.
	var users []domain.User

	// Iteramos sobre las filas.
	for rows.Next() {
		var u = domain.User{}
		// Mapeamos la fila actual al struct temporal u.
		if err := rows.Scan(&u.Id, &u.Name); err != nil {
			return nil, fmt.Errorf("error escaneando fila de usuario: %w", err)
		}
		// Añadimos el struct al slice.
		users = append(users, u)
	}
	// Siempre chequear si hubo un error durante la iteración.
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error durante la iteracion de usuarios: %w", err)
	}
	return users, nil
}

// CreateUser crea un nuevo usuario
func (r *UserRepo) CreateUser(ctx context.Context, name string) (int64, error) {
	// Armamos la consulta...
	query := `INSERT INTO users (name)
	VALUES (?);`
	// Ejecutamos la consulta
	result, err := r.Store.Db.ExecContext(ctx, query, name)
	if err != nil {
		return 0, fmt.Errorf("ejecutando consulta: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (r *UserRepo) DeleteUser(ctx context.Context, id int64) error {
	// Armamos consulta...
	query := `DELETE FROM users WHERE id=?;`

	// Ejecutamos la consulta
	result, err := r.Store.Db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("ejecutando delete: %w", err)
	}
	rows_affected, err := result.RowsAffected()
	if err != nil || rows_affected == 0 {
		return fmt.Errorf("rows afectados durante consulta: %w", err)
	}
	return nil
}

// UpdateUser actualiza un registro de usuario
func (r *UserRepo) UpdateUser(ctx context.Context, id int64) error {
	// Armamos la consulta
	query := `UPDATE FROM users WHERE id = ?`

	result, err := r.Store.Db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("ejecutando consulta: %w", err)
	}
	rows_affected, err := result.RowsAffected()
	if err != nil || rows_affected == 0 {
		return fmt.Errorf("rows affected: %w", err)
	}
	return nil
}
