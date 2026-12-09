package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"radius/backend/internal/olt"
)

// ProfileSyncState tells when an OLT's profiles were last read, and whether a
// read is waiting or running.
type ProfileSyncState struct {
	SyncedAt     *time.Time `json:"synced_at"`
	Error        string     `json:"error"`
	SyncingSince *time.Time `json:"syncing_since"`
	Requested    bool       `json:"requested"`
}

// ReplaceOLTProfiles makes the stored profiles of the OLT match what was read.
func (s *Store) ReplaceOLTProfiles(ctx context.Context, oltID int64, at time.Time, list []olt.Profile) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM olt_profiles WHERE olt_id = $1`, oltID); err != nil {
			return err
		}
		rows := make([][]any, len(list))
		for i, p := range list {
			hosts, err := json.Marshal(p.IPHosts)
			if err != nil {
				return err
			}
			vlans := p.VLANs
			if vlans == nil {
				vlans = []int{}
			}
			rows[i] = []any{oltID, p.Kind, p.ID, p.Name, vlans, hosts, p.TR069, p.Config}
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"olt_profiles"},
			[]string{"olt_id", "kind", "profile_id", "name", "vlans", "iphosts", "tr069", "config"},
			pgx.CopyFromRows(rows)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE olts SET profiles_synced_at = $2, profiles_sync_error = '' WHERE id = $1`, oltID, at)
		return err
	})
}

// RecordProfileSyncFailure keeps the stored profiles and records why the read failed.
func (s *Store) RecordProfileSyncFailure(ctx context.Context, oltID int64, msg string) error {
	_, err := s.pool.Exec(ctx, `UPDATE olts SET profiles_sync_error = $2 WHERE id = $1`, oltID, msg)
	return err
}

// SetProfileSyncing marks a profile read of the OLT running (since) or done (nil).
func (s *Store) SetProfileSyncing(ctx context.Context, oltID int64, since *time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE olts SET profiles_syncing_since = $2 WHERE id = $1`, oltID, since)
	return err
}

// ClearProfileSyncing marks no read running; the worker calls it at start.
func (s *Store) ClearProfileSyncing(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `UPDATE olts SET profiles_syncing_since = NULL WHERE profiles_syncing_since IS NOT NULL`)
	return err
}

// RequestProfileSync asks the worker to read the OLT's profiles.
func (s *Store) RequestProfileSync(ctx context.Context, oltID int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO profile_sync_requests (olt_id) VALUES ($1) ON CONFLICT DO NOTHING`, oltID); err != nil {
			return mapErr(err)
		}
		_, err := tx.Exec(ctx, `SELECT pg_notify($1, '')`, ChannelProfiles)
		return err
	})
}

// TakeProfileSyncRequests removes and returns the OLTs waiting for a read.
func (s *Store) TakeProfileSyncRequests(ctx context.Context) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `DELETE FROM profile_sync_requests RETURNING olt_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func (s *Store) ProfileSyncState(ctx context.Context, oltID int64) (ProfileSyncState, error) {
	var st ProfileSyncState
	err := s.pool.QueryRow(ctx, `
		SELECT o.profiles_synced_at, o.profiles_sync_error, o.profiles_syncing_since,
		       EXISTS (SELECT 1 FROM profile_sync_requests r WHERE r.olt_id = o.id)
		FROM olts o WHERE o.id = $1`, oltID).Scan(&st.SyncedAt, &st.Error, &st.SyncingSince, &st.Requested)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, ErrNotFound
	}
	return st, err
}

// ListOLTProfiles returns the stored profiles of the OLT, by kind and ID.
func (s *Store) ListOLTProfiles(ctx context.Context, oltID int64) ([]olt.Profile, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT kind, profile_id, name, vlans, iphosts, tr069, config
		FROM olt_profiles WHERE olt_id = $1 ORDER BY kind, profile_id`, oltID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanProfile)
}

// GetOLTProfile returns one stored profile, or ErrNotFound.
func (s *Store) GetOLTProfile(ctx context.Context, oltID int64, kind string, id int) (olt.Profile, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT kind, profile_id, name, vlans, iphosts, tr069, config
		FROM olt_profiles WHERE olt_id = $1 AND kind = $2 AND profile_id = $3`, oltID, kind, id)
	if err != nil {
		return olt.Profile{}, err
	}
	p, err := pgx.CollectExactlyOneRow(rows, scanProfile)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func scanProfile(row pgx.CollectableRow) (olt.Profile, error) {
	var p olt.Profile
	var vlans []int32
	var hosts []byte
	if err := row.Scan(&p.Kind, &p.ID, &p.Name, &vlans, &hosts, &p.TR069, &p.Config); err != nil {
		return p, err
	}
	p.VLANs = make([]int, len(vlans))
	for i, v := range vlans {
		p.VLANs[i] = int(v)
	}
	p.IPHosts = []olt.IPHost{}
	err := json.Unmarshal(hosts, &p.IPHosts)
	return p, err
}
