// Package agent — memory.go define la interfaz de memoria persistente del agente.
//
// La memoria es una responsabilidad CORE del agente, no de los módulos.
// Es cross-cutting: perfil de usuario, memorias, aliases, preferencias.
//
// En producción se respalda con Engram (MCP). En tests o dev se puede
// usar una implementación en memoria o SQLite directa.
package agent

import "context"

// Memory abstrae el sistema de memoria persistente del agente.
// La implementación concreta puede ser Engram (MCP), SQLite local, o un mock.
//
// El agente usa Memory para:
//   - Enriquecer el prompt con contexto del usuario (perfil, memorias, aliases).
//   - Exponer tools al LLM para guardar/recuperar información (remember, save_alias).
//   - Persistir aprendizaje entre sesiones.
type Memory interface {
	MemoryReader
	MemoryWriter
}

// MemoryReader — acceso de lectura a la memoria del agente.
// Usado en prompt building y para consultas del LLM.
type MemoryReader interface {
	// GetUserProfile retorna el perfil del usuario (nombre, rol, notas).
	GetUserProfile(ctx context.Context, userID string) (UserProfile, error)

	// GetUserMemories retorna las memorias guardadas para un usuario.
	GetUserMemories(ctx context.Context, userID string) ([]UserMemory, error)

	// GetAliases retorna los aliases aprendidos para un usuario.
	// Limit controla cuántos devolver (0 = todos).
	GetAliases(ctx context.Context, userID string, limit int) ([]Alias, error)

	// Search busca memorias y aliases por texto libre.
	// Útil para recall semántico ("¿qué sé de este usuario sobre cigarros?").
	Search(ctx context.Context, userID string, query string) ([]UserMemory, error)
}

// MemoryWriter — operaciones de escritura en la memoria del agente.
// Usado por los handlers de tools como remember y save_product_alias.
type MemoryWriter interface {
	// SaveMemory guarda una memoria sobre el usuario.
	SaveMemory(ctx context.Context, userID, content string) (int64, error)

	// UpdateMemory reemplaza el contenido de una memoria por su ID.
	// Retorna error si el ID no pertenece al userID (aislamiento por usuario).
	UpdateMemory(ctx context.Context, userID string, id int64, content string) error

	// DeleteMemory elimina una memoria por su ID.
	// Retorna error si el ID no pertenece al userID (aislamiento por usuario).
	DeleteMemory(ctx context.Context, userID string, id int64) error

	// SaveAlias guarda un alias aprendido (ej: "cocas" → "Coca-Cola 350ml").
	SaveAlias(ctx context.Context, userID, entityType, entityID, canonical, alias string) error

	// UpsertProfile crea o actualiza el perfil del usuario.
	UpsertProfile(ctx context.Context, profile UserProfile) error
}

// UserProfile contiene la información del usuario que enriquece el prompt.
type UserProfile struct {
	UserID string
	Name   string
	Role   string
	Notes  string
}

// UserMemory es un dato aprendido sobre el usuario.
type UserMemory struct {
	ID      int64
	Content string
}

// Alias es un atajo aprendido (ej: "cocas" → Coca-Cola).
type Alias struct {
	Alias     string
	Canonical string
	EntityID  string
}
