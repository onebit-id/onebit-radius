package httpapi

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/tunnel"
)

type TunnelHandler struct {
	Pool *pgxpool.Pool
	Svc  *tunnel.Service
}

func writeTunnelErr(w http.ResponseWriter, err error) {
	var te *tunnel.Error
	if errors.As(err, &te) {
		writeError(w, te.Status, te.Message)
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

// ---- Servers (CHR) ----

func (h *TunnelHandler) ListServers(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	onlyPublic := claims == nil || claims.Role != "superadmin"
	list, err := h.Svc.Store.ListServers(r.Context(), onlyPublic)
	if err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *TunnelHandler) ServerStatus(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id tidak valid")
		return
	}
	srv, err := h.Svc.Store.GetServer(r.Context(), id)
	if err != nil {
		writeTunnelErr(w, err)
		return
	}
	st, err := h.Svc.ServerStatus(r.Context(), srv)
	if err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

type serverPayload struct {
	Name           string   `json:"name"`
	Host           string   `json:"host"`
	APIPort        int      `json:"api_port"`
	APITLS         bool     `json:"api_tls"`
	TLSSkipVerify  bool     `json:"tls_skip_verify"`
	Username       string   `json:"username"`
	Password       string   `json:"password"`
	PublicAddress  string   `json:"public_address"`
	VPNPool        string   `json:"vpn_pool"`
	LocalAddress   string   `json:"local_address"`
	DefaultProfile string   `json:"default_profile"`
	WGInterface    string   `json:"wg_interface"`
	Location       string   `json:"location"`
	PublicEnabled  bool     `json:"public_enabled"`
	SellTypes      []string `json:"sell_types"`
	ForwardStart   int      `json:"forward_start"`
	ForwardEnd     int      `json:"forward_end"`
	Notes          string   `json:"notes"`
}

func (h *TunnelHandler) CreateServer(w http.ResponseWriter, r *http.Request) {
	var in serverPayload
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Host) == "" || strings.TrimSpace(in.Username) == "" || in.Password == "" {
		writeError(w, http.StatusBadRequest, "Nama, host, username, dan password CHR wajib diisi")
		return
	}
	if err := tunnel.ValidatePool(in.VPNPool, in.LocalAddress); err != nil {
		writeTunnelErr(w, err)
		return
	}
	if in.APIPort <= 0 {
		if in.APITLS {
			in.APIPort = 8729
		} else {
			in.APIPort = 8728
		}
	}
	if in.DefaultProfile == "" {
		in.DefaultProfile = "default"
	}
	if len(in.SellTypes) == 0 {
		in.SellTypes = []string{"l2tp", "sstp", "ovpn", "wireguard", "pptp"}
	}
	if in.PublicAddress == "" {
		in.PublicAddress = in.Host
	}
	enc, err := h.Svc.Box.Encrypt(in.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv := &tunnel.Server{
		Name: strings.TrimSpace(in.Name), Host: strings.TrimSpace(in.Host), APIPort: in.APIPort,
		APITLS: in.APITLS, TLSSkipVerify: in.TLSSkipVerify, Username: strings.TrimSpace(in.Username),
		PasswordEnc: enc, PublicAddress: strings.TrimSpace(in.PublicAddress), VPNPool: strings.TrimSpace(in.VPNPool),
		LocalAddress: strings.TrimSpace(in.LocalAddress), DefaultProfile: strings.TrimSpace(in.DefaultProfile),
		WGInterface: strings.TrimSpace(in.WGInterface), Location: strings.TrimSpace(in.Location),
		PublicEnabled: in.PublicEnabled, SellTypes: in.SellTypes,
		ForwardStart: in.ForwardStart, ForwardEnd: in.ForwardEnd, Notes: in.Notes,
	}
	id, err := h.Svc.Store.CreateServer(r.Context(), srv)
	if err != nil {
		writeTunnelErr(w, err)
		return
	}
	created, err := h.Svc.Store.GetServer(r.Context(), id)
	if err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *TunnelHandler) UpdateServer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id tidak valid")
		return
	}
	existing, err := h.Svc.Store.GetServer(r.Context(), id)
	if err != nil {
		writeTunnelErr(w, err)
		return
	}
	var in serverPayload
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := tunnel.ValidatePool(in.VPNPool, in.LocalAddress); err != nil {
		writeTunnelErr(w, err)
		return
	}
	enc := existing.PasswordEnc
	if in.Password != "" {
		enc, err = h.Svc.Box.Encrypt(in.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if len(in.SellTypes) == 0 {
		in.SellTypes = existing.SellTypes
	}
	if in.DefaultProfile == "" {
		in.DefaultProfile = "default"
	}
	srv := &tunnel.Server{
		ID: id, Name: strings.TrimSpace(in.Name), Host: strings.TrimSpace(in.Host), APIPort: in.APIPort,
		APITLS: in.APITLS, TLSSkipVerify: in.TLSSkipVerify, Username: strings.TrimSpace(in.Username),
		PasswordEnc: enc, PublicAddress: strings.TrimSpace(in.PublicAddress), VPNPool: strings.TrimSpace(in.VPNPool),
		LocalAddress: strings.TrimSpace(in.LocalAddress), DefaultProfile: strings.TrimSpace(in.DefaultProfile),
		WGInterface: strings.TrimSpace(in.WGInterface), Location: strings.TrimSpace(in.Location),
		PublicEnabled: in.PublicEnabled, SellTypes: in.SellTypes,
		ForwardStart: in.ForwardStart, ForwardEnd: in.ForwardEnd, Notes: in.Notes,
	}
	if err := h.Svc.Store.UpdateServer(r.Context(), srv); err != nil {
		writeTunnelErr(w, err)
		return
	}
	updated, err := h.Svc.Store.GetServer(r.Context(), id)
	if err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *TunnelHandler) DeleteServer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id tidak valid")
		return
	}
	if err := h.Svc.Store.DeleteServer(r.Context(), id); err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---- VPN Accounts ----

func (h *TunnelHandler) ListAccounts(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	var serverID *int64
	if q := r.URL.Query().Get("server_id"); q != "" {
		if sid, err := strconv.ParseInt(q, 10, 64); err == nil && sid > 0 {
			serverID = &sid
		}
	}
	list, err := h.Svc.Store.ListAccounts(r.Context(), scope, serverID)
	if err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *TunnelHandler) LiveAccounts(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	res, err := h.Svc.Live(r.Context(), scope)
	if err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *TunnelHandler) CreateAccount(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TenantID *int64 `json:"tenant_id"`
		tunnel.CreateAccountInput
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	tenantID, err := auth.ResolveTenantForCreate(r, body.TenantID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	body.CreateAccountInput.TenantID = *tenantID
	acc, err := h.Svc.CreateAccount(r.Context(), body.CreateAccountInput)
	if err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, acc)
}

func (h *TunnelHandler) authorizeAccount(w http.ResponseWriter, r *http.Request) (*tunnel.VPNAccount, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id tidak valid")
		return nil, false
	}
	acc, err := h.Svc.Store.GetAccount(r.Context(), id)
	if err != nil {
		writeTunnelErr(w, err)
		return nil, false
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return nil, false
	}
	if scope != nil && acc.TenantID != *scope {
		writeError(w, http.StatusForbidden, "forbidden")
		return nil, false
	}
	return acc, true
}

