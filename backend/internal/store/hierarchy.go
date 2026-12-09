package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"radius/backend/internal/olt"
)

var (
	ErrNameTaken = errors.New("nama ini sudah dipakai di level yang sama")
	ErrInUse     = errors.New("masih memiliki isi: pindahkan atau hapus dulu kota, POP, atau OLT di dalamnya")
)

type POP struct {
	ID   int64    `json:"id"`
	Name string   `json:"name"`
	Lat  *float64 `json:"lat"`
	Lng  *float64 `json:"lng"`
}

type City struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Map position set by an admin; nil means the built-in coordinate is used.
	Lat  *float64 `json:"lat"`
	Lng  *float64 `json:"lng"`
	POPs []POP    `json:"pops"`
}

type Region struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Cities []City `json:"cities"`
}

// Level is one tier of the location hierarchy.
type Level struct{ table, parentColumn string }

var (
	LevelRegion = Level{table: "regions"}
	LevelCity   = Level{table: "cities", parentColumn: "region_id"}
	LevelPOP    = Level{table: "pops", parentColumn: "city_id"}
)

// HasParent reports whether nodes at this level need a parent.
func (l Level) HasParent() bool { return l.parentColumn != "" }

// Hierarchy returns the whole location tree, sorted by name.
func (s *Store) Hierarchy(ctx context.Context) ([]Region, error) {
	return s.HierarchyByTenant(ctx, nil)
}

func (s *Store) HierarchyByTenant(ctx context.Context, tenantID *int64) ([]Region, error) {
	q := `
		SELECT r.id, r.name, c.id, c.name, c.lat, c.lng, p.id, p.name, p.lat, p.lng
		FROM regions r
		LEFT JOIN cities c ON c.region_id = r.id
		LEFT JOIN pops p ON p.city_id = c.id`
	args := []any{}
	if tenantID != nil {
		q += ` WHERE r.tenant_id = $1`
		args = append(args, *tenantID)
	}
	q += ` ORDER BY r.name, r.id, c.name, c.id, p.name, p.id`
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	regions := []Region{}
	for rows.Next() {
		var regionID int64
		var regionName string
		var cityID, popID *int64
		var cityName, popName *string
		var lat, lng, popLat, popLng *float64
		if err := rows.Scan(&regionID, &regionName, &cityID, &cityName, &lat, &lng, &popID, &popName, &popLat, &popLng); err != nil {
			return nil, err
		}
		if len(regions) == 0 || regions[len(regions)-1].ID != regionID {
			regions = append(regions, Region{ID: regionID, Name: regionName, Cities: []City{}})
		}
		region := &regions[len(regions)-1]
		if cityID == nil {
			continue
		}
		if len(region.Cities) == 0 || region.Cities[len(region.Cities)-1].ID != *cityID {
			region.Cities = append(region.Cities, City{ID: *cityID, Name: *cityName, Lat: lat, Lng: lng, POPs: []POP{}})
		}
		if popID != nil {
			city := &region.Cities[len(region.Cities)-1]
			city.POPs = append(city.POPs, POP{ID: *popID, Name: *popName, Lat: popLat, Lng: popLng})
		}
	}
	return regions, rows.Err()
}

func (s *Store) CreateRegion(ctx context.Context, tenantID int64, name string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `INSERT INTO regions (tenant_id, name) VALUES ($1, $2) RETURNING id`, tenantID, name).Scan(&id)
	return id, mapNodeWriteErr(err)
}

func (s *Store) NodeTenantID(ctx context.Context, l Level, id int64) (int64, error) {
	var q string
	switch l.table {
	case "regions":
		q = `SELECT tenant_id FROM regions WHERE id = $1`
	case "cities":
		q = `SELECT r.tenant_id FROM cities c JOIN regions r ON r.id = c.region_id WHERE c.id = $1`
	case "pops":
		q = `SELECT r.tenant_id FROM pops p JOIN cities c ON c.id = p.city_id JOIN regions r ON r.id = c.region_id WHERE p.id = $1`
	default:
		return 0, ErrNotFound
	}
	var tid int64
	err := s.pool.QueryRow(ctx, q, id).Scan(&tid)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return tid, err
}

