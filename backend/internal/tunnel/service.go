package tunnel

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"radius/backend/internal/secret"
)

const (
	pathSecret = "/ppp/secret"
	pathActive = "/ppp/active"
	pathPeers  = "/interface/wireguard/peers"
	pathWG     = "/interface/wireguard"
	pathNAT    = "/ip/firewall/nat"

	routerTimeout  = 12 * time.Second
	wgOnlineWindow = 3 * time.Minute

	forwardCommentPrefix = "OneBit Tunnel PF "
)

var (
	usernameRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)
	forwardNameRe = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._-]{0,63}$`)
	validTypes    = map[string]string{"l2tp": "l2tp", "sstp": "sstp", "ovpn": "ovpn", "pptp": "pptp", "wireguard": ""}
)

func ValidType(t string) bool {
	_, ok := validTypes[t]
	return ok
}

type Service struct {
	Store *Store
	Box   *secret.Box
}

func NewService(s *Store, box *secret.Box) *Service {
	return &Service{Store: s, Box: box}
}

func (s *Service) Connect(ctx context.Context, srv *Server) (*rosClient, error) {
	password, err := s.Box.Decrypt(srv.PasswordEnc)
	if err != nil {
		return nil, err
	}
	c, err := dialROS(ctx, rosOptions{
		Host: srv.Host, Port: srv.APIPort, TLS: srv.APITLS, InsecureSkipVerify: srv.TLSSkipVerify,
		Username: srv.Username, Password: password, Timeout: routerTimeout,
	})
	if err != nil {
		return nil, errUpstream(fmt.Sprintf("CHR %s: %v", srv.Name, err))
	}
	return c, nil
}

func routerErr(err error) error {
	var trap *trapError
	if errors.As(err, &trap) {
		return errUpstream("RouterOS menolak perintah: " + trap.Message)
	}
	return errUpstream("Gagal berkomunikasi dengan CHR: " + err.Error())
}

func detached(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
}

// ---- Server status ----

type ServiceState struct {
	Enabled bool   `json:"enabled"`
	Detail  string `json:"detail,omitempty"`
}

type ServerStatus struct {
	Identity   string                  `json:"identity"`
	Version    string                  `json:"version"`
	Board      string                  `json:"board"`
	Uptime     string                  `json:"uptime"`
	CPULoad    string                  `json:"cpu_load"`
	FreeMemory string                  `json:"free_memory"`
	TotalMem   string                  `json:"total_memory"`
	Services   map[string]ServiceState `json:"services"`
	Profiles   []string                `json:"profiles"`
	WGIfaces   []string                `json:"wg_interfaces"`
}

func (s *Service) ServerStatus(ctx context.Context, srv *Server) (*ServerStatus, error) {
	c, err := s.Connect(ctx, srv)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	res, err := c.Print(ctx, "/system/resource", nil)
	if err != nil {
		return nil, routerErr(err)
	}
	st := &ServerStatus{Services: map[string]ServiceState{}, Profiles: []string{}, WGIfaces: []string{}}
	if len(res) > 0 {
		st.Version, st.Board, st.Uptime = res[0]["version"], res[0]["board-name"], res[0]["uptime"]
		st.CPULoad, st.FreeMemory, st.TotalMem = res[0]["cpu-load"], res[0]["free-memory"], res[0]["total-memory"]
	}
	if id, err := c.Print(ctx, "/system/identity", nil); err == nil && len(id) > 0 {
		st.Identity = id[0]["name"]
	}
	for key, path := range map[string]string{
		"l2tp": "/interface/l2tp-server/server", "sstp": "/interface/sstp-server/server",
		"ovpn": "/interface/ovpn-server/server", "pptp": "/interface/pptp-server/server",
	} {
		st.Services[key] = ServiceState{Enabled: serviceEnabled(ctx, c, path)}
	}
	if rows, err := c.Print(ctx, "/ppp/profile", nil); err == nil {
		for _, r := range rows {
			st.Profiles = append(st.Profiles, r["name"])
		}
	}
	if rows, err := c.Print(ctx, pathWG, nil); err == nil {
		for _, r := range rows {
			st.WGIfaces = append(st.WGIfaces, r["name"])
		}
	}
	st.Services["wireguard"] = ServiceState{Enabled: srv.WGInterface != "" && contains(st.WGIfaces, srv.WGInterface), Detail: srv.WGInterface}
	return st, nil
}

func serviceEnabled(ctx context.Context, c *rosClient, path string) bool {
	rows, err := c.Print(ctx, path, nil)
	if err != nil {
		return false
	}
	for _, r := range rows {
		if r.Bool("enabled") || (r["enabled"] == "" && r["disabled"] == "false") {
			return true
		}
	}
	return false
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// ---- VPN Account CRUD ----

type CreateAccountInput struct {
	TenantID int64  `json:"-"`
	ServerID int64  `json:"server_id"`
	Customer string `json:"customer"`
	Username string `json:"username"`
	Type     string `json:"type"`
	Password string `json:"password"`
	Profile  string `json:"profile"`
	TunnelIP string `json:"tunnel_ip"`
	Notes    string `json:"notes"`
}

func (s *Service) CreateAccount(ctx context.Context, in CreateAccountInput) (*VPNAccount, error) {
	ctx, cancel := detached(ctx)
	defer cancel()
	in.Customer = strings.TrimSpace(in.Customer)
	in.Username = strings.TrimSpace(in.Username)
	if in.Customer == "" {
		return nil, errInvalid("Nama router / pelanggan wajib diisi")
	}
	if !usernameRe.MatchString(in.Username) {
		return nil, errInvalid("Username hanya boleh huruf, angka, dan . _ @ - (maksimal 64 karakter)")
	}
	if _, ok := validTypes[in.Type]; !ok {
		return nil, errInvalid("Tipe VPN tidak dikenal")
	}
	srv, err := s.Store.GetServer(ctx, in.ServerID)
	if err != nil {
		return nil, err
	}
	if in.Type == "wireguard" && srv.WGInterface == "" {
		return nil, errInvalid("Server CHR ini belum punya interface WireGuard")
	}

	acc := &VPNAccount{
		TenantID: in.TenantID, ServerID: srv.ID, Customer: in.Customer,
		Username: in.Username, Type: in.Type, Notes: in.Notes,
	}
	if err := s.prepareCredentials(acc, in, srv); err != nil {
		return nil, err
	}

	c, err := s.Connect(ctx, srv)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	tx, err := s.Store.BeginAccountTx(ctx, srv.ID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))

	acc.TunnelIP, err = s.pickIP(ctx, c, tx, srv, in.TunnelIP)
	if err != nil {
		return nil, err
	}
	acc.ID, err = tx.InsertAccount(ctx, acc)
	if err != nil {
		return nil, err
	}
	if err := s.addOnRouter(ctx, c, srv, acc); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		if rmErr := s.removeFromRouter(context.WithoutCancel(ctx), c, srv, acc); rmErr != nil {
			slog.Error("akun tunnel yatim di router", "server", srv.Name, "username", acc.Username, "err", rmErr)
		}
		return nil, err
	}
	return s.Store.GetAccount(ctx, acc.ID)
}

func (s *Service) prepareCredentials(acc *VPNAccount, in CreateAccountInput, srv *Server) error {
	if acc.Type == "wireguard" {
		priv, pub, err := generateWGKeys()
		if err != nil {
			return err
		}
		acc.WGPublicKey = pub
		acc.WGPrivateKeyEnc, err = s.Box.Encrypt(priv)
		return err
	}
	if in.Password == "" {
		generated, err := RandomPassword(20)
		if err != nil {
			return err
		}
		in.Password = generated
	}
	acc.Profile = in.Profile
	if acc.Profile == "" {
		acc.Profile = srv.DefaultProfile
	}
	var err error
	acc.PasswordEnc, err = s.Box.Encrypt(in.Password)
	return err
}

func accountComment(a *VPNAccount) string {
	return fmt.Sprintf("OneBit[T%d]: %s", a.TenantID, a.Customer)
}

func (s *Service) addOnRouter(ctx context.Context, c *rosClient, srv *Server, acc *VPNAccount) error {
	comment := accountComment(acc)
	var err error
	if acc.Type == "wireguard" {
		_, err = c.Add(ctx, pathPeers, map[string]string{
			"interface":       srv.WGInterface,
			"public-key":      acc.WGPublicKey,
			"allowed-address": acc.TunnelIP + "/32",
			"comment":         comment,
		})
	} else {
		var password string
		password, err = s.Box.Decrypt(acc.PasswordEnc)
		if err != nil {
			return err
		}
		_, err = c.Add(ctx, pathSecret, map[string]string{
			"name":           acc.Username,
			"password":       password,
			"service":        validTypes[acc.Type],
			"profile":        acc.Profile,
			"local-address":  srv.LocalAddress,
			"remote-address": acc.TunnelIP,
			"comment":        comment,
		})
	}
	if err != nil {
		return routerErr(err)
	}
	return nil
}

func (s *Service) pickIP(ctx context.Context, c *rosClient, tx *AccountTx, srv *Server, requested string) (string, error) {
	used := map[string]bool{}
	dbIPs, err := tx.UsedIPs(ctx, srv.ID)
	if err != nil {
		return "", err
	}
	for _, ip := range dbIPs {
		used[ip] = true
	}
	secrets, err := c.Print(ctx, pathSecret, nil)
	if err != nil {
		return "", routerErr(err)
	}
	for _, r := range secrets {
		used[r["remote-address"]] = true
	}
	if srv.WGInterface != "" {
		peers, err := c.Print(ctx, pathPeers, nil)
		if err != nil {
			return "", routerErr(err)
		}
		for _, r := range peers {
			for _, a := range strings.Split(r["allowed-address"], ",") {
				used[strings.TrimSuffix(strings.TrimSpace(a), "/32")] = true
			}
		}
	}
	if requested != "" {
		return checkRequestedIP(srv.VPNPool, srv.LocalAddress, requested, used)
	}
	return AllocateIP(srv.VPNPool, srv.LocalAddress, used)
}

func checkRequestedIP(pool, local, requested string, used map[string]bool) (string, error) {
	prefix, err := netip.ParsePrefix(pool)
	if err != nil {
		return "", errInvalid("Pool server tidak valid")
	}
	addr, err := netip.ParseAddr(requested)
	if err != nil || !prefix.Contains(addr) {
		return "", errInvalid("IP tunnel harus berada di dalam pool " + pool)
	}
	if addr.String() == local || used[addr.String()] {
		return "", errConflict("IP " + requested + " sudah dipakai")
	}
	return addr.String(), nil
}

func AllocateIP(pool, local string, used map[string]bool) (string, error) {
	prefix, err := netip.ParsePrefix(pool)
	if err != nil || !prefix.Addr().Is4() {
		return "", errInvalid("Pool server tidak valid")
	}
	prefix = prefix.Masked()
	last := lastAddr(prefix)
	for a := prefix.Addr().Next(); a.IsValid() && prefix.Contains(a) && a != last; a = a.Next() {
		if s := a.String(); s != local && !used[s] {
			return s, nil
		}
	}
	return "", errConflict("Pool " + pool + " sudah habis")
}

func lastAddr(p netip.Prefix) netip.Addr {
	b := p.Addr().As4()
	v := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
	v |= 1<<(32-p.Bits()) - 1
	return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
}

func ValidatePool(pool, local string) error {
	prefix, err := netip.ParsePrefix(pool)
	if err != nil || !prefix.Addr().Is4() {
		return errInvalid("Pool harus berformat CIDR IPv4, contoh 10.200.0.0/24")
	}
	if prefix.Bits() < 16 || prefix.Bits() > 30 {
		return errInvalid("Ukuran pool harus antara /16 dan /30")
	}
	addr, err := netip.ParseAddr(local)
	if err != nil || !prefix.Contains(addr) {
		return errInvalid("Alamat lokal harus berada di dalam pool")
	}
	return nil
}

func generateWGKeys() (priv, pub string, err error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(key.Bytes()),
		base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()), nil
}

func RandomPassword(n int) (string, error) {
	const alphabet = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	out := make([]byte, n)
	for i := range out {
		idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		out[i] = alphabet[idx.Int64()]
	}
	return string(out), nil
}

func (s *Service) withAccount(ctx context.Context, id int64, fn func(context.Context, *rosClient, *Server, *VPNAccount) error) error {
	ctx, cancel := detached(ctx)
	defer cancel()
	acc, err := s.Store.GetAccount(ctx, id)
	if err != nil {
		return err
	}
	srv, err := s.Store.GetServer(ctx, acc.ServerID)
	if err != nil {
		return err
	}
	c, err := s.Connect(ctx, srv)
	if err != nil {
		return err
	}
	defer c.Close()
	return fn(ctx, c, srv, acc)
}

func findRouterID(ctx context.Context, c *rosClient, acc *VPNAccount) (string, error) {
	path, query := pathSecret, map[string]string{"name": acc.Username}
	if acc.Type == "wireguard" {
		path, query = pathPeers, map[string]string{"public-key": acc.WGPublicKey}
	}
	rows, err := c.Print(ctx, path, query)
	if err != nil {
		return "", routerErr(err)
	}
	if len(rows) == 0 {
		return "", nil
	}
	return rows[0][".id"], nil
}

func mustFindRouterID(ctx context.Context, c *rosClient, acc *VPNAccount) (string, error) {
	id, err := findRouterID(ctx, c, acc)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", errConflict("Akun " + acc.Username + " tidak ada lagi di CHR. Hapus lalu buat ulang.")
	}
	return id, nil
}

func (s *Service) SetAccountDisabled(ctx context.Context, id int64, disabled bool) error {
	return s.withAccount(ctx, id, func(ctx context.Context, c *rosClient, _ *Server, acc *VPNAccount) error {
		routerID, err := mustFindRouterID(ctx, c, acc)
		if err != nil {
			return err
		}
		path := pathSecret
		if acc.Type == "wireguard" {
			path = pathPeers
		}
		if err := c.Set(ctx, path, routerID, map[string]string{"disabled": strconv.FormatBool(disabled)}); err != nil {
			return routerErr(err)
		}
		if err := s.Store.SetAccountDisabled(ctx, id, disabled); err != nil {
			return err
		}
		if disabled && acc.Type != "wireguard" {
			return dropSessions(ctx, c, acc.Username)
		}
		return nil
	})
}

func dropSessions(ctx context.Context, c *rosClient, username string) error {
	rows, err := c.Print(ctx, pathActive, map[string]string{"name": username})
	if err != nil {
		return routerErr(err)
	}
	for _, r := range rows {
		if err := c.Remove(ctx, pathActive, r[".id"]); err != nil {
			return routerErr(err)
		}
	}
	return nil
}

func (s *Service) DisconnectAccount(ctx context.Context, id int64) error {
	return s.withAccount(ctx, id, func(ctx context.Context, c *rosClient, _ *Server, acc *VPNAccount) error {
		if acc.Type == "wireguard" {
			return errInvalid("WireGuard tidak punya sesi aktif untuk diputus; nonaktifkan akun untuk memblokirnya")
		}
		return dropSessions(ctx, c, acc.Username)
	})
}

func (s *Service) ResetAccountPassword(ctx context.Context, id int64, password string) error {
	if password == "" {
		var err error
		if password, err = RandomPassword(20); err != nil {
			return err
		}
	}
	return s.withAccount(ctx, id, func(ctx context.Context, c *rosClient, _ *Server, acc *VPNAccount) error {
		if acc.Type == "wireguard" {
			return errInvalid("Akun WireGuard memakai keypair, bukan password")
		}
		routerID, err := mustFindRouterID(ctx, c, acc)
		if err != nil {
			return err
		}
		enc, err := s.Box.Encrypt(password)
		if err != nil {
			return err
		}
		if err := c.Set(ctx, pathSecret, routerID, map[string]string{"password": password}); err != nil {
			return routerErr(err)
		}
		if err := s.Store.SetAccountPassword(ctx, id, enc); err != nil {
			return err
		}
		return dropSessions(ctx, c, acc.Username)
	})
}

func (s *Service) removeFromRouter(ctx context.Context, c *rosClient, _ *Server, acc *VPNAccount) error {
	routerID, err := findRouterID(ctx, c, acc)
	if err != nil {
		return err
	}
	if routerID != "" {
		path := pathSecret
		if acc.Type == "wireguard" {
			path = pathPeers
		}
		if err := c.Remove(ctx, path, routerID); err != nil {
			return routerErr(err)
		}
	}
	if acc.Type != "wireguard" {
		return dropSessions(ctx, c, acc.Username)
	}
	return nil
}

func (s *Service) DeleteAccount(ctx context.Context, id int64, force bool) error {
	n, err := s.Store.CountForwardsForAccount(ctx, id)
	if err != nil {
		return err
	}
	if n > 0 {
		return errConflict(fmt.Sprintf("Akun ini masih dipakai %d port forwarding. Hapus port forwarding-nya dulu.", n))
	}
	err = s.withAccount(ctx, id, func(ctx context.Context, c *rosClient, srv *Server, acc *VPNAccount) error {
		return s.removeFromRouter(ctx, c, srv, acc)
	})
	if err != nil {
		var te *Error
		if !force || !errors.As(err, &te) || te.Status != 502 {
			return err
		}
		slog.Warn("hapus paksa akun tunnel: item mungkin tertinggal di CHR", "account", id, "err", err)
	}
	return s.Store.DeleteAccount(ctx, id)
}

// ---- Live status & Connection Info ----

type LiveState struct {
	Online        bool   `json:"online"`
	Missing       bool   `json:"missing"`
	Uptime        string `json:"uptime,omitempty"`
	Address       string `json:"address,omitempty"`
	CallerID      string `json:"caller_id,omitempty"`
	LastHandshake string `json:"last_handshake,omitempty"`
	Rx            string `json:"rx,omitempty"`
	Tx            string `json:"tx,omitempty"`
}

type LiveResult struct {
	Accounts map[int64]LiveState `json:"accounts"`
	Errors   map[int64]string    `json:"errors"`
}

func (s *Service) Live(ctx context.Context, tenantID *int64) (*LiveResult, error) {
	servers, err := s.Store.ListServers(ctx, false)
	if err != nil {
		return nil, err
	}
	accounts, err := s.Store.ListAccounts(ctx, tenantID, nil)
	if err != nil {
		return nil, err
	}
	byServer := map[int64][]VPNAccount{}
	for _, a := range accounts {
		byServer[a.ServerID] = append(byServer[a.ServerID], a)
	}
	res := &LiveResult{Accounts: map[int64]LiveState{}, Errors: map[int64]string{}}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := range servers {
		srv := &servers[i]
		srvAccs := byServer[srv.ID]
		if len(srvAccs) == 0 {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, routerTimeout)
			defer cancel()
			states, err := s.serverLive(cctx, srv, srvAccs)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				res.Errors[srv.ID] = err.Error()
				return
			}
			for id, st := range states {
				res.Accounts[id] = st
			}
		}()
	}
	wg.Wait()
	return res, nil
}

func (s *Service) serverLive(ctx context.Context, srv *Server, accounts []VPNAccount) (map[int64]LiveState, error) {
	c, err := s.Connect(ctx, srv)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	byName := map[string]rosRow{}
	active, err := c.Print(ctx, pathActive, nil)
	if err != nil {
		return nil, routerErr(err)
	}
	for _, r := range active {
		byName[r["name"]] = r
	}
	secretRows, err := c.Print(ctx, pathSecret, nil)
	if err != nil {
		return nil, routerErr(err)
	}
	secrets := map[string]bool{}
	for _, r := range secretRows {
		secrets[r["name"]] = true
	}
	peers := map[string]rosRow{}
	if srv.WGInterface != "" {
		rows, err := c.Print(ctx, pathPeers, nil)
		if err != nil {
			return nil, routerErr(err)
		}
		for _, r := range rows {
			peers[r["public-key"]] = r
		}
	}

	out := make(map[int64]LiveState, len(accounts))
	for _, acc := range accounts {
		var st LiveState
		if acc.Type == "wireguard" {
			if peer, ok := peers[acc.WGPublicKey]; ok {
				st = wgState(peer)
			} else {
				st.Missing = true
			}
		} else if !secrets[acc.Username] {
			st.Missing = true
		} else if a, ok := byName[acc.Username]; ok {
			st = LiveState{Online: true, Uptime: a["uptime"], Address: a["address"], CallerID: a["caller-id"]}
		}
		out[acc.ID] = st
	}
	return out, nil
}

func wgState(peer rosRow) LiveState {
	st := LiveState{
		LastHandshake: peer["last-handshake"], CallerID: peer["current-endpoint-address"],
		Rx: peer["rx"], Tx: peer["tx"],
	}
	if d, err := parseROSDuration(peer["last-handshake"]); err == nil && d < wgOnlineWindow && !peer.Bool("disabled") {
		st.Online = true
	}
	return st
}

type ConnectionInfo struct {
	Type           string `json:"type"`
	ServerAddress  string `json:"server_address"`
	LocalAddress   string `json:"local_address"`
	TunnelIP       string `json:"tunnel_ip"`
	Username       string `json:"username,omitempty"`
	Password       string `json:"password,omitempty"`
	WGPrivateKey   string `json:"wg_private_key,omitempty"`
	WGPublicKey    string `json:"wg_public_key,omitempty"`
	WGServerPubKey string `json:"wg_server_public_key,omitempty"`
	WGServerPort   string `json:"wg_server_port,omitempty"`
	WGConf         string `json:"wg_conf,omitempty"`
	MikroTikScript string `json:"mikrotik_script"`
}

func (s *Service) ConnectionInfo(ctx context.Context, acc *VPNAccount, radiusHost string) (*ConnectionInfo, error) {
	srv, err := s.Store.GetServer(ctx, acc.ServerID)
	if err != nil {
		return nil, err
	}
	info := &ConnectionInfo{
		Type:          acc.Type,
		ServerAddress: srv.PublicAddress,
		LocalAddress:  srv.LocalAddress,
		TunnelIP:      acc.TunnelIP,
		Username:      acc.Username,
	}

	if acc.Type == "wireguard" {
		priv, err := s.Box.Decrypt(acc.WGPrivateKeyEnc)
		if err != nil {
			return nil, err
		}
		info.WGPrivateKey = priv
		info.WGPublicKey = acc.WGPublicKey
		if c, err := s.Connect(ctx, srv); err == nil {
			defer c.Close()
			if rows, err := c.Print(ctx, pathWG, map[string]string{"name": srv.WGInterface}); err == nil && len(rows) > 0 {
				info.WGServerPubKey = rows[0]["public-key"]
				info.WGServerPort = rows[0]["listen-port"]
			}
		}
		port := info.WGServerPort
		if port == "" {
			port = "13231"
		}
		info.WGConf = fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = %s/32\n\n[Peer]\nPublicKey = %s\nEndpoint = %s:%s\nAllowedIPs = %s/32\nPersistentKeepalive = 25\n",
			priv, acc.TunnelIP, info.WGServerPubKey, srv.PublicAddress, port, srv.LocalAddress)
		info.MikroTikScript = fmt.Sprintf(
			"/interface wireguard add name=wg-onebit private-key=%q\n"+
				"/ip address add address=%s/32 network=%s interface=wg-onebit\n"+
				"/interface wireguard peers add interface=wg-onebit public-key=%q endpoint-address=%s endpoint-port=%s allowed-address=%s/32 persistent-keepalive=25s\n",
			priv, acc.TunnelIP, srv.LocalAddress, info.WGServerPubKey, srv.PublicAddress, port, srv.LocalAddress,
		)
	} else {
		pass, err := s.Box.Decrypt(acc.PasswordEnc)
		if err != nil {
			return nil, err
		}
		info.Password = pass
		ifaceName := fmt.Sprintf("onebit-%s", acc.Type)
		switch acc.Type {
		case "l2tp":
			info.MikroTikScript = fmt.Sprintf("/interface l2tp-client add name=%s connect-to=%s user=%q password=%q disabled=no\n", ifaceName, srv.PublicAddress, acc.Username, pass)
		case "sstp":
			info.MikroTikScript = fmt.Sprintf("/interface sstp-client add name=%s connect-to=%s user=%q password=%q disabled=no\n", ifaceName, srv.PublicAddress, acc.Username, pass)
		case "ovpn":
			info.MikroTikScript = fmt.Sprintf("/interface ovpn-client add name=%s connect-to=%s user=%q password=%q disabled=no\n", ifaceName, srv.PublicAddress, acc.Username, pass)
		case "pptp":
			info.MikroTikScript = fmt.Sprintf("/interface pptp-client add name=%s connect-to=%s user=%q password=%q disabled=no\n", ifaceName, srv.PublicAddress, acc.Username, pass)
		}
	}

	if radiusHost != "" {
		info.MikroTikScript += fmt.Sprintf("\n# Tambahkan RADIUS Client (ganti <RADIUS_SECRET> dengan secret NAS):\n/radius add service=ppp,hotspot address=%s secret=\"<RADIUS_SECRET>\" src-address=%s\n/ppp aaa set use-radius=yes accounting=yes\n", radiusHost, acc.TunnelIP)
	}
	return info, nil
}

// ---- Port Forwards ----

type ForwardInput struct {
	TenantID     int64  `json:"-"`
	VPNAccountID int64  `json:"vpn_account_id"`
	Name         string `json:"name"`
	Protocol     string `json:"protocol"`
	TargetPort   int    `json:"target_port"`
}

func forwardComment(id int64) string { return forwardCommentPrefix + strconv.FormatInt(id, 10) }

func tunnelInterface(f *PortForward) string {
	if f.VPNType == "wireguard" {
		return f.WGInterface
	}
	return "<" + f.VPNType + "-" + f.VPNUsername + ">"
}

func hairpinRule(f *PortForward) map[string]string {
	return map[string]string{
		"chain":         "srcnat",
		"out-interface": tunnelInterface(f),
		"protocol":      f.Protocol,
		"dst-address":   f.TunnelIP,
		"dst-port":      strconv.Itoa(f.TargetPort),
		"action":        "masquerade",
		"disabled":      strconv.FormatBool(f.Disabled),
		"comment":       forwardComment(f.ID),
	}
}

func forwardDestination(ctx context.Context, srv *Server) (string, error) {
	notIPv4 := errConflict("Alamat publik server " + srv.Name + " harus berupa IPv4 atau domain yang mengarah ke IPv4")
	if ip, err := netip.ParseAddr(srv.PublicAddress); err == nil {
		if !ip.Is4() {
			return "", notIPv4
		}
		return ip.String(), nil
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", srv.PublicAddress)
	if err != nil || len(ips) == 0 {
		return "", notIPv4
	}
	return ips[0].Unmap().String(), nil
}

func allocateForwardPort(start, end int, dbPorts []int, rules []rosRow) (int, error) {
	used := map[int]bool{}
	for _, p := range dbPorts {
		used[p] = true
	}
	for _, r := range rules {
		if p, err := strconv.Atoi(r["dst-port"]); err == nil {
			used[p] = true
		}
	}
	for p := start; p <= end; p++ {
		if !used[p] {
			return p, nil
		}
	}
	return 0, errConflict("Rentang port forwarding sudah penuh")
}

func (s *Service) CreateForward(ctx context.Context, in ForwardInput) (*PortForward, error) {
	ctx, cancel := detached(ctx)
	defer cancel()
	in.Name = strings.TrimSpace(in.Name)
	if !forwardNameRe.MatchString(in.Name) {
		return nil, errInvalid("Nama hanya boleh huruf, angka, spasi, dan . _ - (maksimal 64 karakter)")
	}
	if in.TargetPort < 1 || in.TargetPort > 65535 {
		return nil, errInvalid("Port tujuan harus antara 1 dan 65535")
	}
	if in.Protocol != "tcp" && in.Protocol != "udp" {
		return nil, errInvalid("Protokol harus TCP atau UDP")
	}
	acc, err := s.Store.GetAccount(ctx, in.VPNAccountID)
	if err != nil {
		return nil, err
	}
	if acc.TenantID != in.TenantID {
		return nil, errNotFound("Akun VPN tidak ditemukan")
	}
	srv, err := s.Store.GetServer(ctx, acc.ServerID)
	if err != nil {
		return nil, err
	}
	if srv.ForwardStart == 0 || srv.ForwardEnd < srv.ForwardStart {
		return nil, errConflict("Server " + srv.Name + " tidak menyediakan rentang port forwarding")
	}
	dst, err := forwardDestination(ctx, srv)
	if err != nil {
		return nil, err
	}
	c, err := s.Connect(ctx, srv)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	tx, err := s.Store.BeginAccountTx(ctx, srv.ID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))

	dbPorts, err := tx.UsedForwardPorts(ctx, srv.ID)
	if err != nil {
		return nil, err
	}
	rules, err := c.Print(ctx, pathNAT, map[string]string{"chain": "dstnat"})
	if err != nil {
		return nil, routerErr(err)
	}
	port, err := allocateForwardPort(srv.ForwardStart, srv.ForwardEnd, dbPorts, rules)
	if err != nil {
		return nil, err
	}
	f := &PortForward{
		TenantID: in.TenantID, VPNAccountID: acc.ID, ServerID: srv.ID, Name: in.Name,
		Protocol: in.Protocol, PublicPort: port, TargetPort: in.TargetPort,
		TunnelIP: acc.TunnelIP, VPNType: acc.Type, VPNUsername: acc.Username, WGInterface: srv.WGInterface,
	}
	f.ID, err = tx.InsertForward(ctx, f)
	if err != nil {
		return nil, err
	}
	routerID, err := c.Add(ctx, pathNAT, map[string]string{
		"chain":        "dstnat",
		"dst-address":  dst,
		"protocol":     in.Protocol,
		"dst-port":     strconv.Itoa(port),
		"action":       "dst-nat",
		"to-addresses": acc.TunnelIP,
		"to-ports":     strconv.Itoa(in.TargetPort),
		"comment":      forwardComment(f.ID),
	})
	if err != nil {
		return nil, routerErr(err)
	}
	added := []string{routerID}
	undo := func() {
		for _, id := range added {
			_ = c.Remove(context.WithoutCancel(ctx), pathNAT, id)
		}
	}
	hairpinID, err := c.Add(ctx, pathNAT, hairpinRule(f))
	if err != nil {
		undo()
		return nil, routerErr(err)
	}
	added = append(added, hairpinID)
	if err := tx.Commit(ctx); err != nil {
		undo()
		return nil, err
	}
	return s.Store.GetForward(ctx, f.ID)
}

func (s *Service) SetForwardDisabled(ctx context.Context, id int64, disabled bool) error {
	ctx, cancel := detached(ctx)
	defer cancel()
	f, err := s.Store.GetForward(ctx, id)
	if err != nil {
		return err
	}
	srv, err := s.Store.GetServer(ctx, f.ServerID)
	if err != nil {
		return err
	}
	c, err := s.Connect(ctx, srv)
	if err != nil {
		return err
	}
	defer c.Close()

	rows, err := c.Print(ctx, pathNAT, map[string]string{"comment": forwardComment(f.ID)})
	if err != nil {
		return routerErr(err)
	}
	for _, r := range rows {
		if err := c.Set(ctx, pathNAT, r[".id"], map[string]string{"disabled": strconv.FormatBool(disabled)}); err != nil {
			return routerErr(err)
		}
	}
	return s.Store.SetForwardDisabled(ctx, id, disabled)
}

func (s *Service) DeleteForward(ctx context.Context, id int64, force bool) error {
	ctx, cancel := detached(ctx)
	defer cancel()
	f, err := s.Store.GetForward(ctx, id)
	if err != nil {
		return err
	}
	srv, err := s.Store.GetServer(ctx, f.ServerID)
	if err != nil {
		return err
	}
	c, err := s.Connect(ctx, srv)
	if err == nil {
		defer c.Close()
		rows, pErr := c.Print(ctx, pathNAT, map[string]string{"comment": forwardComment(f.ID)})
		if pErr == nil {
			for _, r := range rows {
				_ = c.Remove(ctx, pathNAT, r[".id"])
			}
		} else if !force {
			return routerErr(pErr)
		}
	} else if !force {
		return err
	}
	return s.Store.DeleteForward(ctx, id)
}
