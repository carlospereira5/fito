package db

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/charmbracelet/log"
	_ "modernc.org/sqlite"
)

// SQLite representa nuestra base de datos.
type SQLite struct {
	Db     *sql.DB
	Logger *log.Logger
}

// NewDB abre una conexión a SQLite con configuraciones optimizadas.
func NewDB(path string, logger *log.Logger) (*SQLite, error) {
	// Configuramos pragmas esenciales para SQLite:
	// - journal_mode=WAL: Permite lecturas y escrituras simultáneas.
	// - foreign_keys=1: Activa la integridad referencial.
	// - busy_timeout=5000: Espera hasta 5s si la DB está bloqueada antes de fallar.
	dsn := path
	if !strings.Contains(dsn, "?") {
		dsn += "?"
	} else {
		dsn += "&"
	}
	dsn += "_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"

	logger.Info("Abriendo base de datos", "path", path)

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("error al abrir sqlite: %w", err)
	}

	if err := db.Ping(); err != nil {
		logger.Error("Error al hacer Ping a la base de datos!")
		return nil, fmt.Errorf("error al conectar con la base de datos: %w", err)
	}

	// Para SQLite, limitar a 1 conexión de escritura es una buena práctica
	// para evitar errores de "database is locked" en escrituras concurrentes.
	db.SetMaxOpenConns(1)

	return &SQLite{
		Db:     db,
		Logger: logger,
	}, nil
}

// Close cierra la conexión de forma segura.
func (s *SQLite) Close() error {
	s.Logger.Info("Cerrando base de datos")
	return s.Db.Close()
}
