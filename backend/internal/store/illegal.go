package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"radius/backend/internal/olt"
)

// IllegalONUView is an unregistered ONU with its OLT.
type IllegalONUView struct {
	olt.IllegalONU
	OLTID       int64     `json:"olt_id"`
	OLTName     string    `json:"olt_name"`
	POPID       *int64    `json:"pop_id"`
	FirstSeenAt time.Time `json:"first_seen_at"`
	LastSeenAt  time.Time `json:"last_seen_at"`
}

// ReplaceIllegalONUs makes the OLT's stored list match what a poll read at
// 'at'. ONUs already listed keep their first-seen time; ones no longer reported
// (registered or unplugged since) are removed.
func (s *Store) ReplaceIllegalONUs(ctx context.Context, oltID int64, at time.Time, list []olt.IllegalONU) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		ports := make([]string, len(list))
		serials := make([]string, len(list))
		for i, n := range list {
			ports[i], serials[i] = n.PONPort, n.Serial
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM illegal_onus i
			WHERE i.olt_id = $1
			  AND NOT EXISTS (SELECT 1 FROM unnest($2::text[], $3::text[]) AS k(pon_port, serial)
			                  WHERE k.pon_port = i.pon_port AND k.serial = i.serial)`,
			oltID, ports, serials); err != nil {
			return err
		}
		batch := &pgx.Batch{}
		for _, n := range list {
			batch.Queue(`
				INSERT INTO illegal_onus (olt_id, pon_port, serial, loid, registered_at, first_seen_at, last_seen_at)
				VALUES ($1, $2, $3, $4, $5, $6, $6)
				ON CONFLICT (olt_id, pon_port, serial) DO UPDATE
				SET loid = EXCLUDED.loid, registered_at = EXCLUDED.registered_at, last_seen_at = EXCLUDED.last_seen_at`,
				oltID, n.PONPort, n.Serial, n.LOID, n.RegisteredAt, at)
		}
		return tx.SendBatch(ctx, batch).Close()
	})
}

func (s *Store) ListIllegalONUs(ctx context.Context) ([]IllegalONUView, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT i.pon_port, i.serial, i.loid, i.registered_at, i.first_seen_at, i.last_seen_at,
		       o.id, o.name, o.pop_id
		FROM illegal_onus i
		JOIN olts o ON o.id = i.olt_id
		ORDER BY i.first_seen_at DESC, o.name, i.pon_port, i.serial`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (IllegalONUView, error) {
		var v IllegalONUView
		err := row.Scan(&v.PONPort, &v.Serial, &v.LOID, &v.RegisteredAt, &v.FirstSeenAt, &v.LastSeenAt,
			&v.OLTID, &v.OLTName, &v.POPID)
		return v, err
	})
}

func (s *Store) CountIllegalONUs(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM illegal_onus`).Scan(&n)
	return n, err
}

// IllegalONUListed reports whether the last poll of the OLT listed the serial
// as unregistered on the port.
func (s *Store) IllegalONUListed(ctx context.Context, oltID int64, ponPort, serial string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM illegal_onus
		WHERE olt_id = $1 AND pon_port = $2 AND upper(serial) = upper($3))`, oltID, ponPort, serial).Scan(&ok)
	return ok, err
}
