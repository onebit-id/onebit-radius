package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// SNMPReading is one successful check of an OLT.
type SNMPReading struct {
	SysName       string
	SysDescr      string
	SysObjectID   string
	SysLocation   string
	UptimeSeconds int64
	Interfaces    []SNMPInterface
}

type SNMPInterface struct {
	Index       int      `json:"if_index"`
	Name        string   `json:"name"`
	Alias       string   `json:"alias"`
	AdminStatus string   `json:"admin_status"`
	OperStatus  string   `json:"oper_status"`
	SpeedMbps   *int64   `json:"speed_mbps"`
	InBps       *float64 `json:"in_bps"`
	OutBps      *float64 `json:"out_bps"`
	InErrors    *int64   `json:"in_errors"`
	OutErrors   *int64   `json:"out_errors"`
	Logical     bool     `json:"logical"`
}

// SNMPSummary is an OLT with its latest SNMP state. Reachable is nil until the
// first check has run.
type SNMPSummary struct {
	OLTID          int64      `json:"olt_id"`
	OLTName        string     `json:"olt_name"`
	IP             string     `json:"ip"`
	HasCommunity   bool       `json:"has_community"`
	Reachable      *bool      `json:"reachable"`
	SysName        string     `json:"sys_name"`
	SysDescr       string     `json:"sys_descr"`
	SysObjectID    string     `json:"sys_object_id"`
	SysLocation    string     `json:"sys_location"`
	UptimeSeconds  *int64     `json:"uptime_seconds"`
	Error          *string    `json:"error"`
	CheckedAt      *time.Time `json:"checked_at"`
	LastSuccessAt  *time.Time `json:"last_success_at"`
	InterfacesUp   int        `json:"interfaces_up"`
	InterfacesDown int        `json:"interfaces_down"`
	InterfaceTotal int        `json:"interfaces_total"`
}

// SaveSNMPReading stores a successful check and replaces the interface list.
func (s *Store) SaveSNMPReading(ctx context.Context, oltID int64, at time.Time, r SNMPReading) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO snmp_status (olt_id, reachable, sys_name, sys_descr, sys_object_id, sys_location, uptime_seconds, error, checked_at, last_success_at)
			VALUES ($1, true, $2, $3, $4, $5, $6, NULL, $7, $7)
			ON CONFLICT (olt_id) DO UPDATE SET reachable = true, sys_name = $2, sys_descr = $3, sys_object_id = $4,
				sys_location = $5, uptime_seconds = $6, error = NULL, checked_at = $7, last_success_at = $7`,
			oltID, r.SysName, r.SysDescr, r.SysObjectID, r.SysLocation, r.UptimeSeconds, at)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM snmp_interfaces WHERE olt_id = $1`, oltID); err != nil {
			return err
		}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"snmp_interfaces"},
			[]string{"olt_id", "if_index", "name", "alias", "admin_status", "oper_status", "speed_mbps", "in_bps", "out_bps", "in_errors", "out_errors", "logical", "collected_at"},
			pgx.CopyFromSlice(len(r.Interfaces), func(i int) ([]any, error) {
				n := r.Interfaces[i]
				return []any{oltID, n.Index, n.Name, n.Alias, n.AdminStatus, n.OperStatus, n.SpeedMbps, n.InBps, n.OutBps, n.InErrors, n.OutErrors, n.Logical, at}, nil
			}))
		return err
	})
}

// RecordSNMPFailure marks the OLT unreachable and keeps its last good readings.
func (s *Store) RecordSNMPFailure(ctx context.Context, oltID int64, at time.Time, msg string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO snmp_status (olt_id, reachable, error, checked_at) VALUES ($1, false, $3, $2)
		ON CONFLICT (olt_id) DO UPDATE SET reachable = false, error = $3, checked_at = $2`, oltID, at, msg)
	return err
}

func (s *Store) ListSNMPSummaries(ctx context.Context) ([]SNMPSummary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT o.id, o.name, o.ip, o.snmp_community_enc IS NOT NULL, st.reachable,
		       COALESCE(st.sys_name, ''), COALESCE(st.sys_descr, ''), COALESCE(st.sys_object_id, ''), COALESCE(st.sys_location, ''),
		       st.uptime_seconds, st.error, st.checked_at, st.last_success_at,
		       COUNT(i.if_index) FILTER (WHERE NOT i.logical AND i.oper_status = 'up'),
		       COUNT(i.if_index) FILTER (WHERE NOT i.logical AND i.oper_status <> 'up' AND i.admin_status = 'up'),
		       COUNT(i.if_index)
		FROM olts o
		LEFT JOIN snmp_status st ON st.olt_id = o.id
		LEFT JOIN snmp_interfaces i ON i.olt_id = o.id
		GROUP BY o.id, st.olt_id
		ORDER BY o.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (SNMPSummary, error) {
		var v SNMPSummary
		err := row.Scan(&v.OLTID, &v.OLTName, &v.IP, &v.HasCommunity, &v.Reachable, &v.SysName, &v.SysDescr, &v.SysObjectID, &v.SysLocation,
			&v.UptimeSeconds, &v.Error, &v.CheckedAt, &v.LastSuccessAt, &v.InterfacesUp, &v.InterfacesDown, &v.InterfaceTotal)
		return v, err
	})
}

func (s *Store) ListSNMPInterfaces(ctx context.Context, oltID int64) ([]SNMPInterface, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT if_index, name, alias, admin_status, oper_status, speed_mbps, in_bps, out_bps, in_errors, out_errors, logical
		FROM snmp_interfaces WHERE olt_id = $1 ORDER BY if_index`, oltID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (SNMPInterface, error) {
		var n SNMPInterface
		err := row.Scan(&n.Index, &n.Name, &n.Alias, &n.AdminStatus, &n.OperStatus, &n.SpeedMbps, &n.InBps, &n.OutBps, &n.InErrors, &n.OutErrors, &n.Logical)
		return n, err
	})
}
