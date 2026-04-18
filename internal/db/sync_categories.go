package db

import (
	"context"
	"fmt"

	"fito/internal/loyverse"
)

func (s *SQLite) UpsertCategories(ctx context.Context, cats []loyverse.Category) error {
	if len(cats) == 0 {
		return nil
	}
	query := `INSERT INTO categories (id, name) VALUES (?, ?)
	      ON CONFLICT(id) DO UPDATE SET name = excluded.name`
	for _, c := range cats {
		if _, err := s.Db.ExecContext(ctx, query, c.ID, c.Name); err != nil {
			return fmt.Errorf("db: upsert category %s: %w", c.ID, err)
		}
	}
	return nil
}
