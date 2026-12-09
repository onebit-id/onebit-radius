package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Status filters for ONUQuery. They are mutually exclusive, so their counts add
// up to the total; "tanpa-riwayat" follows olt.ONU.NoHistory.
const (
	StatusOnline    = "online"
	StatusOutage    = "gangguan"
	StatusNoHistory = "tanpa-riwayat"
	StatusUnknown   = "unknown"
)

// ErrInvalidQuery means a filter or sort value is not one QueryONUs knows.
var ErrInvalidQuery = errors.New("filter ONU tidak valid")

// ONUQuery selects one page of ONUs. Zero values mean "no filter".
type ONUQuery struct {
	Status   string // one of the Status* constants
	Long     bool   // offline longer than the long-offline threshold; replaces Status
	OLTID    int64
	Location string // "r<id>" region, "c<id>" city, "p<id>" POP, "none" for OLTs without a POP
	Search   string
	Sort     string // status, klien, olt, onu, lama, alasan, lokasi; empty is OLT, PON, ONU ID
	Desc     bool
	Offset   int
	Limit    int
}

type OLTCount struct {
	OLTID   int64  `json:"olt_id"`
	OLTName string `json:"olt_name"`
	Count   int    `json:"count"`
}

type POPCount struct {
	POPID *int64 `json:"pop_id"`
	Count int    `json:"count"`
}

type StatusCounts struct {
	All       int `json:"all"`
	Online    int `json:"online"`
	Outage    int `json:"gangguan"`
	NoHistory int `json:"tanpa-riwayat"`
	Unknown   int `json:"unknown"`
	Long      int `json:"long"`
}

// ONUPage is one page plus the counts the filters show. Each count leaves out
// its own filter, so a combination with no ONUs shows 0 instead of leading to
// an empty table:
//   - Counts follow OLT, location and search, not status.
//   - OLTCounts follow location only.
//   - POPCounts follow OLT only.
type ONUPage struct {
	Items     []ONUView    `json:"items"`
	Total     int          `json:"total"`
	Counts    StatusCounts `json:"counts"`
	OLTCounts []OLTCount   `json:"olt_counts"`
	POPCounts []POPCount   `json:"pop_counts"`
	// HasClient is false when no ONU in the filtered set has a client name,
	// so the column can be hidden (some firmware has no descriptions).
	HasClient bool `json:"has_client"`
}

// SQL building blocks. n = onus, o = olts. client_name, search_text and
// pon_key are written with each snapshot (onu_keys.go), so no row is
// recomputed per request.
const (
	noHistorySQL = `(n.status = 'offline' AND n.last_login_at = '' AND n.last_down_at = '' AND n.last_down_reason = '')`
	outageSQL    = `(n.status = 'offline' AND NOT ` + noHistorySQL + `)`
	// $1 is always the long-offline threshold.
	longSQL = `COALESCE(n.status = 'offline' AND n.offline_since < now() - $1::interval, false)`

	// Ranks OLTs and POPs by name once (tens of rows), so ONUs sort by a number
	// instead of comparing names row by row.
	oltRankSQL = `(SELECT id, row_number() OVER (ORDER BY name COLLATE natural_sort, id) AS rk FROM olts)`
	popRankSQL = `(SELECT id, row_number() OVER (ORDER BY name COLLATE natural_sort, id) AS rk FROM pops)`

	onuFrom = `FROM onus n JOIN olts o ON o.id = n.olt_id
		JOIN ` + oltRankSQL + ` ork ON ork.id = n.olt_id
		LEFT JOIN ` + popRankSQL + ` prk ON prk.id = o.pop_id`

	onuViewCols = `n.pon_port, n.onu_id, n.serial, n.device_type, n.description, n.status, n.raw_state,
		n.distance_m, n.last_login_at, n.last_down_at, n.last_down_reason, n.pppoe_username, n.offline_since, n.fetched_at,
		n.temperature_c, n.voltage_mv, n.bias_ma, n.tx_power_dbm, n.rx_power_dbm,
		o.id, o.name, o.pop_id, ` + longSQL

	// Uses onus_page_idx; matches the order of the per-OLT page scan.
	defaultOrder = `ork.rk, n.pon_key COLLATE "C", n.onu_id`
)

func statusSQL(q ONUQuery) (string, error) {
	if q.Long {
		return longSQL, nil
	}
	switch q.Status {
	case "":
		return "true", nil
	case StatusOnline:
		return "n.status = 'online'", nil
	case StatusOutage:
		return outageSQL, nil
	case StatusNoHistory:
		return noHistorySQL, nil
	case StatusUnknown:
		return "n.status = 'unknown'", nil
	}
	return "", fmt.Errorf("%w: status %q", ErrInvalidQuery, q.Status)
}

