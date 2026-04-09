package memstore

import (
	"context"
	"fmt"
	"strings"
	"time"

	"fito/internal/agent"
)

// ── MemoryWriter ─────────────────────────────────────────────────────────────

func (s *SQLite) SaveMemory(ctx context.Context, userID, content string) (int64, error) {
	now := time.Now().Format(time.RFC3339)
	result, err := s.db.ExecContext(ctx,
		`INSERT INTO user_memories (jid, content, created_at) VALUES (?, ?, ?)`,
		userID, content, now)
	if err != nil {
		return 0, fmt.Errorf("memstore: save memory: %w", err)
	}
	return result.LastInsertId()
}

// UpdateMemory reemplaza el contenido de una memoria existente.
// El filtro AND jid = ? garantiza que un usuario no puede editar memorias ajenas.
func (s *SQLite) UpdateMemory(ctx context.Context, userID string, id int64, content string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE user_memories SET content = ? WHERE id = ? AND jid = ?`,
		content, id, userID)
	if err != nil {
		return fmt.Errorf("memstore: update memory: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("memstore: update memory rows affected: %w", err)
	}
	// Cero filas: el ID no existe o pertenece a otro usuario.
	if rows == 0 {
		return fmt.Errorf("memstore: memoria %d no encontrada para este usuario", id)
	}
	return nil
}

// DeleteMemory elimina una memoria por ID, verificando que pertenezca al usuario.
func (s *SQLite) DeleteMemory(ctx context.Context, userID string, id int64) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM user_memories WHERE id = ? AND jid = ?`,
		id, userID)
	if err != nil {
		return fmt.Errorf("memstore: delete memory: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("memstore: delete memory rows affected: %w", err)
	}
	// Cero filas: el ID no existe o no pertenece al usuario solicitante.
	if rows == 0 {
		return fmt.Errorf("memstore: memoria %d no encontrada para este usuario", id)
	}
	return nil
}

func (s *SQLite) SaveAlias(ctx context.Context, userID, entityType, entityID, canonical, alias string) error {
	now := time.Now().Format(time.RFC3339)
	normalized := strings.ToLower(strings.TrimSpace(alias))

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO aliases (entity_type, entity_id, canonical, alias, user_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(entity_type, alias, user_id) DO UPDATE SET
			entity_id = excluded.entity_id,
			canonical = excluded.canonical,
			used_count = used_count + 1
	`, entityType, entityID, canonical, normalized, userID, now)
	if err != nil {
		return fmt.Errorf("memstore: save alias: %w", err)
	}
	return nil
}

func (s *SQLite) UpsertProfile(ctx context.Context, profile agent.UserProfile) error {
	now := time.Now().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO user_profiles (jid, name, role, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET
			name = excluded.name, role = excluded.role,
			notes = excluded.notes, updated_at = excluded.updated_at
	`, profile.UserID, profile.Name, profile.Role, profile.Notes, now, now)
	if err != nil {
		return fmt.Errorf("memstore: upsert profile: %w", err)
	}
	return nil
}
