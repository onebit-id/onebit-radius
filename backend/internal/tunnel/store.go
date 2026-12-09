package tunnel

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	Pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store { return &Store{Pool: pool} }

type Server struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	Host           string    `json:"host"`
	APIPort        int       `json:"api_port"`
	APITLS         bool      `json:"api_tls"`
	TLSSkipVerify  bool      `json:"tls_skip_verify"`
	Username       string    `json:"username"`
	PasswordEnc    string    `json:"-"`
	PublicAddress  string    `json:"public_address"`
	VPNPool        string    `json:"vpn_pool"`
	LocalAddress   string    `json:"local_address"`
	DefaultProfile string    `json:"default_profile"`
	WGInterface    string    `json:"wg_interface"`
	Location       string    `json:"location"`
	PublicEnabled  bool      `json:"public_enabled"`
	SellTypes      []string  `json:"sell_types"`
	ForwardStart   int       `json:"forward_start"`
	ForwardEnd     int       `json:"forward_end"`
	Notes          string    `json:"notes"`
	AccountCount   int       `json:"account_count"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type VPNAccount struct {
	ID               int64     `json:"id"`
	TenantID         int64     `json:"tenant_id"`
	ServerID         int64     `json:"server_id"`
	ServerName       string    `json:"server_name"`
	ServerPublicAddr string    `json:"server_public_address"`
	ServerLocalAddr  string    `json:"server_local_address"`
	WGInterface      string    `json:"wg_interface"`
	NASID            *int64    `json:"nas_id,omitempty"`
	NASName          string    `json:"nas_name,omitempty"`
	Customer         string    `json:"customer"`
	Username         string    `json:"username"`
	Type             string    `json:"type"`
	PasswordEnc      string    `json:"-"`
	TunnelIP         string    `json:"tunnel_ip"`
	Profile          string    `json:"profile"`
	WGPublicKey      string    `json:"wg_public_key,omitempty"`
	WGPrivateKeyEnc  string    `json:"-"`
	Disabled         bool      `json:"disabled"`
	Notes            string    `json:"notes"`
	ForwardCount     int       `json:"forward_count"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type PortForward struct {
	ID            int64     `json:"id"`
	TenantID      int64     `json:"tenant_id"`
	VPNAccountID  int64     `json:"vpn_account_id"`
	ServerID      int64     `json:"server_id"`
	ServerName    string    `json:"server_name"`
	PublicAddress string    `json:"public_address"`
	TunnelIP      string    `json:"tunnel_ip"`
	VPNType       string    `json:"vpn_type"`
	VPNUsername   string    `json:"vpn_username"`
	WGInterface   string    `json:"wg_interface"`
	Name          string    `json:"name"`
	Protocol      string    `json:"protocol"`
	PublicPort    int       `json:"public_port"`
	TargetPort    int       `json:"target_port"`
	Disabled      bool      `json:"disabled"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func mapPGError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return errConflict("Data sudah ada (duplikat): " + pgErr.Detail)
		case "23503":
			return errConflict("Data masih direferensikan oleh data lain")
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound("Data tidak ditemukan")
	}
	return err
}

// ---- Servers (CHR) ----

func (s *Store) ListServers(ctx context.Context, onlyPublic bool) ([]Server, error) {
	q := `
		SELECT s.id, s.name, s.host, s.api_port, s.api_tls, s.tls_skip_verify,
		       s.username, s.password_enc, s.public_address, s.vpn_pool, s.local_address,
		       s.default_profile, s.wg_interface, s.location, s.public_enabled, s.sell_types,
		       s.forward_start, s.forward_end, s.notes,
		       (SELECT count(*) FROM tunnel_vpn_accounts a WHERE a.server_id = s.id),
		       s.created_at, s.updated_at
		FROM tunnel_servers s`
	if onlyPublic {
		q += ` WHERE s.public_enabled = TRUE`
	}
	q += ` ORDER BY s.name ASC`
	rows, err := s.Pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Server{}
	for rows.Next() {
		var srv Server
		if err := rows.Scan(
			&srv.ID, &srv.Name, &srv.Host, &srv.APIPort, &srv.APITLS, &srv.TLSSkipVerify,
			&srv.Username, &srv.PasswordEnc, &srv.PublicAddress, &srv.VPNPool, &srv.LocalAddress,
			&srv.DefaultProfile, &srv.WGInterface, &srv.Location, &srv.PublicEnabled, &srv.SellTypes,
			&srv.ForwardStart, &srv.ForwardEnd, &srv.Notes, &srv.AccountCount, &srv.CreatedAt, &srv.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, srv)
	}
	return out, rows.Err()
}

func (s *Store) GetServer(ctx context.Context, id int64) (*Server, error) {
	var srv Server
	err := s.Pool.QueryRow(ctx, `
		SELECT s.id, s.name, s.host, s.api_port, s.api_tls, s.tls_skip_verify,
		       s.username, s.password_enc, s.public_address, s.vpn_pool, s.local_address,
		       s.default_profile, s.wg_interface, s.location, s.public_enabled, s.sell_types,
		       s.forward_start, s.forward_end, s.notes,
		       (SELECT count(*) FROM tunnel_vpn_accounts a WHERE a.server_id = s.id),
		       s.created_at, s.updated_at
		FROM tunnel_servers s WHERE s.id = $1`, id,
	).Scan(
		&srv.ID, &srv.Name, &srv.Host, &srv.APIPort, &srv.APITLS, &srv.TLSSkipVerify,
		&srv.Username, &srv.PasswordEnc, &srv.PublicAddress, &srv.VPNPool, &srv.LocalAddress,
		&srv.DefaultProfile, &srv.WGInterface, &srv.Location, &srv.PublicEnabled, &srv.SellTypes,
		&srv.ForwardStart, &srv.ForwardEnd, &srv.Notes, &srv.AccountCount, &srv.CreatedAt, &srv.UpdatedAt,
	)
	if err != nil {
		return nil, mapPGError(err)
	}
	return &srv, nil
}

func (s *Store) CreateServer(ctx context.Context, srv *Server) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO tunnel_servers (
			name, host, api_port, api_tls, tls_skip_verify, username, password_enc,
			public_address, vpn_pool, local_address, default_profile, wg_interface,
			location, public_enabled, sell_types, forward_start, forward_end, notes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
		RETURNING id`,
		srv.Name, srv.Host, srv.APIPort, srv.APITLS, srv.TLSSkipVerify, srv.Username, srv.PasswordEnc,
		srv.PublicAddress, srv.VPNPool, srv.LocalAddress, srv.DefaultProfile, srv.WGInterface,
		srv.Location, srv.PublicEnabled, srv.SellTypes, srv.ForwardStart, srv.ForwardEnd, srv.Notes,
	).Scan(&id)
	if err != nil {
		return 0, mapPGError(err)
	}
	return id, nil
}