func (h *TunnelHandler) ConnectAccount(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.authorizeAccount(w, r)
	if !ok {
		return
	}
	host := r.Host
	if hPart, _, err := net.SplitHostPort(host); err == nil {
		host = hPart
	}
	info, err := h.Svc.ConnectionInfo(r.Context(), acc, host)
	if err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (h *TunnelHandler) ToggleAccount(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.authorizeAccount(w, r)
	if !ok {
		return
	}
	var body struct {
		Disabled bool `json:"disabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := h.Svc.SetAccountDisabled(r.Context(), acc.ID, body.Disabled); err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *TunnelHandler) DisconnectAccount(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.authorizeAccount(w, r)
	if !ok {
		return
	}
	if err := h.Svc.DisconnectAccount(r.Context(), acc.ID); err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *TunnelHandler) ResetAccountPassword(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.authorizeAccount(w, r)
	if !ok {
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := h.Svc.ResetAccountPassword(r.Context(), acc.ID, body.Password); err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *TunnelHandler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.authorizeAccount(w, r)
	if !ok {
		return
	}
	force := r.URL.Query().Get("force") == "true"
	if err := h.Svc.DeleteAccount(r.Context(), acc.ID, force); err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// RegisterAsNAS creates a NAS entry in onebit-radius using the VPN tunnel IP and links it.
func (h *TunnelHandler) RegisterAsNAS(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.authorizeAccount(w, r)
	if !ok {
		return
	}
	if acc.NASID != nil {
		writeError(w, http.StatusConflict, "Tunnel ini sudah terdaftar sebagai NAS")
		return
	}
	var body struct {
		Name        string `json:"name"`
		Secret      string `json:"secret"`
		APIUsername string `json:"api_username"`
		APIPassword string `json:"api_password"`
		APIPort     int    `json:"api_port"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = acc.Customer
	}
	radSecret := strings.TrimSpace(body.Secret)
	if radSecret == "" {
		var err error
		radSecret, err = tunnel.RandomPassword(16)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	apiPort := body.APIPort
	if apiPort <= 0 {
		apiPort = 8728
	}
	var nasID int64
	err := h.Pool.QueryRow(r.Context(), `
		INSERT INTO nas (name, ip_address, type, secret, status, enabled, tenant_id, api_username, api_password, api_port)
		VALUES ($1, $2, 'Mikrotik', $3, 'Offline', true, $4, $5, $6, $7)
		RETURNING id`,
		name, acc.TunnelIP, radSecret, acc.TenantID, body.APIUsername, body.APIPassword, apiPort,
	).Scan(&nasID)
	if err != nil {
		writeError(w, http.StatusConflict, "Gagal membuat NAS: "+err.Error())
		return
	}
	if err := h.Svc.Store.LinkAccountNAS(r.Context(), acc.ID, &nasID); err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"nas_id":     nasID,
		"name":       name,
		"ip_address": acc.TunnelIP,
		"secret":     radSecret,
	})
}

