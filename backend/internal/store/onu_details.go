package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"radius/backend/internal/olt"
)

// Status polls replace an OLT's ONUs wholesale while the slower detail poll
// (optical readings, PPPoE config) updates them in place. Both take this
// per-OLT transaction lock so that neither overwrites the other's write.
func lockOLTONUs(ctx context.Context, tx pgx.Tx, oltID int64) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('onus'), $1::int)`, oltID)
	return err
}

type storedDetails struct {
	serial       string
	username     string
	configReadAt *time.Time
	olt.Transceiver
}

// keepUnreadDetails fills in, from the stored rows, the PPPoE username of ONUs
// whose config was not read and the optical readings of online ONUs whose
// readings were not read, as long as the serial is unchanged.
func keepUnreadDetails(ctx context.Context, tx pgx.Tx, oltID int64, onus []olt.ONU) error {
	rows, err := tx.Query(ctx, `
		SELECT pon_port, onu_id, serial, pppoe_username, config_read_at, temperature_c, voltage_mv, bias_ma, tx_power_dbm, rx_power_dbm
		FROM onus WHERE olt_id = $1`, oltID)
	if err != nil {
		return err
	}
	type key struct {
		port string
		id   int
	}
	stored := map[key]storedDetails{}
	var k key
	var d storedDetails
	if _, err := pgx.ForEachRow(rows, []any{&k.port, &k.id, &d.serial, &d.username, &d.configReadAt,
		&d.TemperatureC, &d.VoltageMV, &d.BiasMA, &d.TxPowerDBm, &d.RxPowerDBm}, func() error {
		stored[k] = d
		return nil
	}); err != nil {
		return err
	}
	for i := range onus {
		n := &onus[i]
		prev, ok := stored[key{n.PONPort, n.ONUID}]
		if !ok || prev.serial != n.Serial {
			continue
		}
		if !n.ConfigRead {
			if n.PPPoEUsername == "" {
				n.PPPoEUsername = prev.username
			}
			n.ConfigReadAt = prev.configReadAt
		}
		if !n.TransceiverRead && n.Status == olt.StatusOnline {
			n.Transceiver = prev.Transceiver
		}
	}
	return nil
}

// readTransceivers returns the ONUs whose optical readings were read this
// poll: only those belong in the history, not readings carried over.
func readTransceivers(onus []olt.ONU) []olt.ONU {
	var read []olt.ONU
	for _, n := range onus {
		if n.TransceiverRead {
			read = append(read, n)
		}
	}
	return read
}

// ListSnapshotONUs returns the OLT's stored ONUs, for the detail poll to fill.
func (s *Store) ListSnapshotONUs(ctx context.Context, oltID int64) ([]olt.ONU, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT pon_port, onu_id, serial, device_type, description, status, raw_state, distance_m,
		       last_login_at, last_down_at, last_down_reason, pppoe_username, config_read_at,
		       temperature_c, voltage_mv, bias_ma, tx_power_dbm, rx_power_dbm
		FROM onus WHERE olt_id = $1 ORDER BY pon_key, onu_id`, oltID)
	if err != nil {
		return nil, err
	}
	var n olt.ONU
	var status string
	var onus []olt.ONU
	_, err = pgx.ForEachRow(rows, []any{&n.PONPort, &n.ONUID, &n.Serial, &n.DeviceType, &n.Description, &status,
		&n.RawState, &n.DistanceM, &n.LastLoginAt, &n.LastDownAt, &n.LastDownReason, &n.PPPoEUsername, &n.ConfigReadAt,
		&n.TemperatureC, &n.VoltageMV, &n.BiasMA, &n.TxPowerDBm, &n.RxPowerDBm}, func() error {
		n.Status = olt.Status(status)
		onus = append(onus, n)
		n = olt.ONU{}
		return nil
	})
	return onus, err
}

// UpdateONUDetails stores what a detail poll read: optical readings where
// TransceiverRead and the PPPoE username (with the client name and search text
// derived from it) where ConfigRead. ONUs replaced or removed since the poll
// started, by serial, are left alone.
func (s *Store) UpdateONUDetails(ctx context.Context, oltID int64, at time.Time, onus []olt.ONU) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockOLTONUs(ctx, tx, oltID); err != nil {
			return err
		}
		batch := &pgx.Batch{}
		for _, n := range onus {
			key := []any{oltID, n.PONPort, n.ONUID, n.Serial}
			if n.TransceiverRead {
				batch.Queue(`UPDATE onus SET temperature_c = $5, voltage_mv = $6, bias_ma = $7, tx_power_dbm = $8, rx_power_dbm = $9
					WHERE olt_id = $1 AND pon_port = $2 AND onu_id = $3 AND serial = $4`,
					append(key, n.TemperatureC, n.VoltageMV, n.BiasMA, n.TxPowerDBm, n.RxPowerDBm)...)
			}
			if n.ConfigRead {
				batch.Queue(`UPDATE onus SET pppoe_username = $5, client_name = $6, search_text = $7, config_read_at = $8
					WHERE olt_id = $1 AND pon_port = $2 AND onu_id = $3 AND serial = $4`,
					append(key, n.PPPoEUsername, clientName(n), searchText(n), at)...)
			}
		}
		if batch.Len() > 0 {
			if err := tx.SendBatch(ctx, batch).Close(); err != nil {
				return err
			}
		}
		return recordTransceiverHistoryTx(ctx, tx, oltID, at, readTransceivers(onus))
	})
}
