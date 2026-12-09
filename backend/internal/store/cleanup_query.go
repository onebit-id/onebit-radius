package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Cleanup categories, as the cleanup page and logs name them.
const (
	CleanupLongOffline = "offline_20d"
	CleanupNoHistory   = "tanpa_riwayat"
)

// CleanupQuery selects one page of cleanup candidates: offline ONUs with no
// history, or offline since before Cutoff. Zero values mean "no filter".
type CleanupQuery struct {
	Cutoff   time.Time
	Category string // "", CleanupLongOffline or CleanupNoHistory
	OLTID    int64
	Search   string
	Offset   int
	Limit    int
}

type CleanupCounts struct {
	All         int `json:"all"`
	LongOffline int `json:"offline_20d"`
	NoHistory   int `json:"tanpa_riwayat"`
}

// CleanupPage is one page of candidates plus the filter counts. Counts follow
// OLT and search; OLTCounts follow category, so a combination with no
// candidates shows 0.
type CleanupPage struct {
	Items     []ONUView     `json:"items"`
	Total     int           `json:"total"`
	Counts    CleanupCounts `json:"counts"`
	OLTCounts []OLTCount    `json:"olt_counts"`
	// ClockSkipped lists OLTs whose ONUs offline before the cutoff are left
	// out because their clock is out of sync or was never checked.
	ClockSkipped []ClockSkippedOLT `json:"clock_skipped"`
}

type ClockSkippedOLT struct {
	OLTID       int64  `json:"olt_id"`
	OLTName     string `json:"olt_name"`
	SkewSeconds *int64 `json:"clock_skew_seconds"` // nil: never checked
	Count       int    `json:"count"`
}

// CleanupKey is the least the page needs to select a candidate and to show the
// selection's summary without loading the full rows.
type CleanupKey struct {
	OLTID     int64  `json:"olt_id"`
	OLTName   string `json:"olt_name"`
	PONPort   string `json:"pon_port"`
	ONUID     int    `json:"onu_id"`
	Serial    string `json:"serial"`
	NoHistory bool   `json:"no_history"`
}

// ONUKey identifies one ONU on its OLT.
type ONUKey struct {
	OLTID   int64
	PONPort string
	ONUID   int
}

// MaxClockSkewSeconds is how far an OLT clock may drift from the server before
// it is out of sync. Outage ages come from the OLT's logout times, so they are
// only trusted on an OLT whose clock was checked and found in sync.
const MaxClockSkewSeconds = 120

const (
	clockSyncedSQL = `COALESCE(abs(o.clock_skew_seconds) <= 120, false)`
	// $2 is always the cutoff. An outage older than the cutoff counts only on
	// an OLT with a synced clock; ONUs with no history do not depend on it.
	cleanupLongSQL      = `(NOT ` + noHistorySQL + ` AND n.offline_since < $2 AND ` + clockSyncedSQL + `)`
	cleanupCandidateSQL = `(n.status = 'offline' AND (` + noHistorySQL + ` OR (n.offline_since < $2 AND ` + clockSyncedSQL + `)))`
	// Statements that do not show long_offline still have $1, which Postgres
	// cannot type unless it is used.
	usesThreshold = `$1::interval IS NOT NULL`
	// Longest outage first; ONUs with no history (no outage start) last.
	cleanupOrder = `n.offline_since ASC NULLS LAST, ` + defaultOrder
)

func cleanupArgs(q CleanupQuery, longOfflineAfter time.Duration) *args {
	a := newArgs(longOfflineAfter)
	a.add(q.Cutoff)
	return a
}

func cleanupCategorySQL(category string) (string, error) {
	switch category {
	case "":
		return "true", nil
	case CleanupLongOffline:
		return cleanupLongSQL, nil
	case CleanupNoHistory:
		return noHistorySQL, nil
	}
	return "", fmt.Errorf("%w: kategori %q", ErrInvalidQuery, category)
}

// cleanupWhere is the filter for items and keys: candidate, category, OLT and search.
func cleanupWhere(q CleanupQuery, a *args) (string, error) {
	cat, err := cleanupCategorySQL(q.Category)
	if err != nil {
		return "", err
	}
	oltCond := "true"
	if q.OLTID > 0 {
		oltCond = "n.olt_id = " + a.add(q.OLTID)
	}
	return strings.Join([]string{cleanupCandidateSQL, cat, oltCond, searchSQL(q.Search, a)}, " AND "), nil
}

// QueryCleanupCandidates returns one page of cleanup candidates and the
// counts for the filters, read in one snapshot so they agree.
func (s *Store) QueryCleanupCandidates(ctx context.Context, q CleanupQuery, longOfflineAfter time.Duration) (CleanupPage, error) {
	if _, err := cleanupCategorySQL(q.Category); err != nil {
		return CleanupPage{}, err
	}
	page := CleanupPage{Items: []ONUView{}, OLTCounts: []OLTCount{}, ClockSkipped: []ClockSkippedOLT{}}
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		if err := page.readCounts(ctx, tx, q, longOfflineAfter); err != nil {
			return err
		}
		a := cleanupArgs(q, longOfflineAfter)
		where, err := cleanupWhere(q, a)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+onuViewCols+` `+onuFrom+`
			WHERE `+where+` ORDER BY `+cleanupOrder+`
			LIMIT `+a.add(q.Limit)+` OFFSET `+a.add(q.Offset), a.list...)
		if err != nil {
			return err
		}
		items, err := pgx.CollectRows(rows, scanONUView)
		if items != nil {
			page.Items = items
		}
		return err
	})
	if err != nil {
		return CleanupPage{}, err
	}
	return page, nil
}