func (s *Store) UpdateServer(ctx context.Context, srv *Server) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE tunnel_servers SET
			name=$2, host=$3, api_port=$4, api_tls=$5, tls_skip_verify=$6,
			username=$7, password_enc=$8, public_address=$9, vpn_pool=$10,
			local_address=$11, default_profile=$12, wg_interface=$13, location=$14,
			public_enabled=$15, sell_types=$16, forward_start=$17, forward_end=$18,
			notes=$19, updated_at=now()
		WHERE id=$1`,
		srv.ID, srv.Name, srv.Host, srv.APIPort, srv.APITLS, srv.TLSSkipVerify,
		srv.Username, srv.PasswordEnc, srv.PublicAddress, srv.VPNPool,
		srv.LocalAddress, srv.DefaultProfile, srv.WGInterface, srv.Location,
		srv.PublicEnabled, srv.SellTypes, srv.ForwardStart, srv.ForwardEnd, srv.Notes,
	)
	return mapPGError(err)
}

func (s *Store) DeleteServer(ctx context.Context, id int64) error {
	ct, err := s.Pool.Exec(ctx, `DELETE FROM tunnel_servers WHERE id = $1`, id)
	if err != nil {
		return mapPGError(err)
	}
	if ct.RowsAffected() == 0 {
		return errNotFound("Server CHR tidak ditemukan")
	}
	return nil
}

// ---- VPN Accounts ----

const accountSelectCols = `
	SELECT a.id, a.tenant_id, a.server_id, s.name, s.public_address, s.local_address, s.wg_interface,
	       a.nas_id, COALESCE(n.name, ''), a.customer, a.username, a.type, a.password_enc,
	       a.tunnel_ip, a.profile, a.wg_public_key, a.wg_private_key_enc, a.disabled, a.notes,
	       (SELECT count(*) FROM tunnel_port_forwards pf WHERE pf.vpn_account_id = a.id),
	       a.created_at, a.updated_at
	FROM tunnel_vpn_accounts a
	JOIN tunnel_servers s ON s.id = a.server_id
	LEFT JOIN nas n ON n.id = a.nas_id`

func scanAccount(row pgx.Row) (*VPNAccount, error) {
	var a VPNAccount
	err := row.Scan(
		&a.ID, &a.TenantID, &a.ServerID, &a.ServerName, &a.ServerPublicAddr, &a.ServerLocalAddr, &a.WGInterface,
		&a.NASID, &a.NASName, &a.Customer, &a.Username, &a.Type, &a.PasswordEnc,
		&a.TunnelIP, &a.Profile, &a.WGPublicKey, &a.WGPrivateKeyEnc, &a.Disabled, &a.Notes,
		&a.ForwardCount, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return nil, mapPGError(err)
	}
	return &a, nil
}

func (s *Store) ListAccounts(ctx context.Context, tenantID *int64, serverID *int64) ([]VPNAccount, error) {
	q := accountSelectCols + ` WHERE 1=1`
	args := []any{}
	if tenantID != nil {
		args = append(args, *tenantID)
		q += fmt.Sprintf(` AND a.tenant_id = $%d`, len(args))
	}
	if serverID != nil {
		args = append(args, *serverID)
		q += fmt.Sprintf(` AND a.server_id = $%d`, len(args))
	}
	q += ` ORDER BY a.id DESC`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VPNAccount{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (s *Store) GetAccount(ctx context.Context, id int64) (*VPNAccount, error) {
	return scanAccount(s.Pool.QueryRow(ctx, accountSelectCols+` WHERE a.id = $1`, id))
}

func (s *Store) ListAccountsByServer(ctx context.Context, serverID int64) ([]VPNAccount, error) {
	return s.ListAccounts(ctx, nil, &serverID)
}

func (s *Store) UpdateAccount(ctx context.Context, id int64, customer, profile, notes string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE tunnel_vpn_accounts SET customer=$2, profile=$3, notes=$4, updated_at=now()
		WHERE id=$1`, id, customer, profile, notes)
	return mapPGError(err)
}

