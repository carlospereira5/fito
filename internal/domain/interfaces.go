package domain

import "context"

type UserRepository interface {
	// Operaciones de un Repositorio.
	GetUserByID(ctx context.Context, id int64) (User, error)
	GetAllUsers(ctx context.Context) ([]User, error)
	CreateUser(ctx context.Context, name string) (int64, error)
	DeleteUser(ctx context.Context, id int64) error
	UpdateUser(ctx context.Context, id int64) error
}