// Sort expressions for the table's columns. Empty values always sort last,
// like the table did in the browser. "lama" sorts by outage length, so
// ascending means the latest start.
var sortSQL = map[string]struct {
	expr    string
	reverse bool
	number  bool // not text: empty means NULL
}{
	"status": {expr: `CASE WHEN n.status = 'unknown' AND n.raw_state <> '' THEN n.raw_state
		WHEN n.status = 'online' THEN 'Online' WHEN n.status = 'offline' THEN 'Offline' ELSE 'Tidak diketahui' END`},
	"klien":  {expr: "lower(n.client_name)"},
	"olt":    {expr: "ork.rk", number: true},
	"onu":    {expr: "n.pon_key || '/' || lpad(n.onu_id::text, 6, '0')"},
	"lama":   {expr: "n.offline_since", reverse: true, number: true},
	"alasan": {expr: "lower(n.last_down_reason)"},
	"lokasi": {expr: "prk.rk", number: true},
}

func orderSQL(q ONUQuery) (string, error) {
	if q.Sort == "" {
		return defaultOrder, nil
	}
	s, ok := sortSQL[q.Sort]
	if !ok {
		return "", fmt.Errorf("%w: sort %q", ErrInvalidQuery, q.Sort)
	}
	dir := "ASC"
	if q.Desc != s.reverse {
		dir = "DESC"
	}
	if s.number {
		return fmt.Sprintf("(%s) IS NULL, %s %s, %s", s.expr, s.expr, dir, defaultOrder), nil
	}
	return fmt.Sprintf(`(%s) = '', (%s) COLLATE "C" %s, %s`, s.expr, s.expr, dir, defaultOrder), nil
}

// args numbers placeholders. $1 is the long-offline threshold, which every
// statement references, so no parameter goes unused (Postgres rejects that).
type args struct{ list []any }

func newArgs(longOfflineAfter time.Duration) *args { return &args{list: []any{longOfflineAfter}} }

func (a *args) add(v any) string {
	a.list = append(a.list, v)
	return "$" + strconv.Itoa(len(a.list))
}

// locationSQL matches OLTs in a region, city or POP. Location belongs to the
// OLT, so it filters OLTs, not individual ONUs.
func locationSQL(location string, a *args) (string, error) {
	if location == "" {
		return "true", nil
	}
	if location == "none" {
		return "o.pop_id IS NULL", nil
	}
	id, err := strconv.ParseInt(location[1:], 10, 64)
	if err != nil || id <= 0 {
		return "", fmt.Errorf("%w: lokasi %q", ErrInvalidQuery, location)
	}
	switch location[0] {
	case 'r':
		return "o.pop_id IN (SELECT pp.id FROM pops pp JOIN cities c ON c.id = pp.city_id WHERE c.region_id = " + a.add(id) + ")", nil
	case 'c':
		return "o.pop_id IN (SELECT pp.id FROM pops pp WHERE pp.city_id = " + a.add(id) + ")", nil
	case 'p':
		return "o.pop_id = " + a.add(id), nil
	}
	return "", fmt.Errorf("%w: lokasi %q", ErrInvalidQuery, location)
}

func searchSQL(search string, a *args) string {
	term := strings.TrimSpace(search)
	if term == "" {
		return "true"
	}
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	p := a.add("%" + r.Replace(strings.ToLower(term)) + "%")
	return "(n.search_text LIKE " + p + " OR lower(o.name) LIKE " + p + ")"
}

// oltRow is one OLT's counts from countsSQL.
type oltRow struct {
	id         int64
	name       string
	popID      *int64
	inLocation bool
	total      int
	scoped     StatusCounts // search applied
	hasClient  bool         // search and status applied
}

// QueryONUs returns one page of ONUs and the counts for the filter controls,
// read in one snapshot so they agree with each other.
func (s *Store) QueryONUs(ctx context.Context, q ONUQuery, longOfflineAfter time.Duration) (ONUPage, error) {
	statusCond, err := statusSQL(q)
	if err != nil {
		return ONUPage{}, err
	}
	order, err := orderSQL(q)
	if err != nil {
		return ONUPage{}, err
	}
	if _, err := locationSQL(q.Location, newArgs(0)); err != nil {
		return ONUPage{}, err
	}

	var page ONUPage
	err = pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		olts, err := queryOLTRows(ctx, tx, q, statusCond, longOfflineAfter)
		if err != nil {
			return err
		}
		page.fillCounts(q, olts)
		page.Items, err = queryItems(ctx, tx, q, statusCond, order, longOfflineAfter)
		return err
	})
	if err != nil {
		return ONUPage{}, err
	}
	return page, nil
}

