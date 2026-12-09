// Package store persists OLTs and ONU snapshots in PostgreSQL.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/olt"
)

var (
	ErrNotFound  = errors.New("data tidak ditemukan")
	ErrDuplicate = errors.New("nama atau kombinasi IP dan port OLT sudah terdaftar")
)

type OLT struct {
	ID               int64
	TenantID         int64
	Name             string
	Vendor           string
	IP               string
	TelnetPort       int
	Username         string
	PasswordEnc      []byte
	SNMPCommunityEnc []byte
	POPID            *int64
	LastPolledAt     *time.Time
	LastPollError    *string
	ClockSkewSeconds *int64
	ClockCheckedAt   *time.Time
	// Written by the worker's poller: when its current poll (or ONU delete)
	// started, nil when none runs, and when the next one is due.
	PollingSince *time.Time
	NextPollAt   *time.Time
	OnlineCount  int
	OfflineCount int
	UnknownCount int
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// OLTInput holds writable fields. On update, nil encrypted fields keep their
// stored value, while a nil POPID clears the location.
type OLTInput struct {
	TenantID         int64
	Name             string
	Vendor           string
	IP               string
	TelnetPort       int
	Username         string
	PasswordEnc      []byte
	SNMPCommunityEnc []byte
	POPID            *int64
}

type ONURecord struct {
	olt.ONU
	OfflineSince *time.Time `json:"offline_since"`
	FetchedAt    time.Time  `json:"fetched_at"`
}

type Store struct {
	pool *pgxpool.Pool
}

func (s *Store) InvalidateOfflineCountsCache() {}

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }
func (s *Store) Pool() *pgxpool.Pool   { return s.pool }