func (s *Store) CreateNode(ctx context.Context, l Level, parentID int64, name string) (int64, error) {
	var id int64
	var err error
	if l.HasParent() {
		sql := fmt.Sprintf(`INSERT INTO %s (%s, name) VALUES ($1, $2) RETURNING id`, l.table, l.parentColumn)
		err = s.pool.QueryRow(ctx, sql, parentID, name).Scan(&id)
	} else {
		sql := fmt.Sprintf(`INSERT INTO %s (name) VALUES ($1) RETURNING id`, l.table)
		err = s.pool.QueryRow(ctx, sql, name).Scan(&id)
	}
	return id, mapNodeWriteErr(err)
}

func (s *Store) RenameNode(ctx context.Context, l Level, id int64, name string) error {
	tag, err := s.pool.Exec(ctx, fmt.Sprintf(`UPDATE %s SET name = $2 WHERE id = $1`, l.table), id, name)
	if err != nil {
		return mapNodeWriteErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateNodeCoords(ctx context.Context, l Level, id int64, lat, lng *float64) error {
	if l.table != "pops" && l.table != "cities" {
		return ErrNotFound
	}
	tag, err := s.pool.Exec(ctx, fmt.Sprintf(`UPDATE %s SET lat = $2, lng = $3 WHERE id = $1`, l.table), id, lat, lng)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteNode(ctx context.Context, l Level, id int64) error {
	tag, err := s.pool.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE id = $1`, l.table), id)
	if isPgCode(err, "23503") {
		return ErrInUse
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ONUView is an ONU with its OLT and the POP it inherits from that OLT.
type ONUView struct {
	ONURecord
	OLTID       int64  `json:"olt_id"`
	OLTName     string `json:"olt_name"`
	POPID       *int64 `json:"pop_id"`
	LongOffline bool   `json:"long_offline"`
}

// ListAllONUs returns every ONU. LongOffline marks those offline for longer than
// longOfflineAfter.
func (s *Store) ListAllONUs(ctx context.Context, longOfflineAfter time.Duration) ([]ONUView, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT n.pon_port, n.onu_id, n.serial, n.device_type, n.description, n.status, n.raw_state,
		       n.distance_m, n.last_login_at, n.last_down_at, n.last_down_reason, n.pppoe_username, n.offline_since, n.fetched_at,
		       n.temperature_c, n.voltage_mv, n.bias_ma, n.tx_power_dbm, n.rx_power_dbm,
		       o.id, o.name, o.pop_id,
		       COALESCE(n.status = 'offline' AND n.offline_since < now() - $1::interval, false)
		FROM onus n
		JOIN olts o ON o.id = n.olt_id
		ORDER BY o.name, n.pon_port, n.onu_id`, longOfflineAfter)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ONUView, error) {
		var v ONUView
		err := row.Scan(&v.PONPort, &v.ONUID, &v.Serial, &v.DeviceType, &v.Description, &v.Status, &v.RawState,
			&v.DistanceM, &v.LastLoginAt, &v.LastDownAt, &v.LastDownReason, &v.PPPoEUsername, &v.OfflineSince, &v.FetchedAt,
			&v.TemperatureC, &v.VoltageMV, &v.BiasMA, &v.TxPowerDBm, &v.RxPowerDBm,
			&v.OLTID, &v.OLTName, &v.POPID, &v.LongOffline)
		return v, err
	})
}

// offlineSince decides when the current outage began. The device's logout time
// wins, unless it is missing or in the future because of a wrong OLT clock. The
// fallback is the first poll that saw the ONU offline. An ONU with no history
// has no known outage to measure.
func offlineSince(n olt.ONU, previous *time.Time, at time.Time) *time.Time {
	switch {
	case n.Status != olt.StatusOffline, n.NoHistory():
		return nil
	case n.ReportedDownAt != nil && !n.ReportedDownAt.After(at):
		return n.ReportedDownAt
	case previous != nil:
		return previous
	default:
		return &at
	}
}

func mapNodeWriteErr(err error) error {
	switch {
	case isPgCode(err, "23505"):
		return ErrNameTaken
	case isPgCode(err, "23503"):
		return ErrNotFound
	default:
		return err
	}
}

func isPgCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
