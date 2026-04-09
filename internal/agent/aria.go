// Package agent — aria.go es el orquestador central del sistema.
//
// Aria gestiona el flujo conversacional:
//   - Recibe mensajes (texto, audio, imagen)
//   - Gestiona sesiones LLM por usuario
//   - Ejecuta tool calls y entrega respuestas vía Messenger
//   - Administra recursos (DB, Logger, LLM) para los módulos
//
// Aria NO contiene lógica de negocio. Los dominios viven en Module implementations.
// Archivos relacionados:
//   - aria_provision.go  → lifecycle de módulos, Start(), SetMessenger()
//   - aria_chat.go       → Chat(), buildPrompt(), sesión LLM
//   - aria_memory_tools.go → core tools: remember, save_product_alias
package agent

import (
	"database/sql"
	"sync"
	"time"

	"github.com/charmbracelet/log"

	agentllm "fito/internal/agent/llm"
)

// Aria orquesta el flujo conversacional: recibe mensajes → gestiona sesión LLM →
// despacha tool calls a módulos → entrega respuesta a través del Messenger.
type Aria struct {
	llm         agentllm.LLM
	synthesizer agentllm.Synthesizer // nil si TTS no configurado
	messenger   Messenger            // nil si no se inyectó
	executor    *Executor
	db          *sql.DB       // el agente es dueño de la DB
	opsLog      OperationsLog // nil si no configurado — para revert_last_action
	loyverse    LoyverseAPI
	memory      Memory // memoria persistente (Engram en prod)
	sessions    *agentllm.SessionManager
	logger      *log.Logger
	registry    *ToolRegistry

	// modules — plug-and-play, pueden satisfacer Module, DataReader, DataWriter o DataPort.
	// El agente no sabe qué módulos existen. Solo itera esta slice.
	modules []Module

	// Persona activa por usuario — permite ajustar el prompt en runtime.
	userPersonas map[string]Persona
	personaMu    sync.RWMutex
}

// New crea una Aria con arquitectura de módulos.
//
// Provisiona recursos para cada módulo:
//  1. Ejecuta Schema() (migraciones).
//  2. Llama Init() con PortDeps (DB, Logger, LLM, Loyverse, Messenger).
//  3. Registra tools vía type assertions: DataReader, DataWriter, o DataPort (Gen1).
//  4. Registra las tools core del agente (memoria).
func New(llm agentllm.LLM, db *sql.DB, mem Memory, logger *log.Logger, modules []Module, opts ...Option) *Aria {
	a := &Aria{
		llm:          llm,
		db:           db,
		memory:       mem,
		logger:       logger.WithPrefix("Aria 🧠"),
		modules:      modules,
		userPersonas: make(map[string]Persona),
	}
	for _, opt := range opts {
		opt(a)
	}

	a.registry = NewToolRegistry()
	a.provisionModules()
	a.registerCoreTools()

	a.executor = NewExecutor(a.registry, a.logger)
	a.sessions = agentllm.NewSessionManager(
		30*time.Minute,
		logger.GetLevel() == log.DebugLevel,
		logger,
	)
	return a
}

// ── Option ──────────────────────────────────────────────────────────────────────

// Option configura Aria en construcción (functional options pattern).
type Option func(*Aria)

// WithSynthesizer configura el motor TTS para responder con notas de voz.
func WithSynthesizer(s agentllm.Synthesizer) Option {
	return func(a *Aria) { a.synthesizer = s }
}

// WithMessenger inyecta un Messenger para entrega de respuestas.
func WithMessenger(m Messenger) Option {
	return func(a *Aria) { a.messenger = m }
}

// WithOpsLog inyecta el backend de operations log para habilitar revert_last_action.
func WithOpsLog(o OperationsLog) Option {
	return func(a *Aria) { a.opsLog = o }
}
