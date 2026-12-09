package store

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"radius/backend/internal/olt"
)

const transceiverHistoryRetention = 30 * 24 * time.Hour

type TransceiverHistoryPoint struct {
	RecordedAt   time.Time `json:"recorded_at"`
	TemperatureC *float64  `json:"temperature_c"`
	VoltageMV    *float64  `json:"voltage_mv"`
	BiasMA       *float64  `json:"bias_ma"`
	TxPowerDBm   *float64  `json:"tx_power_dbm"`
	RxPowerDBm   *float64  `json:"rx_power_dbm"`
}

func hasTransceiverReading(n olt.ONU) bool {
	return n.TemperatureC != nil || n.VoltageMV != nil || n.BiasMA != nil || n.TxPowerDBm != nil || n.RxPowerDBm != nil
}

func recordTransceiverHistoryTx(ctx context.Context, tx pgx.Tx, oltID int64, at time.Time, onus []olt.ONU) error {
	var withReadings []olt.ONU
	for _, n := range onus {
		if hasTransceiverReading(n) {
			withReadings = append(withReadings, n)
		}
	}
	if len(withReadings) > 0 {
		_, err := tx.CopyFrom(ctx, pgx.Identifier{"onu_transceiver_history"},
			[]string{"olt_id", "pon_port", "onu_id", "recorded_at", "temperature_c", "voltage_mv", "bias_ma", "tx_power_dbm", "rx_power_dbm"},
			pgx.CopyFromSlice(len(withReadings), func(i int) ([]any, error) {
				n := withReadings[i]
				return []any{oltID, n.PONPort, n.ONUID, at, n.TemperatureC, n.VoltageMV, n.BiasMA, n.TxPowerDBm, n.RxPowerDBm}, nil
			}))
		if err != nil {
			return err
		}
	}
	cutoff := at.Add(-transceiverHistoryRetention)
	_, err := tx.Exec(ctx, `DELETE FROM onu_transceiver_history WHERE olt_id = $1 AND recorded_at < $2`, oltID, cutoff)
	return err
}

// ListONUTransceiverHistory returns transceiver history points for one ONU since 'since',
// ordered chronologically (oldest first) up to limit points. For multi-day windows (>36h),
// points are averaged into time buckets so the full requested range is represented.
func (s *Store) ListONUTransceiverHistory(ctx context.Context, oltID int64, ponPort string, onuID int, since time.Time, limit int) ([]TransceiverHistoryPoint, error) {
	if limit <= 0 || limit > 5000 {
		limit = 2000
	}
	if span := time.Since(since); span > 36*time.Hour {
		targetBuckets := min(limit, 360)
		bucketSecs := max(int64(span.Seconds())/int64(targetBuckets), 60)
		rows, err := s.pool.Query(ctx, `
			SELECT
				to_timestamp(floor(extract(epoch from recorded_at) / $5::double precision) * $5::double precision) AS bucket_at,
				avg(temperature_c),
				avg(voltage_mv),
				avg(bias_ma),
				avg(tx_power_dbm),
				avg(rx_power_dbm)
			FROM onu_transceiver_history
			WHERE olt_id = $1 AND pon_port = $2 AND onu_id = $3 AND recorded_at >= $4
			GROUP BY 1
			ORDER BY 1 ASC`, oltID, ponPort, onuID, since, float64(bucketSecs))
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return pgx.CollectRows(rows, func(row pgx.CollectableRow) (TransceiverHistoryPoint, error) {
			var p TransceiverHistoryPoint
			err := row.Scan(&p.RecordedAt, &p.TemperatureC, &p.VoltageMV, &p.BiasMA, &p.TxPowerDBm, &p.RxPowerDBm)
			return p, err
		})
	}
	rows, err := s.pool.Query(ctx, `
		SELECT recorded_at, temperature_c, voltage_mv, bias_ma, tx_power_dbm, rx_power_dbm
		FROM onu_transceiver_history
		WHERE olt_id = $1 AND pon_port = $2 AND onu_id = $3 AND recorded_at >= $4
		ORDER BY recorded_at DESC
		LIMIT $5`, oltID, ponPort, onuID, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	pts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (TransceiverHistoryPoint, error) {
		var p TransceiverHistoryPoint
		err := row.Scan(&p.RecordedAt, &p.TemperatureC, &p.VoltageMV, &p.BiasMA, &p.TxPowerDBm, &p.RxPowerDBm)
		return p, err
	})
	if err != nil {
		return nil, err
	}
	slices.Reverse(pts)
	return pts, nil
}
