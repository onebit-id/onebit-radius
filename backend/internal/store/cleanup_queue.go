package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type CleanupJobRecord struct {
	ID         string                 `json:"id"`
	StartedBy  string                 `json:"started_by"`
	StartedAt  time.Time              `json:"started_at"`
	FinishedAt *time.Time             `json:"finished_at,omitempty"`
	Status     string                 `json:"status"`
	Total      int                    `json:"total"`
	Processed  int                    `json:"processed"`
	Deleted    int                    `json:"deleted"`
	Failed     int                    `json:"failed"`
	Unverified int                    `json:"unverified"`
	Error      string                 `json:"error,omitempty"`
	Results    []CleanupJobItemRecord `json:"results,omitempty"`
}

type CleanupJobItemRecord struct {
	ID          int64      `json:"-"`
	JobID       string     `json:"-"`
	OLTID       int64      `json:"olt_id"`
	PONPort     string     `json:"pon_port"`
	ONUID       int        `json:"onu_id"`
	Serial      string     `json:"serial"`
	OLTName     string     `json:"olt_name"`
	Description string     `json:"description"`
	DeviceType  string     `json:"-"`
	Category    string     `json:"-"`
	Status      string     `json:"status"`
	Message     string     `json:"message,omitempty"`
	ProcessedAt *time.Time `json:"-"`
}

func (s *Store) CreateCleanupJob(ctx context.Context, job CleanupJobRecord, items []CleanupJobItemRecord) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO cleanup_jobs (id, started_by, started_at, status, total, processed, deleted, failed, unverified)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			job.ID, job.StartedBy, job.StartedAt, job.Status, job.Total, job.Processed, job.Deleted, job.Failed, job.Unverified,
		)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return nil
		}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"cleanup_job_items"},
			[]string{"job_id", "olt_id", "pon_port", "onu_id", "serial", "olt_name", "description", "device_type", "category", "status", "message", "processed_at"},
			pgx.CopyFromSlice(len(items), func(i int) ([]any, error) {
				it := items[i]
				return []any{job.ID, it.OLTID, it.PONPort, it.ONUID, it.Serial, it.OLTName, it.Description, it.DeviceType, it.Category, it.Status, it.Message, it.ProcessedAt}, nil
			}))
		return err
	})
}

func scanCleanupJob(row pgx.CollectableRow) (CleanupJobRecord, error) {
	var j CleanupJobRecord
	err := row.Scan(&j.ID, &j.StartedBy, &j.StartedAt, &j.FinishedAt, &j.Status, &j.Total, &j.Processed, &j.Deleted, &j.Failed, &j.Unverified, &j.Error)
	return j, err
}

func scanCleanupJobItem(row pgx.CollectableRow) (CleanupJobItemRecord, error) {
	var it CleanupJobItemRecord
	err := row.Scan(&it.ID, &it.JobID, &it.OLTID, &it.PONPort, &it.ONUID, &it.Serial, &it.OLTName, &it.Description, &it.DeviceType, &it.Category, &it.Status, &it.Message, &it.ProcessedAt)
	return it, err
}

func (s *Store) GetRunningCleanupJob(ctx context.Context) (CleanupJobRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, started_by, started_at, finished_at, status, total, processed, deleted, failed, unverified, error
		FROM cleanup_jobs
		WHERE status = 'running'
		ORDER BY started_at DESC
		LIMIT 1`)
	if err != nil {
		return CleanupJobRecord{}, err
	}
	defer rows.Close()
	j, err := pgx.CollectExactlyOneRow(rows, scanCleanupJob)
	if errors.Is(err, pgx.ErrNoRows) {
		return CleanupJobRecord{}, ErrNotFound
	}
	return j, err
}

func (s *Store) GetLatestCleanupJob(ctx context.Context, includeItems bool) (CleanupJobRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, started_by, started_at, finished_at, status, total, processed, deleted, failed, unverified, error
		FROM cleanup_jobs
		ORDER BY started_at DESC
		LIMIT 1`)
	if err != nil {
		return CleanupJobRecord{}, err
	}
	defer rows.Close()
	j, err := pgx.CollectExactlyOneRow(rows, scanCleanupJob)
	if errors.Is(err, pgx.ErrNoRows) {
		return CleanupJobRecord{}, ErrNotFound
	}
	if err != nil {
		return CleanupJobRecord{}, err
	}
	if includeItems && j.Status == "done" {
		itemRows, err := s.pool.Query(ctx, `
			SELECT id, job_id, olt_id, pon_port, onu_id, serial, olt_name, description, device_type, category, status, message, processed_at
			FROM cleanup_job_items
			WHERE job_id = $1
			ORDER BY id`, j.ID)
		if err != nil {
			return CleanupJobRecord{}, err
		}
		defer itemRows.Close()
		j.Results, err = pgx.CollectRows(itemRows, scanCleanupJobItem)
		if err != nil {
			return CleanupJobRecord{}, err
		}
	}
	return j, nil
}

func (s *Store) ListPendingCleanupItems(ctx context.Context, jobID string) ([]CleanupJobItemRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, job_id, olt_id, pon_port, onu_id, serial, olt_name, description, device_type, category, status, message, processed_at
		FROM cleanup_job_items
		WHERE job_id = $1 AND status = 'pending'
		ORDER BY id`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows(rows, scanCleanupJobItem)
}

func (s *Store) UpdateCleanupJobItems(ctx context.Context, jobID string, items []CleanupJobItemRecord) error {
	if len(items) == 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		batch := &pgx.Batch{}
		now := time.Now()
		for _, it := range items {
			batch.Queue(`
				UPDATE cleanup_job_items
				SET status = $2, message = $3, processed_at = $4
				WHERE id = $1`,
				it.ID, it.Status, it.Message, now)
		}
		br := tx.SendBatch(ctx, batch)
		for range items {
			if _, err := br.Exec(); err != nil {
				br.Close()
				return err
			}
		}
		if err := br.Close(); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE cleanup_jobs j
			SET
				processed = COALESCE((SELECT COUNT(*) FROM cleanup_job_items WHERE job_id = j.id AND status <> 'pending'), 0),
				deleted = COALESCE((SELECT COUNT(*) FROM cleanup_job_items WHERE job_id = j.id AND status = 'deleted'), 0),
				failed = COALESCE((SELECT COUNT(*) FROM cleanup_job_items WHERE job_id = j.id AND status = 'failed'), 0),
				unverified = COALESCE((SELECT COUNT(*) FROM cleanup_job_items WHERE job_id = j.id AND status = 'unverified'), 0)
			WHERE j.id = $1`, jobID)
		return err
	})
}

func (s *Store) FinishCleanupJob(ctx context.Context, jobID, status, errMsg string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE cleanup_jobs j
		SET
			status = $2,
			error = $3,
			finished_at = now(),
			processed = COALESCE((SELECT COUNT(*) FROM cleanup_job_items WHERE job_id = j.id AND status <> 'pending'), 0),
			deleted = COALESCE((SELECT COUNT(*) FROM cleanup_job_items WHERE job_id = j.id AND status = 'deleted'), 0),
			failed = COALESCE((SELECT COUNT(*) FROM cleanup_job_items WHERE job_id = j.id AND status = 'failed'), 0),
			unverified = COALESCE((SELECT COUNT(*) FROM cleanup_job_items WHERE job_id = j.id AND status = 'unverified'), 0)
		WHERE j.id = $1`, jobID, status, errMsg)
	return err
}