func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("gagal terhubung ke database: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

const oltSelect = `
SELECT o.id, o.tenant_id, o.name, o.vendor, o.ip, o.telnet_port, o.username, o.password_enc, o.snmp_community_enc, o.pop_id,
       o.last_polled_at, o.last_poll_error, o.clock_skew_seconds, o.clock_checked_at,
       o.polling_since, o.next_poll_at,
       COUNT(n.onu_id) FILTER (WHERE n.status = 'online'),
       COUNT(n.onu_id) FILTER (WHERE n.status = 'offline'),
       COUNT(n.onu_id) FILTER (WHERE n.status = 'unknown'),
       o.created_at, o.updated_at
FROM olts o LEFT JOIN onus n ON n.olt_id = o.id `

func scanOLT(row pgx.CollectableRow) (OLT, error) {
	var o OLT
	err := row.Scan(&o.ID, &o.TenantID, &o.Name, &o.Vendor, &o.IP, &o.TelnetPort, &o.Username, &o.PasswordEnc, &o.SNMPCommunityEnc, &o.POPID,
		&o.LastPolledAt, &o.LastPollError, &o.ClockSkewSeconds, &o.ClockCheckedAt,
		&o.PollingSince, &o.NextPollAt,
		&o.OnlineCount, &o.OfflineCount, &o.UnknownCount, &o.CreatedAt, &o.UpdatedAt)
	return o, err
}

func (s *Store) ListOLTs(ctx context.Context) ([]OLT, error) {
	rows, err := s.pool.Query(ctx, oltSelect+`GROUP BY o.id ORDER BY o.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanOLT)
}

func (s *Store) ListOLTsByTenant(ctx context.Context, tenantID *int64) ([]OLT, error) {
	if tenantID == nil {
		return s.ListOLTs(ctx)
	}
	rows, err := s.pool.Query(ctx, oltSelect+`WHERE o.tenant_id = $1 GROUP BY o.id ORDER BY o.name`, *tenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanOLT)
}

func (s *Store) GetOLT(ctx context.Context, id int64) (OLT, error) {
	rows, err := s.pool.Query(ctx, oltSelect+`WHERE o.id = $1 GROUP BY o.id`, id)
	if err != nil {
		return OLT{}, err
	}
	o, err := pgx.CollectExactlyOneRow(rows, scanOLT)
	if errors.Is(err, pgx.ErrNoRows) {
		return OLT{}, ErrNotFound
	}
	return o, err
}

func (s *Store) CreateOLT(ctx context.Context, in OLTInput) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO olts (tenant_id, name, vendor, ip, telnet_port, username, password_enc, snmp_community_enc, pop_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		in.TenantID, in.Name, in.Vendor, in.IP, in.TelnetPort, in.Username, in.PasswordEnc, in.SNMPCommunityEnc, in.POPID).Scan(&id)
	return id, mapErr(err)
}

func (s *Store) UpdateOLT(ctx context.Context, id int64, in OLTInput) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE olts SET name = $2, vendor = $3, ip = $4, telnet_port = $5, username = $6,
			password_enc = COALESCE($7, password_enc),
			snmp_community_enc = COALESCE($8, snmp_community_enc),
			pop_id = $9,
			updated_at = now()
		WHERE id = $1`,
		id, in.Name, in.Vendor, in.IP, in.TelnetPort, in.Username, in.PasswordEnc, in.SNMPCommunityEnc, in.POPID)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteOLT(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM olts WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RecordPollFailure keeps the previous snapshot and stores why polling failed.
func (s *Store) RecordPollFailure(ctx context.Context, oltID int64, at time.Time, msg string) error {
	_, err := s.pool.Exec(ctx, `UPDATE olts SET last_polled_at = $2, last_poll_error = $3 WHERE id = $1`, oltID, at, msg)
	return err
}

// ReplaceONUs atomically swaps the OLT's snapshot and clears its poll error.
func (s *Store) ReplaceONUs(ctx context.Context, oltID int64, at time.Time, onus []olt.ONU) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockOLTONUs(ctx, tx, oltID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT pon_port, onu_id, offline_since FROM onus WHERE olt_id = $1 AND offline_since IS NOT NULL`, oltID)
		if err != nil {
			return err
		}
		type onuKey struct {
			port string
			id   int
		}
		previous := map[onuKey]*time.Time{}
		var key onuKey
		var since *time.Time
		if _, err := pgx.ForEachRow(rows, []any{&key.port, &key.id, &since}, func() error {
			previous[key] = since
			return nil
		}); err != nil {
			return err
		}
		// Config and optical readings are read by a separate, slower poll, or
		// cut short; ONUs without them keep their stored values while the
		// serial is unchanged. Readings are only kept for ONUs still online.
		if err := keepUnreadDetails(ctx, tx, oltID, onus); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM onus WHERE olt_id = $1`, oltID); err != nil {
			return err
		}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"onus"},
			[]string{"olt_id", "pon_port", "onu_id", "serial", "device_type", "description", "status", "raw_state",
				"distance_m", "last_login_at", "last_down_at", "last_down_reason", "offline_since", "fetched_at",
				"temperature_c", "voltage_mv", "bias_ma", "tx_power_dbm", "rx_power_dbm", "pppoe_username",
				"client_name", "search_text", "pon_key", "config_read_at"},
			pgx.CopyFromSlice(len(onus), func(i int) ([]any, error) {
				n := onus[i]
				readAt := n.ConfigReadAt
				if n.ConfigRead {
					readAt = &at
				}
				return []any{oltID, n.PONPort, n.ONUID, n.Serial, n.DeviceType, n.Description, string(n.Status), n.RawState,
					n.DistanceM, n.LastLoginAt, n.LastDownAt, n.LastDownReason,
					offlineSince(n, previous[onuKey{n.PONPort, n.ONUID}], at), at,
					n.TemperatureC, n.VoltageMV, n.BiasMA, n.TxPowerDBm, n.RxPowerDBm, n.PPPoEUsername,
					clientName(n), searchText(n), ponKey(n.PONPort), readAt}, nil
			}))
		if err != nil {
			return err
		}
		if err := recordTransceiverHistoryTx(ctx, tx, oltID, at, readTransceivers(onus)); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE olts SET last_polled_at = $2, last_poll_error = NULL WHERE id = $1`, oltID, at)
		return err
	})
	if err == nil {
		s.InvalidateOfflineCountsCache()
	}
	return err
}

func mapErr(err error) error {
	switch {
	case isPgCode(err, "23505"):
		return ErrDuplicate
	case isPgCode(err, "23503"): // the chosen POP no longer exists
		return ErrNotFound
	default:
		return err
	}
}

// SetOLTClock records the OLT's clock skew from the server (device minus
// server, in seconds) and when it was checked.
func (s *Store) SetOLTClock(ctx context.Context, oltID int64, at time.Time, skewSeconds int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE olts SET clock_skew_seconds = $2, clock_checked_at = $3 WHERE id = $1`, oltID, skewSeconds, at)
	return err
}
