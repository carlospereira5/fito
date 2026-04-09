// Package sync orquesta la sincronización periódica entre Loyverse y SQLite.
// Cada tipo de dato tiene su propio ticker e intervalo configurable.
package sync

import (
	"context"
	"time"

	"fito/internal/db"
	"fito/internal/loyverse"

	"github.com/charmbracelet/log"
)

const (
	// overlapWindow se resta al cursor en cada sync incremental para no perder
	// eventos que llegaron tarde o con timestamp levemente anterior al corte.
	overlapWindow = 24 * time.Hour
)

// Config contiene los intervalos independientes para cada tipo de sync.
// Receipts es el más crítico — dispara el motor FIFO.
type Config struct {
	ReceiptsInterval time.Duration
	ItemsInterval    time.Duration
	CatsInterval     time.Duration
	ShiftsInterval   time.Duration
}

// DefaultConfig retorna intervalos conservadores para producción.
func DefaultConfig() Config {
	return Config{
		ReceiptsInterval: 30 * time.Second,
		ItemsInterval:    5 * time.Minute,
		CatsInterval:     30 * time.Minute,
		ShiftsInterval:   5 * time.Minute,
	}
}

// Service orquesta la sincronización periódica de datos entre Loyverse y SQLite.
type Service struct {
	store  *db.SQLite
	client *loyverse.Client
	cfg    Config
	logger *log.Logger
}

// NewService crea el servicio de sincronización con intervalos configurables por tipo.
func NewService(store *db.SQLite, client *loyverse.Client, cfg Config, logger *log.Logger) *Service {
	return &Service{
		store:  store,
		client: client,
		cfg:    cfg,
		logger: logger.WithPrefix("Sync 🔄"),
	}
}

// Start lanza 4 tickers independientes.
// Receipts es el más frecuente — es el trigger del motor FIFO.
// Se bloquea hasta que ctx se cancela.
func (s *Service) Start(ctx context.Context) {
	s.logger.Info("Iniciando sincronización",
		"receipts", s.cfg.ReceiptsInterval,
		"items", s.cfg.ItemsInterval,
		"cats", s.cfg.CatsInterval,
		"shifts", s.cfg.ShiftsInterval,
	)

	// Sync inicial completo en startup (ventana de 30 días en primera ejecución).
	s.syncCategories(ctx)
	s.syncItemsAndStock(ctx)
	s.syncReceipts(ctx)
	s.syncShifts(ctx)

	receiptsTicker := time.NewTicker(s.cfg.ReceiptsInterval)
	itemsTicker := time.NewTicker(s.cfg.ItemsInterval)
	catsTicker := time.NewTicker(s.cfg.CatsInterval)
	shiftsTicker := time.NewTicker(s.cfg.ShiftsInterval)
	defer receiptsTicker.Stop()
	defer itemsTicker.Stop()
	defer catsTicker.Stop()
	defer shiftsTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("Servicio de sincronización detenido")
			return
		case <-receiptsTicker.C:
			s.syncReceipts(ctx)
		case <-itemsTicker.C:
			s.syncItemsAndStock(ctx)
		case <-catsTicker.C:
			s.syncCategories(ctx)
		case <-shiftsTicker.C:
			s.syncShifts(ctx)
		}
	}
}
