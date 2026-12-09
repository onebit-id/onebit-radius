package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"radius/backend/internal/auth"
	"radius/backend/internal/secret"
	"radius/backend/internal/store"
)

const defaultLongOffline = 60 * time.Hour

type OLTHandler struct {
	Store *store.Store
	Box   *secret.Box
}

func (h *OLTHandler) authorizeOLT(w http.ResponseWriter, r *http.Request) (store.OLT, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id OLT tidak valid")
		return store.OLT{}, false
	}
	o, err := h.Store.GetOLT(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "OLT tidak ditemukan")
		return store.OLT{}, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return store.OLT{}, false
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return store.OLT{}, false
	}
	if scope != nil && o.TenantID != *scope {
		writeError(w, http.StatusForbidden, "forbidden")
		return store.OLT{}, false
	}
	return o, true
}

type oltJSON struct {
	ID            int64      `json:"id"`
	TenantID      int64      `json:"tenant_id"`
	Name          string     `json:"name"`
	Vendor        string     `json:"vendor"`
	IP            string     `json:"ip"`
	TelnetPort    int        `json:"telnet_port"`
	Username      string     `json:"username"`
	HasSNMP       bool       `json:"has_snmp"`
	POPID         *int64     `json:"pop_id"`
	LastPolledAt  *time.Time `json:"last_polled_at"`
	LastPollError *string    `json:"last_poll_error"`
	PollingSince  *time.Time `json:"polling_since"`
	NextPollAt    *time.Time `json:"next_poll_at"`
	OnlineCount   int        `json:"online_count"`
	OfflineCount  int        `json:"offline_count"`
	UnknownCount  int        `json:"unknown_count"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func toOLTJSON(o store.OLT) oltJSON {
	return oltJSON{
		ID: o.ID, TenantID: o.TenantID, Name: o.Name, Vendor: o.Vendor, IP: o.IP,
		TelnetPort: o.TelnetPort, Username: o.Username, HasSNMP: len(o.SNMPCommunityEnc) > 0,
		POPID: o.POPID, LastPolledAt: o.LastPolledAt, LastPollError: o.LastPollError,
		PollingSince: o.PollingSince, NextPollAt: o.NextPollAt,
		OnlineCount: o.OnlineCount, OfflineCount: o.OfflineCount, UnknownCount: o.UnknownCount,
		CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt,
	}
}

func (h *OLTHandler) ListOLTs(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	list, err := h.Store.ListOLTsByTenant(r.Context(), scope)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]oltJSON, 0, len(list))
	for _, o := range list {
		out = append(out, toOLTJSON(o))
	}
	writeJSON(w, http.StatusOK, out)
}

type oltPayload struct {
	TenantID      *int64 `json:"tenant_id"`
	Name          string `json:"name"`
	Vendor        string `json:"vendor"`
	IP            string `json:"ip"`
	TelnetPort    int    `json:"telnet_port"`
	Username      string `json:"username"`
	Password      string `json:"password"`
	SNMPCommunity string `json:"snmp_community"`
	POPID         *int64 `json:"pop_id"`
}

func (h *OLTHandler) CreateOLT(w http.ResponseWriter, r *http.Request) {
	var in oltPayload
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	tenantID, err := auth.ResolveTenantForCreate(r, in.TenantID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.IP) == "" || strings.TrimSpace(in.Username) == "" || in.Password == "" {
		writeError(w, http.StatusBadRequest, "Nama, IP, username, dan password OLT wajib diisi")
		return
	}
	if in.Vendor == "" {
		in.Vendor = "raisecom"
	}
	if in.TelnetPort <= 0 {
		in.TelnetPort = 23
	}
	pwEnc, err := h.Box.Seal(in.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var snmpEnc []byte
	if strings.TrimSpace(in.SNMPCommunity) != "" {
		snmpEnc, err = h.Box.Seal(strings.TrimSpace(in.SNMPCommunity))
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	id, err := h.Store.CreateOLT(r.Context(), store.OLTInput{
		TenantID: *tenantID, Name: strings.TrimSpace(in.Name), Vendor: in.Vendor,
		IP: strings.TrimSpace(in.IP), TelnetPort: in.TelnetPort,
		Username: strings.TrimSpace(in.Username), PasswordEnc: pwEnc,
		SNMPCommunityEnc: snmpEnc, POPID: in.POPID,
	})
	if errors.Is(err, store.ErrDuplicate) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = h.Store.RequestPoll(r.Context(), id)
	o, err := h.Store.GetOLT(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, toOLTJSON(o))
}

func (h *OLTHandler) UpdateOLT(w http.ResponseWriter, r *http.Request) {
	existing, ok := h.authorizeOLT(w, r)
	if !ok {
		return
	}
	var in oltPayload
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if in.TelnetPort <= 0 {
		in.TelnetPort = 23
	}
	var pwEnc []byte
	if in.Password != "" {
		var err error
		pwEnc, err = h.Box.Seal(in.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	var snmpEnc []byte
	if strings.TrimSpace(in.SNMPCommunity) != "" {
		var err error
		snmpEnc, err = h.Box.Seal(strings.TrimSpace(in.SNMPCommunity))
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	err := h.Store.UpdateOLT(r.Context(), existing.ID, store.OLTInput{
		TenantID: existing.TenantID, Name: strings.TrimSpace(in.Name), Vendor: in.Vendor,
		IP: strings.TrimSpace(in.IP), TelnetPort: in.TelnetPort,
		Username: strings.TrimSpace(in.Username), PasswordEnc: pwEnc,
		SNMPCommunityEnc: snmpEnc, POPID: in.POPID,
	})
	if errors.Is(err, store.ErrDuplicate) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	o, err := h.Store.GetOLT(r.Context(), existing.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toOLTJSON(o))
}

func (h *OLTHandler) DeleteOLT(w http.ResponseWriter, r *http.Request) {
	existing, ok := h.authorizeOLT(w, r)
	if !ok {
		return
	}
	if err := h.Store.DeleteOLT(r.Context(), existing.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *OLTHandler) PollNow(w http.ResponseWriter, r *http.Request) {
	existing, ok := h.authorizeOLT(w, r)
	if !ok {
		return
	}
	if err := h.Store.RequestPoll(r.Context(), existing.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued"})
}

// ---- ONUs ----

func (h *OLTHandler) tenantOLTIDs(r *http.Request) (map[int64]bool, error) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		return nil, err
	}
	if scope == nil {
		return nil, nil
	}
	olts, err := h.Store.ListOLTsByTenant(r.Context(), scope)
	if err != nil {
		return nil, err
	}
	m := make(map[int64]bool, len(olts))
	for _, o := range olts {
		m[o.ID] = true
	}
	return m, nil
}

func (h *OLTHandler) ListONUs(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	qp := r.URL.Query()
	var oltID int64
	if s := qp.Get("olt_id"); s != "" {
		oltID, _ = strconv.ParseInt(s, 10, 64)
	}
	if scope != nil {
		if oltID > 0 {
			o, err := h.Store.GetOLT(r.Context(), oltID)
			if err != nil || o.TenantID != *scope {
				writeJSON(w, http.StatusOK, store.ONUPage{Items: []store.ONUView{}})
				return
			}
		} else {
			olts, err := h.Store.ListOLTsByTenant(r.Context(), scope)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if len(olts) == 0 {
				writeJSON(w, http.StatusOK, store.ONUPage{Items: []store.ONUView{}})
				return
			}
			if len(olts) == 1 {
				oltID = olts[0].ID
			}
		}
	}
	page, _ := strconv.Atoi(qp.Get("page"))
	if page <= 0 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(qp.Get("page_size"))
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 50
	}
	q := store.ONUQuery{
		OLTID:    oltID,
		Status:   qp.Get("status"),
		Long:     qp.Get("long") == "true",
		Search:   qp.Get("search"),
		Sort:     qp.Get("sort"),
		Desc:     qp.Get("desc") == "true",
		Offset:   (page - 1) * pageSize,
		Limit:    pageSize,
	}
	res, err := h.Store.QueryONUs(r.Context(), q, defaultLongOffline)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if scope != nil && oltID == 0 {
		allowed, err := h.tenantOLTIDs(r)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		filtered := make([]store.ONUView, 0, len(res.Items))
		for _, it := range res.Items {
			if allowed[it.OLTID] {
				filtered = append(filtered, it)
			}
		}
		res.Items = filtered
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *OLTHandler) ONUTransceiverHistory(w http.ResponseWriter, r *http.Request) {
	o, ok := h.authorizeOLT(w, r)
	if !ok {
		return
	}
	port := r.URL.Query().Get("pon_port")
	onuID, err := strconv.Atoi(r.URL.Query().Get("onu_id"))
	if port == "" || err != nil {
		writeError(w, http.StatusBadRequest, "pon_port dan onu_id wajib diisi")
		return
	}
	since := time.Now().Add(-7 * 24 * time.Hour)
	list, err := h.Store.ListONUTransceiverHistory(r.Context(), o.ID, port, onuID, since, 200)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// ---- Illegal ONUs & Activation ----

func (h *OLTHandler) ListIllegalONUs(w http.ResponseWriter, r *http.Request) {
	allowed, err := h.tenantOLTIDs(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	list, err := h.Store.ListIllegalONUs(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if allowed == nil {
		writeJSON(w, http.StatusOK, list)
		return
	}
	out := make([]store.IllegalONUView, 0)
	for _, it := range list {
		if allowed[it.OLTID] {
			out = append(out, it)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *OLTHandler) ListProfiles(w http.ResponseWriter, r *http.Request) {
	o, ok := h.authorizeOLT(w, r)
	if !ok {
		return
	}
	profiles, err := h.Store.ListOLTProfiles(r.Context(), o.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	state, _ := h.Store.ProfileSyncState(r.Context(), o.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"profiles": profiles,
		"state":    state,
	})
}

func (h *OLTHandler) SyncProfiles(w http.ResponseWriter, r *http.Request) {
	o, ok := h.authorizeOLT(w, r)
	if !ok {
		return
	}
	if err := h.Store.RequestProfileSync(r.Context(), o.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued"})
}

func (h *OLTHandler) QueueActivation(w http.ResponseWriter, r *http.Request) {
	o, ok := h.authorizeOLT(w, r)
	if !ok {
		return
	}
	var body struct {
		PONPort        string `json:"pon_port"`
		Serial         string `json:"serial"`
		ONUID          int    `json:"onu_id"`
		LineProfile    int    `json:"line_profile"`
		ServiceProfile int    `json:"service_profile"`
		Description    string `json:"description"`
		PPPoEUsername  string `json:"pppoe_username"`
		PPPoEPassword  string `json:"pppoe_password"`
		PPPoEIPHost    int    `json:"pppoe_iphost"`
		SetPPPoEMode   *bool  `json:"set_pppoe_mode"`
		SaveConfig     bool   `json:"save_config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if body.PONPort == "" || body.Serial == "" || body.LineProfile <= 0 || body.ServiceProfile <= 0 {
		writeError(w, http.StatusBadRequest, "pon_port, serial, line_profile, dan service_profile wajib diisi")
		return
	}
	var pwEnc []byte
	if body.PPPoEPassword != "" {
		var err error
		pwEnc, err = h.Box.Seal(body.PPPoEPassword)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	setMode := true
	if body.SetPPPoEMode != nil {
		setMode = *body.SetPPPoEMode
	}
	if body.PPPoEIPHost <= 0 {
		body.PPPoEIPHost = 1
	}
	claims, _ := auth.ClaimsFromContext(r.Context())
	reqBy := "admin"
	if claims != nil {
		reqBy = strconv.FormatInt(claims.UserID, 10)
	}
	id, err := h.Store.QueueActivation(r.Context(), store.Activation{
		OLTID: &o.ID, OLTName: o.Name, PONPort: body.PONPort, Serial: body.Serial,
		ONUID: body.ONUID, LineProfile: body.LineProfile, ServiceProfile: body.ServiceProfile,
		Description: body.Description, PPPoEUsername: body.PPPoEUsername,
		PPPoEPasswordEnc: pwEnc, PPPoEIPHost: body.PPPoEIPHost, SetPPPoEMode: setMode,
		SaveConfig: body.SaveConfig, RequestedBy: reqBy,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"id": id, "status": "pending"})
}