// ---- Port Forwards ----

func (h *TunnelHandler) ListForwards(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	var accountID *int64
	if q := r.URL.Query().Get("vpn_account_id"); q != "" {
		if aid, err := strconv.ParseInt(q, 10, 64); err == nil && aid > 0 {
			accountID = &aid
		}
	}
	list, err := h.Svc.Store.ListForwards(r.Context(), scope, accountID)
	if err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *TunnelHandler) CreateForward(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TenantID *int64 `json:"tenant_id"`
		tunnel.ForwardInput
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	tenantID, err := auth.ResolveTenantForCreate(r, body.TenantID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	body.ForwardInput.TenantID = *tenantID
	f, err := h.Svc.CreateForward(r.Context(), body.ForwardInput)
	if err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, f)
}

func (h *TunnelHandler) authorizeForward(w http.ResponseWriter, r *http.Request) (*tunnel.PortForward, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id tidak valid")
		return nil, false
	}
	f, err := h.Svc.Store.GetForward(r.Context(), id)
	if err != nil {
		writeTunnelErr(w, err)
		return nil, false
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return nil, false
	}
	if scope != nil && f.TenantID != *scope {
		writeError(w, http.StatusForbidden, "forbidden")
		return nil, false
	}
	return f, true
}

func (h *TunnelHandler) ToggleForward(w http.ResponseWriter, r *http.Request) {
	f, ok := h.authorizeForward(w, r)
	if !ok {
		return
	}
	var body struct {
		Disabled bool `json:"disabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := h.Svc.SetForwardDisabled(r.Context(), f.ID, body.Disabled); err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *TunnelHandler) DeleteForward(w http.ResponseWriter, r *http.Request) {
	f, ok := h.authorizeForward(w, r)
	if !ok {
		return
	}
	force := r.URL.Query().Get("force") == "true"
	if err := h.Svc.DeleteForward(r.Context(), f.ID, force); err != nil {
		writeTunnelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
