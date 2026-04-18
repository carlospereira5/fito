package main

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/charmbracelet/log"
	"github.com/sashabaranov/go-openai"

	"fito/internal/agent"
	agentllm "fito/internal/agent/llm"
	"fito/internal/db"
	"fito/internal/loyverse"
	"fito/internal/modules/accounting"
	"fito/internal/modules/debts"
	"fito/internal/modules/inventory"
	"fito/internal/modules/purchasing"
	"fito/internal/modules/shifts"
	"fito/internal/modules/tasks"
	"fito/internal/modules/users"
	"fito/internal/sync"
	"fito/internal/whatsapp"
)

func main() {
	// ── Logger ────────────────────────────────────────────────────────────────
	logger := log.New(os.Stderr)
	if os.Getenv("LOG_LEVEL") == "debug" {
		logger.SetLevel(log.DebugLevel)
	}
	logger.Info("Iniciando Fito v1.0")

	// ── Base de datos ─────────────────────────────────────────────────────────
	dbPath := envOr("FITO_DB", "fito.db")
	store, err := db.NewDB(dbPath, logger)
	if err != nil {
		logger.Fatal("Error abriendo SQLite", "err", err)
	}
	defer store.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	if err := store.MigrateContext(ctx); err != nil {
		logger.Fatal("Error ejecutando migraciones", "err", err)
	}

	// ── LLM ───────────────────────────────────────────────────────────────────
	apiKey := mustEnv(logger, "OPENAI_API_KEY")
	model := envOr("OPENAI_MODEL", "gpt-4o-mini")
	baseURL := os.Getenv("OPENAI_BASE_URL")

	cfg := openai.DefaultConfig(apiKey)
	if baseURL != "" {
		cfg.BaseURL = baseURL
	}
	openaiClient := openai.NewClientWithConfig(cfg)

	// whisperClient opcional: si GROQ_API_KEY está presente, usarlo para Whisper.
	var whisperClient *openai.Client
	if groqKey := os.Getenv("GROQ_API_KEY"); groqKey != "" {
		groqCfg := openai.DefaultConfig(groqKey)
		groqCfg.BaseURL = "https://api.groq.com/openai/v1"
		whisperClient = openai.NewClientWithConfig(groqCfg)
	}

	llm := agentllm.NewOpenAILLM(openaiClient, model, model, whisperClient)

	// ── Repositorios ──────────────────────────────────────────────────────────
	repos := agent.Repos{
		Users:    db.NewUserRepo(store),
		Debts:    db.NewDebtRepo(store),
		Payments: db.NewDebtPaymentRepo(store),
		Tasks:    db.NewTaskRepo(store),
		Catalog:  db.NewLoyverseRepo(store),
	}

	// ── Módulos ───────────────────────────────────────────────────────────────
	modules := []agent.Module{
		users.New(),
		tasks.New(),
		debts.New(),
		inventory.New(),
		accounting.New(),
		shifts.New(),
		purchasing.New(),
	}

	// ── Agente ────────────────────────────────────────────────────────────────
	aria := agent.New(llm, store.Db, logger, modules,
		agent.WithRepos(repos),
	)
	aria.Start(ctx)

	// ── Sync de Loyverse ──────────────────────────────────────────────────────
	if loyverseToken := os.Getenv("LOYVERSE_TOKEN"); loyverseToken != "" {
		loyverseClient := loyverse.NewClient(loyverseToken, logger)
		syncSvc := sync.NewService(store, loyverseClient, sync.DefaultConfig(), logger)
		go syncSvc.Start(ctx)
		logger.Info("Sync de Loyverse activo")
	} else {
		logger.Warn("LOYVERSE_TOKEN no configurado — sync deshabilitado")
	}

	// ── WhatsApp ──────────────────────────────────────────────────────────────
	allowedRaw := os.Getenv("WHATSAPP_ALLOWED_NUMBERS")
	var allowed []string
	for _, n := range strings.Split(allowedRaw, ",") {
		if n = strings.TrimSpace(n); n != "" {
			allowed = append(allowed, n)
		}
	}

	waDB := envOr("WHATSAPP_DB", "whatsapp.db")
	groupJID := os.Getenv("WHATSAPP_GROUP_JID")

	bot, err := whatsapp.New(ctx, aria, waDB, allowed, groupJID, logger)
	if err != nil {
		logger.Fatal("Error iniciando WhatsApp bot", "err", err)
	}

	// Conectar el Messenger del bot al agente.
	aria.SetMessenger(whatsapp.NewMessenger(bot))

	logger.Info("Fito listo — esperando mensajes")
	if err := bot.Start(ctx); err != nil {
		logger.Error("WhatsApp bot detenido", "err", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func mustEnv(logger *log.Logger, key string) string {
	v := os.Getenv(key)
	if v == "" {
		logger.Fatal("Variable de entorno requerida no configurada", "key", key)
	}
	return v
}
