// Package agent — port.go define los contratos de módulos para el agente.
//
// Hay dos generaciones de interfaz aquí:
//
//  1. DataPort (generación actual): interfaz monolítica con Tools()/Handle()/PromptSection().
//     Usada por los módulos existentes (inventory, accounting).
//
//  2. Module + DataReader + DataWriter (nueva generación): interfaces segregadas.
//     Los módulos implementan solo lo que necesitan.
//     DataPort = DataReader + DataWriter (alias de compatibilidad hacia adelante).
//
// La migración es incremental: el agente acepta ambas generaciones vía type assertions.
package agent

import (
	"context"
	"database/sql"

	"github.com/charmbracelet/log"

	agentllm "aria/internal/agent/llm"
	"aria/internal/resources/loyverse"
)

// LoyverseAPI — admin operations on Loyverse inventory.
// Defined on the consumer side (agent) per clean architecture principles.
type LoyverseAPI interface {
	GetAllItems(ctx context.Context) ([]loyverse.Item, error)
	ResetNegativeStockLevels(ctx context.Context) (ok int, failed int, err error)
	ResetAllItemCosts(ctx context.Context) (ok int, failed int, err error)
	UpdateStockBatch(ctx context.Context, updates map[string]float64) (ok int, failed int, err error)
}

// ── Generación 1: DataPort (interfaz existente, no tocar) ──────────────────────

// DataPort — contrato que todo módulo/dominio implementa para conectarse al agente.
//
// Lifecycle:
//  1. El agente llama Schema() y ejecuta las migraciones.
//  2. El agente llama Init(deps) con los recursos provisionados.
//  3. El agente llama Tools() para registrar las herramientas en el registry.
//  4. Durante cada sesión, el agente llama PromptSection() para construir el prompt.
//  5. Cuando el LLM invoca una tool, el agente rutea a Handle().
type DataPort interface {
	// Name identifica al módulo. Debe ser único, lowercase, sin espacios.
	Name() string

	// Schema retorna las sentencias SQL de migración que este módulo necesita.
	// El agente las ejecuta en orden durante startup, ANTES de Init().
	Schema() []string

	// Init recibe los recursos provisionados por el agente.
	Init(deps PortDeps) error

	// Tools retorna las definiciones de herramientas que este módulo expone al LLM.
	Tools() []agentllm.ToolDef

	// Handle ejecuta una tool call por nombre.
	Handle(ctx context.Context, tool string, args map[string]any) (map[string]any, error)

	// PromptSection retorna contexto dinámico para inyectar en el system prompt.
	// Retornar "" si el módulo no necesita inyectar contexto.
	PromptSection(ctx context.Context, userID string) string
}

// ── Generación 2: interfaces segregadas ───────────────────────────────────────

// Module es el contrato base que todo módulo de nueva generación debe satisfacer.
type Module interface {
	// Name retorna el identificador del módulo (ej: "inventory", "accounting").
	Name() string
	// Schema retorna sentencias SQL a ejecutar en startup (CREATE TABLE IF NOT EXISTS, etc.).
	// Retornar nil si el módulo no requiere schema propio.
	Schema() []string
	// Init recibe los recursos provisionados por el agente. Llamado una vez en startup.
	Init(deps PortDeps) error
}

// DataReader provee datos y contexto AL agente (lado lectura).
// Implementar para: consultas al catálogo, analíticas, inyección de prompt.
type DataReader interface {
	Module
	// PromptSection retorna un bloque de contexto para el system prompt.
	// Retornar "" si no se necesita contexto para este usuario/sesión.
	PromptSection(ctx context.Context, userID string) string
	// ReadTools retorna las tool definitions que el LLM puede invocar para operaciones de lectura.
	ReadTools() []agentllm.ToolDef
	// Read ejecuta una tool call de lectura y retorna el resultado.
	Read(ctx context.Context, tool string, args map[string]any) (map[string]any, error)
}

// DataWriter muta estado en el mundo (lado escritura).
// Implementar para: registrar records, enviar mensajes, actualizar APIs externas.
type DataWriter interface {
	Module
	// WriteTools retorna las tool definitions que el LLM puede invocar para operaciones de escritura.
	WriteTools() []agentllm.ToolDef
	// Write ejecuta una tool call de escritura y retorna el resultado.
	Write(ctx context.Context, tool string, args map[string]any) (map[string]any, error)
}

// backgroundModule es una interfaz opcional para módulos con loops en background.
// El agente llama Start() después de provisionar todos los módulos.
type backgroundModule interface {
	Module
	Start(ctx context.Context) error
}

// AgentOperationRecord es un registro de operación reversible retornado por PortDB.
// Definido aquí para romper la dependencia circular entre agent y db.
type AgentOperationRecord struct {
	ID           int64
	UserID       string
	OpType       string
	Description  string
	UndoTool     string
	UndoArgsJSON string
}

// ── PortDeps — recursos provisionados por el agente ───────────────────────────

// PortDeps son los recursos que el agente provisiona para cada módulo en Init.
// Los módulos usan solo lo que necesitan — los campos no usados pueden ser nil.
type PortDeps struct {
	// DB es el handle de base de datos provisionado por el agente.
	// El módulo opera sobre las tablas que declaró en Schema().
	DB PortDB

	// Logger con prefijo del módulo (ej: "inventory", "accounting").
	Logger *log.Logger

	// LLM para módulos que necesitan visión o análisis (ej: OCR de facturas).
	// Puede ser nil — verificar antes de usar.
	LLM agentllm.LLM

	// Loyverse is the interface for Loyverse API operations. nil if not configured.
	Loyverse LoyverseAPI

	// Messenger es la interfaz de envío de mensajes.
	// nil hasta que SetMessenger() sea llamado en el agente.
	Messenger Messenger

}

// PortDB — acceso controlado a la base de datos.
// Es una interfaz sobre *sql.DB que el agente puede interceptar
// para métricas, auditoría o rate limiting si fuera necesario.
type PortDB interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// OperationsLog persiste y recupera operaciones reversibles por usuario.
// Separado de PortDB para que *sql.DB siga satisfaciendo PortDB sin modificaciones.
// El agente core y los módulos usan esta interfaz para el log de undo.
type OperationsLog interface {
	SaveAgentOperation(ctx context.Context, userID, opType, description, undoTool string, undoArgs map[string]any) error
	GetLastAgentOperation(ctx context.Context, userID string) (*AgentOperationRecord, error)
	DeleteAgentOperation(ctx context.Context, id int64) error
}