func (s *Store) SetAccountDisabled(ctx context.Context, id int64, disabled bool) error {
	_, err := s.Pool.Exec(ctx, `UPDATE tunnel_vpn_accounts SET disabled=$2, updated_at=now() WHERE id=$1`, id, disabled)
	return mapPGError(err)
}

func (s *Store) SetAccountPassword(ctx context.Context, id int64, enc string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE tunnel_vpn_accounts SET password_enc=$2, updated_at=now() WHERE id=$1`, id, enc)
	return mapPGError(err)
}

func (s *Store) LinkAccountNAS(ctx context.Context, id int64, nasID *int64) error {
	_, err := s.Pool.Exec(ctx, `UPDATE tunnel_vpn_accounts SET nas_id=$2, updated_at=now() WHERE id=$1`, id, nasID)
	return mapPGError(err)
}

func (s *Store) DeleteAccount(ctx context.Context, id int64) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM tunnel_vpn_accounts WHERE id=$1`, id)
	return mapPGError(err)
}

func (s *Store) CountForwardsForAccount(ctx context.Context, accountID int64) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM tunnel_port_forwards WHERE vpn_account_id=$1`, accountID).Scan(&n)
	return n, err
}

// ---- AccountTx (serialized per CHR server) ----

type AccountTx struct {
	tx pgx.Tx
}

func (s *Store) BeginAccountTx(ctx context.Context, serverID int64) (*AccountTx, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	// Serialize IP/port allocation per CHR server.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, serverID); err != nil {
		tx.Rollback(ctx)
		return nil, err
	}
	return &AccountTx{tx: tx}, nil
}

func (t *AccountTx) Rollback(ctx context.Context) error { return t.tx.Rollback(ctx) }
func (t *AccountTx) Commit(ctx context.Context) error   { return t.tx.Commit(ctx) }

func (t *AccountTx) UsedIPs(ctx context.Context, serverID int64) ([]string, error) {
	rows, err := t.tx.Query(ctx, `SELECT tunnel_ip FROM tunnel_vpn_accounts WHERE server_id=$1`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var ip string
		if err := rows.Scan(&ip); err != nil {
			return nil, err
		}
		out = append(out, ip)
	}
	return out, rows.Err()
}

func (t *AccountTx) InsertAccount(ctx context.Context, a *VPNAccount) (int64, error) {
	var id int64
	err := t.tx.QueryRow(ctx, `
		INSERT INTO tunnel_vpn_accounts (
			tenant_id, server_id, customer, username, type, password_enc,
			tunnel_ip, profile, wg_public_key, wg_private_key_enc, notes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING id`,
		a.TenantID, a.ServerID, a.Customer, a.Username, a.Type, a.PasswordEnc,
		a.TunnelIP, a.Profile, a.WGPublicKey, a.WGPrivateKeyEnc, a.Notes,
	).Scan(&id)
	if err != nil {
		return 0, mapPGError(err)
	}
	return id, nil
}

func (t *AccountTx) UsedForwardPorts(ctx context.Context, serverID int64) ([]int, error) {
	rows, err := t.tx.Query(ctx, `SELECT public_port FROM tunnel_port_forwards WHERE server_id=$1`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var p int
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (t *AccountTx) InsertForward(ctx context.Context, f *PortForward) (int64, error) {
	var id int64
	err := t.tx.QueryRow(ctx, `
		INSERT INTO tunnel_port_forwards (
			tenant_id, vpn_account_id, server_id, name, protocol, public_port, target_port
		) VALUES ($1,$2,$3,$4,$5,$6,$7)
		RETURNING id`,
		f.TenantID, f.VPNAccountID, f.ServerID, f.Name, f.Protocol, f.PublicPort, f.TargetPort,
	).Scan(&id)
	if err != nil {
		return 0, mapPGError(err)
	}
	return id, nil
}

// ---- Port Forwards ----

const forwardSelectCols = `
	SELECT f.id, f.tenant_id, f.vpn_account_id, f.server_id, s.name, s.public_address,
	       a.tunnel_ip, a.type, a.username, s.wg_interface,
	       f.name, f.protocol, f.public_port, f.target_port, f.disabled,
	       f.created_at, f.updated_at
	FROM tunnel_port_forwards f
	JOIN tunnel_vpn_accounts a ON a.id = f.vpn_account_id
	JOIN tunnel_servers s ON s.id = f.server_id`

func scanForward(row pgx.Row) (*PortForward, error) {
	var f PortForward
	err := row.Scan(
		&f.ID, &f.TenantID, &f.VPNAccountID, &f.ServerID, &f.ServerName, &f.PublicAddress,
		&f.TunnelIP, &f.VPNType, &f.VPNUsername, &f.WGInterface,
		&f.Name, &f.Protocol, &f.PublicPort, &f.TargetPort, &f.Disabled,
		&f.CreatedAt, &f.UpdatedAt,
	)
	if err != nil {
		return nil, mapPGError(err)
	}
	return &f, nil
}

func (s *Store) ListForwards(ctx context.Context, tenantID *int64, accountID *int64) ([]PortForward, error) {
	q := forwardSelectCols + ` WHERE 1=1`
	args := []any{}
	if tenantID != nil {
		args = append(args, *tenantID)
		q += fmt.Sprintf(` AND f.tenant_id = $%d`, len(args))
	}
	if accountID != nil {
		args = append(args, *accountID)
		q += fmt.Sprintf(` AND f.vpn_account_id = $%d`, len(args))
	}
	q += ` ORDER BY f.id DESC`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PortForward{}
	for rows.Next() {
		f, err := scanForward(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *f)
	}
	return out, rows.Err()
}

func (s *Store) GetForward(ctx context.Context, id int64) (*PortForward, error) {
	return scanForward(s.Pool.QueryRow(ctx, forwardSelectCols+` WHERE f.id = $1`, id))
}

func (s *Store) SetForwardDisabled(ctx context.Context, id int64, disabled bool) error {
	_, err := s.Pool.Exec(ctx, `UPDATE tunnel_port_forwards SET disabled=$2, updated_at=now() WHERE id=$1`, id, disabled)
	return mapPGError(err)
}

func (s *Store) DeleteForward(ctx context.Context, id int64) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM tunnel_port_forwards WHERE id=$1`, id)
	return mapPGError(err)
}