// readCounts counts candidates per OLT in one pass, then derives the category
// counts (OLT and search applied), the OLT counts (category applied) and the
// OLTs skipped for their clock.
func (p *CleanupPage) readCounts(ctx context.Context, tx pgx.Tx, q CleanupQuery, longOfflineAfter time.Duration) error {
	a := cleanupArgs(q, longOfflineAfter)
	search := searchSQL(q.Search, a)
	// Reads past-cutoff outages on every OLT, so the skipped ones can be counted.
	rows, err := tx.Query(ctx, `
		SELECT o.id, o.name, o.clock_skew_seconds, `+clockSyncedSQL+`,
		       count(*) FILTER (WHERE nh), count(*) FILTER (WHERE NOT nh),
		       count(*) FILTER (WHERE m AND nh), count(*) FILTER (WHERE m AND NOT nh)
		FROM onus n JOIN olts o ON o.id = n.olt_id
		CROSS JOIN LATERAL (SELECT `+search+` AS m, `+noHistorySQL+` AS nh) s
		WHERE `+usesThreshold+` AND n.status = 'offline' AND (`+noHistorySQL+` OR n.offline_since < $2)
		GROUP BY o.id ORDER BY o.name COLLATE natural_sort, o.id`, a.list...)
	if err != nil {
		return err
	}
	var id int64
	var name string
	var skew *int64
	var synced bool
	var noHist, long, noHistMatch, longMatch int
	_, err = pgx.ForEachRow(rows, []any{&id, &name, &skew, &synced, &noHist, &long, &noHistMatch, &longMatch}, func() error {
		if !synced {
			if long > 0 {
				p.ClockSkipped = append(p.ClockSkipped, ClockSkippedOLT{OLTID: id, OLTName: name, SkewSeconds: skew, Count: long})
			}
			long, longMatch = 0, 0
		}
		if noHist+long == 0 {
			return nil
		}
		n := noHist + long
		switch q.Category {
		case CleanupLongOffline:
			n = long
		case CleanupNoHistory:
			n = noHist
		}
		p.OLTCounts = append(p.OLTCounts, OLTCount{OLTID: id, OLTName: name, Count: n})
		if q.OLTID == 0 || q.OLTID == id {
			p.Counts.NoHistory += noHistMatch
			p.Counts.LongOffline += longMatch
		}
		return nil
	})
	if err != nil {
		return err
	}
	p.Counts.All = p.Counts.NoHistory + p.Counts.LongOffline
	switch q.Category {
	case CleanupLongOffline:
		p.Total = p.Counts.LongOffline
	case CleanupNoHistory:
		p.Total = p.Counts.NoHistory
	default:
		p.Total = p.Counts.All
	}
	return nil
}

// ListCleanupKeys returns up to limit candidates matching q's filters, in page
// order, with just enough to select them.
func (s *Store) ListCleanupKeys(ctx context.Context, q CleanupQuery, longOfflineAfter time.Duration, limit int) ([]CleanupKey, error) {
	a := cleanupArgs(q, longOfflineAfter)
	where, err := cleanupWhere(q, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT n.olt_id, o.name, n.pon_port, n.onu_id, n.serial, `+noHistorySQL+`
		`+onuFrom+`
		WHERE `+usesThreshold+` AND `+where+` ORDER BY `+cleanupOrder+` LIMIT `+a.add(limit), a.list...)
	if err != nil {
		return nil, err
	}
	keys, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (CleanupKey, error) {
		var k CleanupKey
		err := row.Scan(&k.OLTID, &k.OLTName, &k.PONPort, &k.ONUID, &k.Serial, &k.NoHistory)
		return k, err
	})
	if keys == nil {
		keys = []CleanupKey{}
	}
	return keys, err
}

// ONUsByKey returns the ONUs that still exist among keys, so a few ONUs can be
// checked without reading every ONU.
func (s *Store) ONUsByKey(ctx context.Context, keys []ONUKey, longOfflineAfter time.Duration) ([]ONUView, error) {
	if len(keys) == 0 {
		return []ONUView{}, nil
	}
	olts := make([]int64, len(keys))
	ports := make([]string, len(keys))
	ids := make([]int32, len(keys))
	for i, k := range keys {
		olts[i], ports[i], ids[i] = k.OLTID, k.PONPort, int32(k.ONUID)
	}
	rows, err := s.pool.Query(ctx, `SELECT `+onuViewCols+`
		FROM (SELECT DISTINCT * FROM unnest($2::bigint[], $3::text[], $4::int[])) k(olt_id, pon_port, onu_id)
		JOIN onus n ON n.olt_id = k.olt_id AND n.pon_port = k.pon_port AND n.onu_id = k.onu_id
		JOIN olts o ON o.id = n.olt_id`, longOfflineAfter, olts, ports, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanONUView)
}
