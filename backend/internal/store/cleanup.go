package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type CleanupLogRecord struct {
	ID          int64     `json:"id"`
	DeletedAt   time.Time `json:"deleted_at"`
	DeletedBy   string    `json:"deleted_by"`
	OLTID       *int64    `json:"olt_id"`
	OLTName     string    `json:"olt_name"`
	PONPort     string    `json:"pon_port"`
	ONUID       int       `json:"onu_id"`
	Serial      string    `json:"serial"`
	Description string    `json:"description"`
	DeviceType  string    `json:"device_type"`
	Category    string    `json:"category"`
	Status      string    `json:"status"`
	Message     string    `json:"message"`
}

// RecordCleanupLogs stores deletion outcomes into cleanup_logs.
func (s *Store) RecordCleanupLogs(ctx context.Context, logs []CleanupLogRecord) error {
	if len(logs) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, l := range logs {
		batch.Queue(`
			INSERT INTO cleanup_logs (
				deleted_at, deleted_by, olt_id, olt_name, pon_port, onu_id,
				serial, description, device_type, category, status, message
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
			l.DeletedAt, l.DeletedBy, l.OLTID, l.OLTName, l.PONPort, l.ONUID,
			l.Serial, l.Description, l.DeviceType, l.Category, l.Status, l.Message,
		)
	}
	br := s.pool.SendBatch(ctx, batch)
	defer br.Close()
	for range logs {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return br.Close()
}

// ListCleanupLogs returns the most recent cleanup logs up to limit.
func (s *Store) ListCleanupLogs(ctx context.Context, limit int) ([]CleanupLogRecord, error) {
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, deleted_at, deleted_by, olt_id, olt_name, pon_port, onu_id,
		       serial, description, device_type, category, status, message
		FROM cleanup_logs
		ORDER BY deleted_at DESC, id DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (CleanupLogRecord, error) {
		var l CleanupLogRecord
		err := row.Scan(&l.ID, &l.DeletedAt, &l.DeletedBy, &l.OLTID, &l.OLTName, &l.PONPort, &l.ONUID,
			&l.Serial, &l.Description, &l.DeviceType, &l.Category, &l.Status, &l.Message)
		return l, err
	})
}

type CleanupSettings struct {
	Enabled       bool       `json:"enabled"`
	UpdatedAt     time.Time  `json:"updated_at"`
	UpdatedBy     string     `json:"updated_by"`
	LastRunAt     *time.Time `json:"last_run_at"`
	LastRunStatus string     `json:"last_run_status"`
}

func (s *Store) GetCleanupSettings(ctx context.Context) (CleanupSettings, error) {
	var cfg CleanupSettings
	err := s.pool.QueryRow(ctx, `
		SELECT enabled, updated_at, updated_by, last_run_at, last_run_status
		FROM cleanup_settings
		WHERE id = 1`).Scan(&cfg.Enabled, &cfg.UpdatedAt, &cfg.UpdatedBy, &cfg.LastRunAt, &cfg.LastRunStatus)
	return cfg, err
}

func (s *Store) SetCleanupEnabled(ctx context.Context, enabled bool, by string) (CleanupSettings, error) {
	var cfg CleanupSettings
	err := s.pool.QueryRow(ctx, `
		INSERT INTO cleanup_settings (id, enabled, updated_at, updated_by)
		VALUES (1, $1, now(), $2)
		ON CONFLICT (id) DO UPDATE
		SET enabled = EXCLUDED.enabled, updated_at = now(), updated_by = EXCLUDED.updated_by
		RETURNING enabled, updated_at, updated_by, last_run_at, last_run_status`,
		enabled, by).Scan(&cfg.Enabled, &cfg.UpdatedAt, &cfg.UpdatedBy, &cfg.LastRunAt, &cfg.LastRunStatus)
	return cfg, err
}

func (s *Store) RecordAutoCleanupRun(ctx context.Context, at time.Time, status string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE cleanup_settings SET last_run_at = $1, last_run_status = $2 WHERE id = 1`,
		at, status)
	return err
}