func (h *OLTHandler) ListActivations(w http.ResponseWriter, r *http.Request) {
	allowed, err := h.tenantOLTIDs(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	list, err := h.Store.ListActivations(r.Context(), 50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if allowed == nil {
		writeJSON(w, http.StatusOK, list)
		return
	}
	out := make([]store.Activation, 0)
	for _, a := range list {
		if a.OLTID != nil && allowed[*a.OLTID] {
			out = append(out, a)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// ---- Cleanup ----

func (h *OLTHandler) ListCleanupCandidates(w http.ResponseWriter, r *http.Request) {
	allowed, err := h.tenantOLTIDs(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days <= 0 {
		days = 20
	}
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	list, err := h.Store.ListCleanupCandidates(r.Context(), defaultLongOffline, cutoff, false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if allowed == nil {
		writeJSON(w, http.StatusOK, list)
		return
	}
	out := make([]store.ONUView, 0)
	for _, it := range list {
		if allowed[it.OLTID] {
			out = append(out, it)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *OLTHandler) StartCleanupJob(w http.ResponseWriter, r *http.Request) {
	allowed, err := h.tenantOLTIDs(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	var body struct {
		Items []store.ONUKey `json:"items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Items) == 0 {
		writeError(w, http.StatusBadRequest, "items wajib diisi")
		return
	}
	for _, it := range body.Items {
		if allowed != nil && !allowed[it.OLTID] {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
	}
	onus, err := h.Store.ONUsByKey(r.Context(), body.Items, defaultLongOffline)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(onus) == 0 {
		writeError(w, http.StatusBadRequest, "ONU tidak ditemukan")
		return
	}
	var randBytes [8]byte
	_, _ = rand.Read(randBytes[:])
	jobID := "cleanup-" + hex.EncodeToString(randBytes[:])
	claims, _ := auth.ClaimsFromContext(r.Context())
	startedBy := "admin"
	if claims != nil {
		startedBy = strconv.FormatInt(claims.UserID, 10)
	}
	items := make([]store.CleanupJobItemRecord, 0, len(onus))
	for _, u := range onus {
		items = append(items, store.CleanupJobItemRecord{
			JobID: jobID, OLTID: u.OLTID, PONPort: u.PONPort, ONUID: u.ONUID,
			Serial: u.Serial, OLTName: u.OLTName, Description: u.Description,
			DeviceType: u.DeviceType, Status: "pending",
		})
	}
	job := store.CleanupJobRecord{
		ID: jobID, StartedBy: startedBy, StartedAt: time.Now(), Status: "running", Total: len(items),
	}
	if err := h.Store.CreateCleanupJob(r.Context(), job, items); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (h *OLTHandler) LatestCleanupJob(w http.ResponseWriter, r *http.Request) {
	job, err := h.Store.GetLatestCleanupJob(r.Context(), true)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (h *OLTHandler) ListCleanupLogs(w http.ResponseWriter, r *http.Request) {
	allowed, err := h.tenantOLTIDs(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	logs, err := h.Store.ListCleanupLogs(r.Context(), 200)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if allowed == nil {
		writeJSON(w, http.StatusOK, logs)
		return
	}
	out := make([]store.CleanupLogRecord, 0)
	for _, l := range logs {
		if l.OLTID != nil && allowed[*l.OLTID] {
			out = append(out, l)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// ---- SNMP ----

func (h *OLTHandler) ListSNMP(w http.ResponseWriter, r *http.Request) {
	allowed, err := h.tenantOLTIDs(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	list, err := h.Store.ListSNMPSummaries(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if allowed == nil {
		writeJSON(w, http.StatusOK, list)
		return
	}
	out := make([]store.SNMPSummary, 0)
	for _, s := range list {
		if allowed[s.OLTID] {
			out = append(out, s)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *OLTHandler) ListSNMPInterfaces(w http.ResponseWriter, r *http.Request) {
	o, ok := h.authorizeOLT(w, r)
	if !ok {
		return
	}
	list, err := h.Store.ListSNMPInterfaces(r.Context(), o.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// ---- Templates ----

func (h *OLTHandler) ListTemplates(w http.ResponseWriter, r *http.Request) {
	list, err := h.Store.ListOLTTemplates(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *OLTHandler) CreateTemplate(w http.ResponseWriter, r *http.Request) {
	var t store.OLTTemplate
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	created, err := h.Store.CreateOLTTemplate(r.Context(), t)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *OLTHandler) UpdateTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id tidak valid")
		return
	}
	var t store.OLTTemplate
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	updated, err := h.Store.UpdateOLTTemplate(r.Context(), id, t)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *OLTHandler) DeleteTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id tidak valid")
		return
	}
	if err := h.Store.DeleteOLTTemplate(r.Context(), id); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---- Hierarchy (Region / City / POP) ----

func (h *OLTHandler) GetHierarchy(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	tree, err := h.Store.HierarchyByTenant(r.Context(), scope)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tree)
}

func parseHierarchyLevel(s string) (store.Level, bool) {
	switch s {
	case "regions":
		return store.LevelRegion, true
	case "cities":
		return store.LevelCity, true
	case "pops":
		return store.LevelPOP, true
	default:
		return store.Level{}, false
	}
}

func (h *OLTHandler) CreateHierarchyNode(w http.ResponseWriter, r *http.Request) {
	lvl, ok := parseHierarchyLevel(chi.URLParam(r, "level"))
	if !ok {
		writeError(w, http.StatusBadRequest, "level tidak valid")
		return
	}
	var body struct {
		TenantID *int64   `json:"tenant_id"`
		ParentID int64    `json:"parent_id"`
		Name     string   `json:"name"`
		Lat      *float64 `json:"lat"`
		Lng      *float64 `json:"lng"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		writeError(w, http.StatusBadRequest, "name wajib diisi")
		return
	}
	var id int64
	var err error
	if !lvl.HasParent() {
		tid, tErr := auth.ResolveTenantForCreate(r, body.TenantID)
		if tErr != nil {
			writeError(w, http.StatusBadRequest, tErr.Error())
			return
		}
		id, err = h.Store.CreateRegion(r.Context(), *tid, strings.TrimSpace(body.Name))
	} else {
		parentLvl := store.LevelRegion
		if lvl == store.LevelPOP {
			parentLvl = store.LevelCity
		}
		tid, tErr := h.Store.NodeTenantID(r.Context(), parentLvl, body.ParentID)
		if tErr != nil {
			writeError(w, http.StatusNotFound, "parent tidak ditemukan")
			return
		}
		scope, _ := auth.ResolveTenantScope(r)
		if scope != nil && tid != *scope {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		id, err = h.Store.CreateNode(r.Context(), lvl, body.ParentID, strings.TrimSpace(body.Name))
		if err == nil && (lvl == store.LevelPOP || lvl == store.LevelCity) && (body.Lat != nil || body.Lng != nil) {
			_ = h.Store.UpdateNodeCoords(r.Context(), lvl, id, body.Lat, body.Lng)
		}
	}
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "name": strings.TrimSpace(body.Name), "lat": body.Lat, "lng": body.Lng})
}

func (h *OLTHandler) UpdateHierarchyNodeCoords(w http.ResponseWriter, r *http.Request) {
	lvl, ok := parseHierarchyLevel(chi.URLParam(r, "level"))
	if !ok || (lvl != store.LevelPOP && lvl != store.LevelCity) {
		writeError(w, http.StatusBadRequest, "level harus pops atau cities")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id tidak valid")
		return
	}
	tid, err := h.Store.NodeTenantID(r.Context(), lvl, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "node tidak ditemukan")
		return
	}
	scope, _ := auth.ResolveTenantScope(r)
	if scope != nil && tid != *scope {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	var body struct {
		Lat *float64 `json:"lat"`
		Lng *float64 `json:"lng"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := h.Store.UpdateNodeCoords(r.Context(), lvl, id, body.Lat, body.Lng); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "lat": body.Lat, "lng": body.Lng})
}

func (h *OLTHandler) DeleteHierarchyNode(w http.ResponseWriter, r *http.Request) {
	lvl, ok := parseHierarchyLevel(chi.URLParam(r, "level"))
	if !ok {
		writeError(w, http.StatusBadRequest, "level tidak valid")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id tidak valid")
		return
	}
	tid, err := h.Store.NodeTenantID(r.Context(), lvl, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "node tidak ditemukan")
		return
	}
	scope, _ := auth.ResolveTenantScope(r)
	if scope != nil && tid != *scope {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	if err := h.Store.DeleteNode(r.Context(), lvl, id); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
