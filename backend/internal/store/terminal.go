package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Terminal log kinds.
const (
	TerminalOpen    = "open"
	TerminalCommand = "command"
	TerminalClose   = "close"
)

type TerminalLog struct {
	ID        int64     `json:"id"`
	OLTID     *int64    `json:"olt_id"`
	OLTName   string    `json:"olt_name"`
	Username  string    `json:"username"`
	Kind      string    `json:"kind"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) AddTerminalLog(ctx context.Context, l TerminalLog) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO terminal_logs (olt_id, olt_name, username, kind, text) VALUES ($1, $2, $3, $4, $5)`,
		l.OLTID, l.OLTName, l.Username, l.Kind, l.Text)
	return err
}

// ListTerminalLogs returns the newest entries for one OLT, newest first.
func (s *Store) ListTerminalLogs(ctx context.Context, oltID int64, limit int) ([]TerminalLog, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, olt_id, olt_name, username, kind, text, created_at
		FROM terminal_logs WHERE olt_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2`, oltID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (TerminalLog, error) {
		var l TerminalLog
		err := row.Scan(&l.ID, &l.OLTID, &l.OLTName, &l.Username, &l.Kind, &l.Text, &l.CreatedAt)
		return l, err
	})
}
