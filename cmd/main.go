package main

import (
	"context"
	"fito/internal/application"
	"fito/internal/db"
	"os"

	"github.com/charmbracelet/log"
)

func main() {
	ctx := context.Background()
	// 1. Iniciamos el logger
	logger := log.New(os.Stderr)
	logger.Info("Iniciando Fito!!")

	// 2. Iniciamos la base de datos
	store, err := db.NewDB("fito.db", logger)
	if err != nil {
		logger.Fatal("No se pudo conectar a la base de datos", "error", err)
	}
	// Nos aseguramos de cerrar la conexión al terminar la función main
	defer store.Close()

	// 3. Ejecutamos migraciones
	if err := store.MigrateContext(ctx); err != nil {
		logger.Fatal("Error ejecutando migraciones", "error", err)
	}

	// Dependency injection
	user_repo := db.NewUserRepo(store, logger)
	service := application.NewService(user_repo, logger)

}
