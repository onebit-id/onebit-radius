package db

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type NAS struct {
	Secret   string
	Enabled  bool
	TenantID int64
}

func LookupNASByIP(ctx context.Context, pool *pgxpool.Pool, ip string) (*NAS, error) {
	var n NAS
	err := pool.QueryRow(ctx, `SELECT secret, enabled, tenant_id FROM nas WHERE ip_address = $1`, ip).
		Scan(&n.Secret, &n.Enabled, &n.TenantID)
	if err != nil {
		return nil, err
	}
	return &n, nil
}

// ListNASTargets returns the id and ip_address of every registered NAS, for
// use by the periodic reachability health check.
func ListNASTargets(ctx context.Context, pool *pgxpool.Pool) ([]NASTarget, error) {
	rows, err := pool.Query(ctx, `SELECT id, ip_address FROM nas`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var targets []NASTarget
	for rows.Next() {
		var t NASTarget
		if err := rows.Scan(&t.ID, &t.IPAddress); err != nil {
			return nil, err
		}
		targets = append(targets, t)
	}
	return targets, rows.Err()
}

type NASTarget struct {
	ID        int64
	IPAddress string
}

// UpdateNASStatus records the outcome of a reachability check against a NAS.
// This is purely informational and never gates authentication - only the
// enabled column does that.
func UpdateNASStatus(ctx context.Context, pool *pgxpool.Pool, id int64, status string) error {
	_, err := pool.Exec(ctx, `UPDATE nas SET status=$1, updated_at=now() WHERE id=$2`, status, id)
	return err
}

type AuthUser struct {
	ID             int64
	Password       string
	IPAddress      *string
	RateLimit      *string
	Enabled        bool
	RemotePool     *string
	CustomerStatus string
	ProfileName    *string
	IsolirPool     *string
}

func LookupUserForAuth(ctx context.Context, pool *pgxpool.Pool, tenantID int64, username string) (*AuthUser, error) {
	var u AuthUser
	err := pool.QueryRow(ctx, `
		SELECT u.id, u.password, u.ip_address, p.rate_limit, u.enabled, p.remote_pool, COALESCE(u.customer_status, 'Active'), p.name, t.isolir_pool
		FROM pppoe_users u
		LEFT JOIN pppoe_profiles p ON p.id = u.profile_id
		LEFT JOIN tenants t ON t.id = u.tenant_id
		WHERE u.username = $1 AND u.tenant_id = $2
	`, username, tenantID).Scan(&u.ID, &u.Password, &u.IPAddress, &u.RateLimit, &u.Enabled, &u.RemotePool, &u.CustomerStatus, &u.ProfileName, &u.IsolirPool)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func MarkUserOnline(ctx context.Context, pool *pgxpool.Pool, tenantID int64, username string, framedIP string, sessionID string) error {
	_, err := pool.Exec(ctx,
		`UPDATE pppoe_users SET status='Online', last_login=now(), updated_at=now(), last_interim_update=now(), framed_ip_address=COALESCE(NULLIF($1, ''), framed_ip_address), acct_session_id=COALESCE(NULLIF($2, ''), acct_session_id) WHERE username=$3 AND tenant_id=$4`,
		framedIP, sessionID, username, tenantID)
	return err
}

type AcctData struct {
	SessionID        string
	UniqueID         string
	Username         string
	NASIP            string
	FramedIP         string
	CallingStationID string
	CalledStationID  string
	SessionTime      int64
	InputOctets      int64
	OutputOctets     int64
	TerminateCause   string
	TenantID         int64
}

func RecordAcctStart(ctx context.Context, pool *pgxpool.Pool, d AcctData) error {
	_ = MarkUserOnline(ctx, pool, d.TenantID, d.Username, d.FramedIP, d.SessionID)

	_, err := pool.Exec(ctx, `
		INSERT INTO radacct (
			acctsessionid, acctuniqueid, username, nasipaddress,
			framedipaddress, callingstationid, calledstationid,
			acctstarttime, acctupdatetime, tenant_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, now(), now(), $8)
	`, d.SessionID, d.UniqueID, d.Username, d.NASIP, d.FramedIP, d.CallingStationID, d.CalledStationID, d.TenantID)
	return err
}

func RecordAcctInterim(ctx context.Context, pool *pgxpool.Pool, d AcctData) error {
	_ = UpdateInterim(ctx, pool, d.TenantID, d.Username, d.FramedIP, d.SessionID)

	tag, err := pool.Exec(ctx, `
		UPDATE radacct
		SET acctupdatetime = now(),
		    acctsessiontime = $1,
		    acctinputoctets = $2,
		    acctoutputoctets = $3,
		    framedipaddress = COALESCE(NULLIF($4, ''), framedipaddress)
		WHERE acctsessionid = $5 AND username = $6 AND tenant_id = $7 AND acctstoptime IS NULL
	`, d.SessionTime, d.InputOctets, d.OutputOctets, d.FramedIP, d.SessionID, d.Username, d.TenantID)

	if err == nil && tag.RowsAffected() == 0 {
		// If start was missed, insert record
		_ = RecordAcctStart(ctx, pool, d)
	}
	return err
}

func RecordAcctStop(ctx context.Context, pool *pgxpool.Pool, d AcctData) error {
	_ = MarkUserOffline(ctx, pool, d.TenantID, d.Username, d.SessionID)

	tag, err := pool.Exec(ctx, `
		UPDATE radacct
		SET acctstoptime = now(),
		    acctupdatetime = now(),
		    acctsessiontime = $1,
		    acctinputoctets = $2,
		    acctoutputoctets = $3,
		    acctterminatecause = $4
		WHERE acctsessionid = $5 AND username = $6 AND tenant_id = $7 AND acctstoptime IS NULL
	`, d.SessionTime, d.InputOctets, d.OutputOctets, d.TerminateCause, d.SessionID, d.Username, d.TenantID)

	if err == nil && tag.RowsAffected() == 0 {
		// If start was missed, insert complete closed record
		_, err = pool.Exec(ctx, `
			INSERT INTO radacct (
				acctsessionid, acctuniqueid, username, nasipaddress,
				framedipaddress, callingstationid, calledstationid,
				acctstarttime, acctupdatetime, acctstoptime,
				acctsessiontime, acctinputoctets, acctoutputoctets,
				acctterminatecause, tenant_id
			) VALUES ($1, $2, $3, $4, $5, $6, $7, now() - interval '1 second' * $8, now(), now(), $8, $9, $10, $11, $12)
		`, d.SessionID, d.UniqueID, d.Username, d.NASIP, d.FramedIP, d.CallingStationID, d.CalledStationID, d.SessionTime, d.InputOctets, d.OutputOctets, d.TerminateCause, d.TenantID)
	}
	return err
}

func UpdateInterim(ctx context.Context, pool *pgxpool.Pool, tenantID int64, username string, framedIP string, sessionID string) error {
	_, err := pool.Exec(ctx,
		`UPDATE pppoe_users SET status='Online', updated_at=now(), last_interim_update=now(), framed_ip_address=COALESCE(NULLIF($1, ''), framed_ip_address), acct_session_id=COALESCE(NULLIF($2, ''), acct_session_id) WHERE username=$3 AND tenant_id=$4`,
		framedIP, sessionID, username, tenantID)
	return err
}

func MarkUserOffline(ctx context.Context, pool *pgxpool.Pool, tenantID int64, username string, sessionID string) error {
	_, err := pool.Exec(ctx,
		`UPDATE pppoe_users SET status='Offline', updated_at=now(), acct_session_id=NULL, framed_ip_address=NULL WHERE username=$1 AND tenant_id=$2 AND (acct_session_id=$3 OR $3='')`,
		username, tenantID, sessionID)
	return err
}

func UpdateFramedIP(ctx context.Context, pool *pgxpool.Pool, tenantID int64, username, ip string) error {
	_, err := pool.Exec(ctx, `UPDATE pppoe_users SET framed_ip_address=$1 WHERE username=$2 AND tenant_id=$3`, ip, username, tenantID)
	return err
}

func CleanupStaleSessions(ctx context.Context, pool *pgxpool.Pool, timeoutMinutes int) error {
	// Close stale radacct sessions as well
	_, _ = pool.Exec(ctx, `
		UPDATE radacct SET acctstoptime = now(), acctterminatecause = 'Admin-Reset'
		WHERE acctstoptime IS NULL AND acctupdatetime < now() - interval '1 minute' * $1
	`, timeoutMinutes)

	_, err := pool.Exec(ctx,
		`UPDATE pppoe_users SET status='Offline', updated_at=now(), acct_session_id=NULL, framed_ip_address=NULL 
		 WHERE status='Online' AND (last_interim_update IS NULL OR last_interim_update < now() - interval '1 minute' * $1)`,
		timeoutMinutes)
	return err
}

func ip2int(ip net.IP) uint32 {
	if len(ip) == 16 {
		return binary.BigEndian.Uint32(ip[12:16])
	}
	return binary.BigEndian.Uint32(ip)
}

func int2ip(nn uint32) net.IP {
	ip := make(net.IP, 4)
	binary.BigEndian.PutUint32(ip, nn)
	return ip
}

func AllocateIPFromPool(ctx context.Context, pool *pgxpool.Pool, tenantID int64, poolName string) (string, error) {
	var rangeStart, rangeEnd string
	err := pool.QueryRow(ctx, `SELECT range_start, range_end FROM ip_pools WHERE name=$1 AND tenant_id=$2`, poolName, tenantID).Scan(&rangeStart, &rangeEnd)
	if err != nil {
		return "", err
	}

	startIP := net.ParseIP(rangeStart)
	endIP := net.ParseIP(rangeEnd)
	if startIP == nil || endIP == nil {
		return "", fmt.Errorf("invalid ip range in pool %s", poolName)
	}

	start := ip2int(startIP.To4())
	end := ip2int(endIP.To4())

	rows, err := pool.Query(ctx, `
		SELECT framed_ip_address 
		FROM pppoe_users 
		WHERE tenant_id=$1 AND status='Online' AND framed_ip_address IS NOT NULL AND framed_ip_address <> ''
		UNION
		SELECT ip_address 
		FROM pppoe_users 
		WHERE tenant_id=$1 AND ip_address IS NOT NULL AND ip_address <> ''
	`, tenantID)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	usedIPs := make(map[uint32]bool)
	for rows.Next() {
		var ipStr string
		if err := rows.Scan(&ipStr); err != nil {
			continue
		}
		ip := net.ParseIP(ipStr)
		if ip != nil {
			usedIPs[ip2int(ip.To4())] = true
		}
	}

	for i := start; i <= end; i++ {
		if !usedIPs[i] {
			return int2ip(i).String(), nil
		}
	}
	return "", fmt.Errorf("pool %s exhausted", poolName)
}

type HotspotAuthVoucher struct {
	ID              int64
	Password        string
	ProfileName     string
	RateLimit       string
	ValiditySeconds int
	Status          string
	FirstLogin      *time.Time
	ExpiresAt       *time.Time
	SharedUsers     int
	QuotaBytes      int64
	BytesIn         int64
	BytesOut        int64
}

func LookupHotspotVoucherForAuth(ctx context.Context, pool *pgxpool.Pool, tenantID int64, code string) (*HotspotAuthVoucher, error) {
	var v HotspotAuthVoucher
	err := pool.QueryRow(ctx, `
		SELECT v.id, v.password, p.name, p.rate_limit, COALESCE(p.validity_seconds, 86400),
		       v.status, v.first_login, v.expires_at, COALESCE(p.shared_users, 1),
		       COALESCE(p.quota_bytes, 0), v.bytes_in, v.bytes_out
		FROM hotspot_vouchers v
		JOIN hotspot_profiles p ON p.id = v.profile_id
		WHERE (v.code = $1 OR v.code = lower($1) OR v.code = upper($1)) AND v.tenant_id = $2
	`, code, tenantID).Scan(
		&v.ID, &v.Password, &v.ProfileName, &v.RateLimit, &v.ValiditySeconds,
		&v.Status, &v.FirstLogin, &v.ExpiresAt, &v.SharedUsers,
		&v.QuotaBytes, &v.BytesIn, &v.BytesOut,
	)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func ActivateHotspotVoucherFirstLogin(ctx context.Context, pool *pgxpool.Pool, voucherID int64, validitySeconds int) error {
	_, err := pool.Exec(ctx, `
		UPDATE hotspot_vouchers
		SET first_login = COALESCE(first_login, now()),
		    last_login = now(),
		    status = 'ACTIVE',
		    expires_at = COALESCE(expires_at, now() + interval '1 second' * $1),
		    updated_at = now()
		WHERE id = $2
	`, validitySeconds, voucherID)
	return err
}

func UpdateHotspotVoucherUsage(ctx context.Context, pool *pgxpool.Pool, tenantID int64, code string, sessionTime, bytesIn, bytesOut int64, isStop bool) error {
	var statusUpdate string
	if isStop {
		statusUpdate = `, status = CASE WHEN expires_at IS NOT NULL AND expires_at < now() THEN 'EXPIRED' ELSE status END`
	}
	_, err := pool.Exec(ctx, `
		UPDATE hotspot_vouchers
		SET uptime_used = uptime_used + $1,
		    bytes_in = bytes_in + $2,
		    bytes_out = bytes_out + $3,
		    last_login = now(),
		    updated_at = now()`+statusUpdate+`
		WHERE (code = $4 OR code = lower($4) OR code = upper($4)) AND tenant_id = $5
	`, sessionTime, bytesIn, bytesOut, code, tenantID)
	return err
}