// queryOLTRows reads every count the page needs in a single pass over onus:
// location is a property of the OLT, so OLT, POP and status counts can all be
// derived from per-OLT totals.
func queryOLTRows(ctx context.Context, tx pgx.Tx, q ONUQuery, statusCond string, longOfflineAfter time.Duration) ([]oltRow, error) {
	a := newArgs(longOfflineAfter)
	loc, _ := locationSQL(q.Location, a)
	search := searchSQL(q.Search, a)
	// m (the search match) is evaluated once per row, not once per count.
	rows, err := tx.Query(ctx, `
		SELECT o.id, o.name, o.pop_id, COALESCE(bool_or(`+loc+`), false), count(*),
		       count(*) FILTER (WHERE m),
		       count(*) FILTER (WHERE m AND n.status = 'online'),
		       count(*) FILTER (WHERE m AND `+outageSQL+`),
		       count(*) FILTER (WHERE m AND `+noHistorySQL+`),
		       count(*) FILTER (WHERE m AND n.status = 'unknown'),
		       count(*) FILTER (WHERE m AND `+longSQL+`),
		       COALESCE(bool_or(n.client_name <> '') FILTER (WHERE m AND `+statusCond+`), false)
		FROM onus n JOIN olts o ON o.id = n.olt_id
		CROSS JOIN LATERAL (SELECT `+search+` AS m) s
		GROUP BY o.id ORDER BY o.name COLLATE natural_sort, o.id`, a.list...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (oltRow, error) {
		var r oltRow
		c := &r.scoped
		err := row.Scan(&r.id, &r.name, &r.popID, &r.inLocation, &r.total,
			&c.All, &c.Online, &c.Outage, &c.NoHistory, &c.Unknown, &c.Long, &r.hasClient)
		return r, err
	})
}

func (p *ONUPage) fillCounts(q ONUQuery, olts []oltRow) {
	p.OLTCounts = make([]OLTCount, 0, len(olts))
	pops := map[int64]int{}
	noPOP := 0
	for _, r := range olts {
		inOLT := q.OLTID == 0 || r.id == q.OLTID
		count := 0
		if r.inLocation {
			count = r.total
		}
		p.OLTCounts = append(p.OLTCounts, OLTCount{OLTID: r.id, OLTName: r.name, Count: count})
		if inOLT {
			if r.popID == nil {
				noPOP += r.total
			} else {
				pops[*r.popID] += r.total
			}
		}
		if !inOLT || !r.inLocation {
			continue
		}
		c := &p.Counts
		c.All += r.scoped.All
		c.Online += r.scoped.Online
		c.Outage += r.scoped.Outage
		c.NoHistory += r.scoped.NoHistory
		c.Unknown += r.scoped.Unknown
		c.Long += r.scoped.Long
		p.HasClient = p.HasClient || r.hasClient
	}
	p.POPCounts = make([]POPCount, 0, len(pops)+1)
	for id, n := range pops {
		id := id
		p.POPCounts = append(p.POPCounts, POPCount{POPID: &id, Count: n})
	}
	if noPOP > 0 {
		p.POPCounts = append(p.POPCounts, POPCount{Count: noPOP})
	}
	c := p.Counts
	switch {
	case q.Long:
		p.Total = c.Long
	case q.Status == StatusOnline:
		p.Total = c.Online
	case q.Status == StatusOutage:
		p.Total = c.Outage
	case q.Status == StatusNoHistory:
		p.Total = c.NoHistory
	case q.Status == StatusUnknown:
		p.Total = c.Unknown
	default:
		p.Total = c.All
	}
}

