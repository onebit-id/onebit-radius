package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Activation states.
const (
	ActivationPending = "pending"
	ActivationRunning = "running"
	ActivationDone    = "done"
	ActivationPartial = "partial" // ONU created, a later step (description, PPPoE, save) failed
	ActivationFailed  = "failed"
)

type Activation struct {
	ID               int64      `json:"id"`
	OLTID            *int64     `json:"olt_id"`
	OLTName          string     `json:"olt_name"`
	PONPort          string     `json:"pon_port"`
	Serial           string     `json:"serial"`
	ONUID            int        `json:"onu_id"`
	LineProfile      int        `json:"line_profile"`
	ServiceProfile   int        `json:"service_profile"`
	Description      string     `json:"description"`
	PPPoEUsername    string     `json:"pppoe_username"`
	PPPoEPasswordEnc []byte     `json:"-"`
	PPPoEIPHost      int        `json:"pppoe_iphost"`
	SetPPPoEMode     bool       `json:"set_pppoe_mode"`
	SaveConfig       bool       `json:"save_config"`
	RequestedBy      string     `json:"requested_by"`
	RequestedAt      time.Time  `json:"requested_at"`
	Status           string     `json:"status"`
	Message          string     `json:"message"`
	Transcript       string     `json:"transcript"`
	FinishedAt       *time.Time `json:"finished_at"`
}

const activationColumns = `id, olt_id, olt_name, pon_port, serial, onu_id, line_profile, service_profile, description,
	pppoe_username, pppoe_password_enc, pppoe_iphost, set_pppoe_mode, save_config, requested_by, requested_at, status, message, transcript, finished_at`

func scanActivation(row pgx.CollectableRow) (Activation, error) {
	var a Activation
	err := row.Scan(&a.ID, &a.OLTID, &a.OLTName, &a.PONPort, &a.Serial, &a.ONUID, &a.LineProfile, &a.ServiceProfile,
		&a.Description, &a.PPPoEUsername, &a.PPPoEPasswordEnc, &a.PPPoEIPHost, &a.SetPPPoEMode, &a.SaveConfig, &a.RequestedBy, &a.RequestedAt,
		&a.Status, &a.Message, &a.Transcript, &a.FinishedAt)
	return a, err
}

// QueueActivation records an activation for the worker and wakes it. An
// activation of the same serial still waiting or running is refused.
func (s *Store) QueueActivation(ctx context.Context, a Activation) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var busy bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM onu_activations
			WHERE upper(serial) = upper($1) AND status IN ('pending', 'running'))`, a.Serial).Scan(&busy); err != nil {
			return err
		}
		if busy {
			return ErrActivationQueued
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO onu_activations (olt_id, olt_name, pon_port, serial, onu_id, line_profile, service_profile,
				description, pppoe_username, pppoe_password_enc, pppoe_iphost, set_pppoe_mode, save_config, requested_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14) RETURNING id`,
			a.OLTID, a.OLTName, a.PONPort, a.Serial, a.ONUID, a.LineProfile, a.ServiceProfile,
			a.Description, a.PPPoEUsername, a.PPPoEPasswordEnc, max(a.PPPoEIPHost, 1), a.SetPPPoEMode, a.SaveConfig, a.RequestedBy).Scan(&id); err != nil {
			return mapErr(err)
		}
		_, err := tx.Exec(ctx, `SELECT pg_notify($1, '')`, ChannelActivate)
		return err
	})
	return id, err
}

// ErrActivationQueued: this serial already has an activation waiting.
var ErrActivationQueued = errors.New("aktivasi serial ini sedang menunggu atau berjalan")

// TakeActivation marks the oldest pending activation running and returns it;
// ErrNotFound when none waits.
func (s *Store) TakeActivation(ctx context.Context) (Activation, error) {
	rows, err := s.pool.Query(ctx, `
		UPDATE onu_activations SET status = 'running'
		WHERE id = (SELECT id FROM onu_activations WHERE status = 'pending' ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING `+activationColumns)
	if err != nil {
		return Activation{}, err
	}
	a, err := pgx.CollectExactlyOneRow(rows, scanActivation)
	if errors.Is(err, pgx.ErrNoRows) {
		return Activation{}, ErrNotFound
	}
	return a, err
}

// FinishActivation records the outcome and forgets the PPPoE password.
func (s *Store) FinishActivation(ctx context.Context, id int64, status string, onuID int, message, transcript string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE onu_activations
		SET status = $2, onu_id = CASE WHEN $3 > 0 THEN $3 ELSE onu_id END, message = $4, transcript = $5,
		    pppoe_password_enc = NULL, finished_at = now()
		WHERE id = $1`, id, status, onuID, message, transcript)
	return err
}

// AbandonRunningActivations fails activations left running by a worker that
// stopped mid-way; whether the OLT applied them is unknown.
func (s *Store) AbandonRunningActivations(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE onu_activations
		SET status = 'failed', pppoe_password_enc = NULL, finished_at = now(),
		    message = 'worker berhenti saat aktivasi berjalan; periksa ONU di OLT sebelum mencoba lagi'
		WHERE status = 'running'`)
	return err
}

func (s *Store) GetActivation(ctx context.Context, id int64) (Activation, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+activationColumns+` FROM onu_activations WHERE id = $1`, id)
	if err != nil {
		return Activation{}, err
	}
	a, err := pgx.CollectExactlyOneRow(rows, scanActivation)
	if errors.Is(err, pgx.ErrNoRows) {
		return Activation{}, ErrNotFound
	}
	return a, err
}

func (s *Store) ListActivations(ctx context.Context, limit int) ([]Activation, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+activationColumns+` FROM onu_activations ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanActivation)
}

// ProfilePair is a line and service profile used together on an OLT.
type ProfilePair struct {
	LineProfile    int `json:"line_profile"`
	ServiceProfile int `json:"service_profile"`
	Uses           int `json:"uses"`
}

// RecentProfiles lists the profile pairs of successful activations on an OLT,
// most used first, to suggest them for the next one.
func (s *Store) RecentProfiles(ctx context.Context, oltID int64) ([]ProfilePair, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT line_profile, service_profile, count(*)
		FROM onu_activations
		WHERE olt_id = $1 AND status IN ('done', 'partial')
		GROUP BY 1, 2 ORDER BY 3 DESC, max(id) DESC LIMIT 10`, oltID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ProfilePair, error) {
		var p ProfilePair
		return p, row.Scan(&p.LineProfile, &p.ServiceProfile, &p.Uses)
	})
}
