package application

import (
	"fito/internal/domain"

	"github.com/charmbracelet/log"
)

type UserService struct {
	UserRepository domain.UserRepository
	Logger         *log.Logger
}

func NewService(user_repo domain.UserRepository, logger *log.Logger) *UserService {
	return &UserService{UserRepository: user_repo, Logger: logger}
}
