// Package memstore implementa agent.Memory con SQLite como backend.
//
// Esta es la implementación de transición. En producción se reemplazará
// por Engram (MCP), pero la interfaz se mantiene idéntica.
package memstore

import (
	"context"
	"database/sql"
	"fmt"

	"fito/internal/agent"
)

// SQLite implementa agent.Memory contra la DB local.
type SQLite struct {
	db *sql.DB
}

// New crea un Memory backed por SQLite.
func New(db *sql.DB) *SQLite {
	return &SQLite{db: db}
}

// Schema retorna las migraciones necesarias para las tablas de memoria.
// El agente debe ejecutar estas antes de usar el memstore.
func Schema() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS user_profiles (
			jid        TEXT PRIMARY KEY,
			name       TEXT NOT NULL DEFAULT '',
			role       TEXT NOT NULL DEFAULT '',
			notes      TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS user_memories (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			jid        TEXT NOT NULL,
			content    TEXT NOT NULL,
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_user_memories_jid ON user_memories(jid);`,
		`CREATE TABLE IF NOT EXISTS aliases (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL,
			entity_id   TEXT NOT NULL,
			canonical   TEXT NOT NULL,
			alias       TEXT NOT NULL,
			user_id     TEXT NOT NULL DEFAULT '',
			used_count  INTEGER NOT NULL DEFAULT 1,
			created_at  TEXT NOT NULL,
			UNIQUE(entity_type, alias, user_id)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_aliases_lookup ON aliases(entity_type, alias, user_id);`,
	}
}

// ── MemoryReader ────────────────────────────────────────────────────────────────

func (s *SQLite) GetUserProfile(ctx context.Context, userID string) (agent.UserProfile, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT jid, name, role, notes FROM user_profiles WHERE jid = ?`, userID)

	var p agent.UserProfile
	if err := row.Scan(&p.UserID, &p.Name, &p.Role, &p.Notes); err != nil {
		if err == sql.ErrNoRows {
			return agent.UserProfile{UserID: userID}, nil
		}
		return p, fmt.Errorf("memstore: get profile: %w", err)
	}
	return p, nil
}

func (s *SQLite) GetUserMemories(ctx context.Context, userID string) ([]agent.UserMemory, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, content FROM user_memories WHERE jid = ? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("memstore: get memories: %w", err)
	}
	defer rows.Close()

	var mems []agent.UserMemory
	for rows.Next() {
		var m agent.UserMemory
		if err := rows.Scan(&m.ID, &m.Content); err != nil {
			continue
		}
		mems = append(mems, m)
	}
	return mems, nil
}

func (s *SQLite) GetAliases(ctx context.Context, userID string, limit int) ([]agent.Alias, error) {
	query := `SELECT alias, canonical, entity_id FROM aliases
		WHERE user_id = ? ORDER BY used_count DESC`
	if limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", limit)
	}

	rows, err := s.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("memstore: get aliases: %w", err)
	}
	defer rows.Close()

	var aliases []agent.Alias
	for rows.Next() {
		var a agent.Alias
		if err := rows.Scan(&a.Alias, &a.Canonical, &a.EntityID); err != nil {
			continue
		}
		aliases = append(aliases, a)
	}
	return aliases, nil
}

func (s *SQLite) Search(ctx context.Context, userID string, query string) ([]agent.UserMemory, error) {
	// Búsqueda simple por LIKE. En Engram esto será FTS5 semántico.
	pattern := "%" + query + "%"
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, content FROM user_memories
		 WHERE jid = ? AND content LIKE ?
		 ORDER BY created_at DESC LIMIT 20`, userID, pattern)
	if err != nil {
		return nil, fmt.Errorf("memstore: search: %w", err)
	}
	defer rows.Close()

	var mems []agent.UserMemory
	for rows.Next() {
		var m agent.UserMemory
		if err := rows.Scan(&m.ID, &m.Content); err != nil {
			continue
		}
		mems = append(mems, m)
	}
	return mems, nil
}

// Compile-time check: SQLite satisface la interfaz completa agent.Memory.
// Los métodos de escritura están en sqlite_write.go.
var _ agent.Memory = (*SQLite)(nil)
