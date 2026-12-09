package store

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
)

// The API and the worker run in separate containers and share only this
// database: the worker records its polling state here for the API to show,
// and the API leaves requests here, waking the worker with NOTIFY.

// Notification channels.
const (
	ChannelPoll     = "smartfttx_poll"     // a "poll now" request was added
	ChannelCleanup  = "smartfttx_cleanup"  // a cleanup job was queued
	ChannelActivate = "smartfttx_activate" // an ONU activation was queued
	ChannelProfiles = "smartfttx_profiles" // an OLT profile sync was requested
)

// SetPollState records an OLT's polling state: when its current poll started
// (nil when none runs) and when the next is due.
func (s *Store) SetPollState(ctx context.Context, oltID int64, pollingSince, nextPollAt *time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE olts SET polling_since = $2, next_poll_at = $3 WHERE id = $1`,
		oltID, pollingSince, nextPollAt)
	return err
}

// ClearPollingSince marks no OLT as being polled. The worker calls it at start:
// a poll that was running when it stopped is not running any more.
func (s *Store) ClearPollingSince(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `UPDATE olts SET polling_since = NULL WHERE polling_since IS NOT NULL`)
	return err
}

// RequestPoll asks the worker to poll the OLT now. A request already waiting
// for the OLT stands.
func (s *Store) RequestPoll(ctx context.Context, oltID int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO poll_requests (olt_id) VALUES ($1) ON CONFLICT DO NOTHING`, oltID); err != nil {
			return mapErr(err)
		}
		// Delivered on commit, so the worker never wakes before the row exists.
		_, err := tx.Exec(ctx, `SELECT pg_notify($1, '')`, ChannelPoll)
		return err
	})
}

// TakePollRequests removes and returns the OLTs waiting to be polled.
func (s *Store) TakePollRequests(ctx context.Context) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `DELETE FROM poll_requests RETURNING olt_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// Notify wakes listeners on channel.
func (s *Store) Notify(ctx context.Context, channel string) error {
	_, err := s.pool.Exec(ctx, `SELECT pg_notify($1, '')`, channel)
	return err
}

// Listen calls onNotify with the channel's name for each notification on the
// given channels until ctx is cancelled. A lost connection is re-established,
// and every channel is reported once after it, since notifications sent while
// disconnected are lost. Callers also check on a timer, so this only makes
// them prompt.
func (s *Store) Listen(ctx context.Context, channels []string, onNotify func(channel string)) {
	const retry = 5 * time.Second
	first := true
	for ctx.Err() == nil {
		err := s.listenOnce(ctx, channels, onNotify, !first)
		first = false
		if ctx.Err() != nil {
			return
		}
		log.Printf("listen %v: koneksi terputus, mencoba lagi: %v", channels, err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
		}
	}
}

func (s *Store) listenOnce(ctx context.Context, channels []string, onNotify func(string), reconnected bool) error {
	pooled, err := s.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	// Taken out of the pool for good: a connection with LISTEN state must
	// not be handed to other queries.
	conn := pooled.Hijack()
	defer conn.Close(context.Background())
	for _, ch := range channels {
		if _, err := conn.Exec(ctx, `LISTEN `+pgx.Identifier{ch}.Sanitize()); err != nil {
			return err
		}
	}
	if reconnected {
		for _, ch := range channels {
			onNotify(ch)
		}
	}
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		onNotify(n.Channel)
	}
}

// PendingMigrations checks whether the schema (olts table) has been applied by the API.
func (s *Store) PendingMigrations(ctx context.Context) (int, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT to_regclass('public.olts') IS NOT NULL`).Scan(&exists)
	if err != nil {
		return 1, err
	}
	if exists {
		return 0, nil
	}
	return 1, nil
}
