package db

import (
	"context"
	"time"
)

func (s *SQLite) GetLastSyncTime(ctx context.Context, key string) (time.Time, error) {
	var lastStr string
	err := s.Db.QueryRowContext(ctx, `SELECT last_sync_at FROM sync_meta WHERE key = ?`, key).Scan(&lastStr)
	if err != nil {
		return time.Now().UTC().AddDate(0, 0, -30), nil
	}
	t, err := time.Parse(timeFormat, lastStr)
	if err != nil {
		return time.Now().UTC().AddDate(0, 0, -30), nil
	}
	return t, nil
}

func (s *SQLite) UpdateLastSyncTime(ctx context.Context, key string, t time.Time) error {
	query := `INSERT INTO sync_meta (key, last_sync_at) VALUES (?, ?)
      ON CONFLICT(key) DO UPDATE SET last_sync_at = excluded.last_sync_at`
	_, err := s.Db.ExecContext(ctx, query, key, t.UTC().Format(timeFormat))
	if err != nil {
		s.Logger.Error("Error actualizando cursor de sync", "key", key, "err", err)
	}
	return err
}