func queryItems(ctx context.Context, tx pgx.Tx, q ONUQuery, statusCond, order string, longOfflineAfter time.Duration) ([]ONUView, error) {
	a := newArgs(longOfflineAfter)
	oltCond := "true"
	if q.OLTID > 0 {
		oltCond = "o.id = " + a.add(q.OLTID)
	}
	loc, _ := locationSQL(q.Location, a)
	search := searchSQL(q.Search, a)
	var sql string
	// Most ONUs match: walk OLTs in name order and read just enough of each
	// through onus_page_idx, instead of sorting every ONU. A narrow filter
	// (search, outages) is cheaper as one scan and a small sort.
	broad := strings.TrimSpace(q.Search) == "" && !q.Long && (q.Status == "" || q.Status == StatusOnline)
	if q.Sort == "" && broad {
		perOLT := a.add(q.Offset + q.Limit)
		sql = `SELECT ` + onuViewCols + `
			FROM olts o JOIN ` + oltRankSQL + ` ork ON ork.id = o.id
			CROSS JOIN LATERAL (
				SELECT n.* FROM onus n
				WHERE n.olt_id = o.id AND ` + search + ` AND ` + statusCond + `
				ORDER BY n.pon_key COLLATE "C", n.onu_id LIMIT ` + perOLT + `
			) n
			WHERE ` + oltCond + ` AND ` + loc + `
			ORDER BY ` + defaultOrder
	} else {
		sql = `SELECT ` + onuViewCols + ` ` + onuFrom + `
			WHERE ` + oltCond + ` AND ` + loc + ` AND ` + search + ` AND ` + statusCond + `
			ORDER BY ` + order
	}
	sql += ` LIMIT ` + a.add(q.Limit) + ` OFFSET ` + a.add(q.Offset)
	rows, err := tx.Query(ctx, sql, a.list...)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, scanONUView)
	if items == nil {
		items = []ONUView{}
	}
	return items, err
}

func scanONUView(row pgx.CollectableRow) (ONUView, error) {
	var v ONUView
	err := row.Scan(&v.PONPort, &v.ONUID, &v.Serial, &v.DeviceType, &v.Description, &v.Status, &v.RawState,
		&v.DistanceM, &v.LastLoginAt, &v.LastDownAt, &v.LastDownReason, &v.PPPoEUsername, &v.OfflineSince, &v.FetchedAt,
		&v.TemperatureC, &v.VoltageMV, &v.BiasMA, &v.TxPowerDBm, &v.RxPowerDBm,
		&v.OLTID, &v.OLTName, &v.POPID, &v.LongOffline)
	return v, err
}

// OLTONUStats counts one OLT's ONUs for the dashboard.
type OLTONUStats struct {
	OLTID       int64
	Online      int
	Active      int // offline with a known history
	NoHistory   int
	LongOffline int
	// OldestFetch is the oldest snapshot time among the OLT's ONUs.
	OldestFetch time.Time
}

// ONUStatsByOLT counts ONUs per OLT in the database instead of loading them.
func (s *Store) ONUStatsByOLT(ctx context.Context, longOfflineAfter time.Duration) ([]OLTONUStats, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT n.olt_id,
		       count(*) FILTER (WHERE n.status = 'online'),
		       count(*) FILTER (WHERE `+outageSQL+`),
		       count(*) FILTER (WHERE `+noHistorySQL+`),
		       count(*) FILTER (WHERE `+longSQL+`),
		       min(n.fetched_at)
		FROM onus n GROUP BY n.olt_id`, longOfflineAfter)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (OLTONUStats, error) {
		var st OLTONUStats
		err := row.Scan(&st.OLTID, &st.Online, &st.Active, &st.NoHistory, &st.LongOffline, &st.OldestFetch)
		return st, err
	})
}

// LongestOfflineONUs returns up to limit ONUs offline longer than the
// threshold, longest first.
func (s *Store) LongestOfflineONUs(ctx context.Context, longOfflineAfter time.Duration, limit int) ([]ONUView, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+onuViewCols+` `+onuFrom+`
		WHERE `+longSQL+` ORDER BY n.offline_since, `+defaultOrder+` LIMIT $2`, longOfflineAfter, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanONUView)
}

// ListCleanupCandidates returns offline ONUs eligible for cleanup: those
// offline before cutoff (with known history) on an OLT with a synced clock,
// and optionally those with no history. Ordered oldest outage first, then OLT name, port and ONU ID.
func (s *Store) ListCleanupCandidates(ctx context.Context, longOfflineAfter time.Duration, cutoff time.Time, includeNoHistory bool) ([]ONUView, error) {
	cond := cleanupLongSQL
	if includeNoHistory {
		cond = `(` + noHistorySQL + ` OR ` + cleanupLongSQL + `)`
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+onuViewCols+`
		FROM onus n
		JOIN olts o ON o.id = n.olt_id
		WHERE n.status = 'offline' AND `+cond+`
		ORDER BY n.offline_since ASC NULLS LAST, o.name, n.pon_port, n.onu_id`,
		longOfflineAfter, cutoff)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, scanONUView)
	if items == nil {
		items = []ONUView{}
	}
	return items, err
}
