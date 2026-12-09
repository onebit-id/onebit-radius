package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/genieacs"
)

type ACSHandler struct {
	Pool   *pgxpool.Pool
	Client *genieacs.Client
}

func writeACSErr(w http.ResponseWriter, err error) {
	var unavail *genieacs.Unavailable
	if errors.As(err, &unavail) {
		writeError(w, http.StatusServiceUnavailable, unavail.Error())
		return
	}
	var ge *genieacs.Error
	if errors.As(err, &ge) {
		status := ge.Status
		if status < 400 || status >= 600 {
			status = http.StatusBadGateway
		}
		writeError(w, status, ge.Error())
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

// tenantOwnershipSets returns the sets of device IDs, serials, and PPPoE usernames owned by tenantID.
func (h *ACSHandler) tenantOwnershipSets(ctx context.Context, tenantID int64) (devIDs, serials, pppoes map[string]bool, err error) {
	devIDs = map[string]bool{}
	serials = map[string]bool{}
	pppoes = map[string]bool{}

	rows, err := h.Pool.Query(ctx, `SELECT device_id, serial FROM acs_device_tenants WHERE tenant_id = $1`, tenantID)
	if err != nil {
		return nil, nil, nil, err
	}
	for rows.Next() {
		var did, sn string
		if err := rows.Scan(&did, &sn); err == nil {
			devIDs[did] = true
			if sn != "" {
				serials[strings.ToUpper(sn)] = true
			}
		}
	}
	rows.Close()

	rows, err = h.Pool.Query(ctx, `
		SELECT DISTINCT u.serial, u.pppoe_username
		FROM onus u
		JOIN olts o ON o.id = u.olt_id
		WHERE o.tenant_id = $1`, tenantID)
	if err != nil {
		return nil, nil, nil, err
	}
	for rows.Next() {
		var sn, ppp string
		if err := rows.Scan(&sn, &ppp); err == nil {
			if sn != "" {
				serials[strings.ToUpper(sn)] = true
			}
			if ppp != "" {
				pppoes[ppp] = true
			}
		}
	}
	rows.Close()

	// PPPoE usernames are only unique per tenant, so a username another tenant
	// also uses cannot prove ownership of a device.
	rows, err = h.Pool.Query(ctx, `
		SELECT p.username FROM pppoe_users p
		WHERE p.tenant_id = $1
		  AND NOT EXISTS (SELECT 1 FROM pppoe_users q WHERE q.username = p.username AND q.tenant_id <> $1)`, tenantID)
	if err != nil {
		return nil, nil, nil, err
	}
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err == nil && u != "" {
			pppoes[u] = true
		}
	}
	rows.Close()
	return devIDs, serials, pppoes, nil
}

// otherTenantTag reports whether the device is tagged as claimed by a tenant other than tenantID.
func otherTenantTag(tags []string, tenantID int64) bool {
	own := fmt.Sprintf("tenant:%d", tenantID)
	for _, t := range tags {
		if strings.HasPrefix(t, "tenant:") && t != own {
			return true
		}
	}
	return false
}

func deviceBelongsToTenant(s genieacs.Summary, tenantID int64, devIDs, serials, pppoes map[string]bool) bool {
	if devIDs[s.ID] {
		return true
	}
	// A device claimed by another tenant is never matched by serial or PPPoE.
	if otherTenantTag(s.Tags, tenantID) {
		return false
	}
	if s.Serial != "" && serials[strings.ToUpper(s.Serial)] {
		return true
	}
	if s.PPPoEUsername != "" && pppoes[s.PPPoEUsername] {
		return true
	}
	tag := fmt.Sprintf("tenant:%d", tenantID)
	for _, t := range s.Tags {
		if t == tag {
			return true
		}
	}
	return false
}

func (h *ACSHandler) Status(w http.ResponseWriter, r *http.Request) {
	ver, err := h.Client.Version(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"available": false,
			"error":     err.Error(),
		})
		return
	}
	missing, _ := h.Client.MissingDefaults(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"available":        true,
		"version":          ver,
		"missing_defaults": missing,
	})
}

func (h *ACSHandler) SetupDefaults(w http.ResponseWriter, r *http.Request) {
	installed, err := h.Client.InstallDefaults(r.Context())
	if err != nil {
		writeACSErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"installed": installed})
}

func (h *ACSHandler) ListDevices(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	qText := strings.TrimSpace(r.URL.Query().Get("search"))
	opts := genieacs.ListOptions{
		Projection: genieacs.ListProjection,
		Limit:      200,
	}
	if qText != "" {
		opts.Query = genieacs.SearchQuery(qText)
	}
	docs, total, err := h.Client.List(r.Context(), "devices", opts)
	if err != nil {
		writeACSErr(w, err)
		return
	}

	var devIDs, serials, pppoes map[string]bool
	if scope != nil {
		devIDs, serials, pppoes, err = h.tenantOwnershipSets(r.Context(), *scope)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	now := time.Now()
	items := make([]genieacs.Summary, 0, len(docs))
	for _, doc := range docs {
		s := genieacs.Summarize(doc, now)
		if scope != nil && !deviceBelongsToTenant(s, *scope, devIDs, serials, pppoes) {
			continue
		}
		items = append(items, s)
	}
	if scope != nil {
		total = len(items)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": total,
	})
}

func (h *ACSHandler) authorizeDevice(w http.ResponseWriter, r *http.Request) (string, map[string]any, genieacs.Summary, bool) {
	id, err := url.PathUnescape(chi.URLParam(r, "id"))
	if err != nil || id == "" {
		writeError(w, http.StatusBadRequest, "device id tidak valid")
		return "", nil, genieacs.Summary{}, false
	}
	doc, err := h.Client.Device(r.Context(), id)
	if err != nil {
		writeACSErr(w, err)
		return "", nil, genieacs.Summary{}, false
	}
	s := genieacs.Summarize(doc, time.Now())
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return "", nil, genieacs.Summary{}, false
	}
	if scope != nil {
		devIDs, serials, pppoes, err := h.tenantOwnershipSets(r.Context(), *scope)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return "", nil, genieacs.Summary{}, false
		}
		if !deviceBelongsToTenant(s, *scope, devIDs, serials, pppoes) {
			writeError(w, http.StatusForbidden, "forbidden")
			return "", nil, genieacs.Summary{}, false
		}
	}
	return id, doc, s, true
}

func (h *ACSHandler) GetDevice(w http.ResponseWriter, r *http.Request) {
	id, doc, s, ok := h.authorizeDevice(w, r)
	if !ok {
		return
	}
	tasks, _, _ := h.Client.List(r.Context(), "tasks", genieacs.ListOptions{
		Query: map[string]any{"device": id},
		Limit: 50,
	})
	faults, _, _ := h.Client.List(r.Context(), "faults", genieacs.ListOptions{
		Query: map[string]any{"device": id},
		Limit: 50,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"summary": s,
		"params":  genieacs.Flatten(doc),
		"tasks":   tasks,
		"faults":  faults,
	})
}

func (h *ACSHandler) ClaimDevice(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TenantID *int64 `json:"tenant_id"`
		DeviceID string `json:"device_id"`
		Serial   string `json:"serial"`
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
	devID := strings.TrimSpace(body.DeviceID)
	serial := strings.TrimSpace(body.Serial)
	if devID == "" && serial == "" {
		writeError(w, http.StatusBadRequest, "device_id atau serial wajib diisi")
		return
	}
	claims, _ := auth.ClaimsFromContext(r.Context())
	isSuperadmin := claims != nil && claims.Role == "superadmin"

	var dev genieacs.Summary
	if devID != "" {
		doc, err := h.Client.Device(r.Context(), devID)
		if err != nil {
			writeACSErr(w, err)
			return
		}
		if doc == nil {
			writeError(w, http.StatusNotFound, "Perangkat tidak ditemukan di ACS")
			return
		}
		dev = genieacs.Summarize(doc, time.Now())
	}
	if devID == "" && serial != "" {
		docs, _, err := h.Client.List(r.Context(), "devices", genieacs.ListOptions{
			Query:      genieacs.SearchQuery(serial),
			Projection: genieacs.ListProjection,
			Limit:      5,
		})
		if err != nil {
			writeACSErr(w, err)
			return
		}
		for _, doc := range docs {
			s := genieacs.Summarize(doc, time.Now())
			if strings.EqualFold(s.Serial, serial) {
				devID = s.ID
				dev = s
				break
			}
		}
		if devID == "" {
			writeError(w, http.StatusNotFound, "Perangkat dengan serial tersebut belum melakukan inform ke ACS")
			return
		}
	}
	// Only superadmin may move a device that another tenant already owns.
	if !isSuperadmin && otherTenantTag(dev.Tags, *tenantID) {
		writeError(w, http.StatusConflict, "Perangkat sudah diklaim tenant lain")
		return
	}
	claimedBy := "admin"
	if claims != nil {
		claimedBy = strconv.FormatInt(claims.UserID, 10)
	}
	if serial == "" {
		serial = dev.Serial
	}
	tag, err := h.Pool.Exec(r.Context(), `
		INSERT INTO acs_device_tenants (device_id, tenant_id, serial, claimed_by)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (device_id) DO UPDATE SET tenant_id = EXCLUDED.tenant_id, serial = EXCLUDED.serial
		WHERE acs_device_tenants.tenant_id = EXCLUDED.tenant_id OR $5`,
		devID, *tenantID, serial, claimedBy, isSuperadmin,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusConflict, "Perangkat sudah diklaim tenant lain")
		return
	}
	if isSuperadmin {
		// Drop tags of any previous owner so they lose access.
		for _, t := range dev.Tags {
			if strings.HasPrefix(t, "tenant:") && t != fmt.Sprintf("tenant:%d", *tenantID) {
				_ = h.Client.RemoveTag(r.Context(), devID, t)
			}
		}
	}
	_ = h.Client.AddTag(r.Context(), devID, fmt.Sprintf("tenant:%d", *tenantID))
	writeJSON(w, http.StatusOK, map[string]any{"device_id": devID, "tenant_id": *tenantID})
}

func (h *ACSHandler) PushDeviceAction(w http.ResponseWriter, r *http.Request) {
	id, _, s, ok := h.authorizeDevice(w, r)
	if !ok {
		return
	}
	var body struct {
		Action   string  `json:"action"` // reboot, factory_reset, refresh, wifi, pppoe, set_param
		SSID     string  `json:"ssid"`
		Password string  `json:"password"`
		Username string  `json:"username"`
		Param    string  `json:"param"`
		Value    any     `json:"value"`
		WLANIdx  int     `json:"wlan_index"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	var task genieacs.Task
	switch body.Action {
	case "reboot":
		task = genieacs.Task{"name": "reboot"}
	case "factory_reset":
		task = genieacs.Task{"name": "factoryReset"}
	case "refresh":
		task = genieacs.Task{"name": "refreshObject", "objectName": ""}
	case "wifi":
		var pv [][]any
		idx := body.WLANIdx
		if idx <= 0 {
			idx = 1
		}
		if idx-1 < len(s.WLANs) {
			w := s.WLANs[idx-1]
			if body.SSID != "" && w.SSIDPath != "" {
				pv = append(pv, []any{w.SSIDPath, body.SSID, "xsd:string"})
			}
			if body.Password != "" && w.PasswordPath != "" {
				pv = append(pv, []any{w.PasswordPath, body.Password, "xsd:string"})
			}
		} else if s.DataModel == "TR-181" {
			if body.SSID != "" {
				pv = append(pv, []any{fmt.Sprintf("Device.WiFi.SSID.%d.SSID", idx), body.SSID, "xsd:string"})
			}
			if body.Password != "" {
				pv = append(pv, []any{fmt.Sprintf("Device.WiFi.AccessPoint.%d.Security.KeyPassphrase", idx), body.Password, "xsd:string"})
			}
		} else {
			if body.SSID != "" {
				pv = append(pv, []any{fmt.Sprintf("InternetGatewayDevice.LANDevice.1.WLANConfiguration.%d.SSID", idx), body.SSID, "xsd:string"})
			}
			if body.Password != "" {
				pv = append(pv, []any{fmt.Sprintf("InternetGatewayDevice.LANDevice.1.WLANConfiguration.%d.PreSharedKey.1.KeyPassphrase", idx), body.Password, "xsd:string"})
			}
		}
		if len(pv) == 0 {
			writeError(w, http.StatusBadRequest, "ssid atau password wajib diisi")
			return
		}
		task = genieacs.Task{"name": "setParameterValues", "parameterValues": pv}
	case "pppoe":
		if body.Username == "" && body.Password == "" {
			writeError(w, http.StatusBadRequest, "username atau password PPPoE wajib diisi")
			return
		}
		var pv [][]any
		if len(s.PPPoE) > 0 {
			p := s.PPPoE[0]
			if body.Username != "" && p.UsernamePath != "" {
				pv = append(pv, []any{p.UsernamePath, body.Username, "xsd:string"})
			}
			if body.Password != "" && p.PasswordPath != "" {
				pv = append(pv, []any{p.PasswordPath, body.Password, "xsd:string"})
			}
		} else {
			base := "InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1.WANPPPConnection.1"
			if s.DataModel == "TR-181" {
				base = "Device.PPP.Interface.1"
			}
			if body.Username != "" {
				pv = append(pv, []any{base + ".Username", body.Username, "xsd:string"})
			}
			if body.Password != "" {
				pv = append(pv, []any{base + ".Password", body.Password, "xsd:string"})
			}
		}
		task = genieacs.Task{"name": "setParameterValues", "parameterValues": pv}
	case "set_param":
		if body.Param == "" {
			writeError(w, http.StatusBadRequest, "param wajib diisi")
			return
		}
		task = genieacs.Task{"name": "setParameterValues", "parameterValues": [][]any{{body.Param, body.Value, "xsd:string"}}}
	default:
		writeError(w, http.StatusBadRequest, "action tidak dikenal")
		return
	}

	res, err := h.Client.PushTask(r.Context(), id, task)
	if err != nil {
		writeACSErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *ACSHandler) DeleteDevice(w http.ResponseWriter, r *http.Request) {
	id, _, _, ok := h.authorizeDevice(w, r)
	if !ok {
		return
	}
	if err := h.Client.DeleteDevice(r.Context(), id); err != nil {
		writeACSErr(w, err)
		return
	}
	_, _ = h.Pool.Exec(r.Context(), `DELETE FROM acs_device_tenants WHERE device_id = $1`, id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *ACSHandler) AddTag(w http.ResponseWriter, r *http.Request) {
	id, _, _, ok := h.authorizeDevice(w, r)
	if !ok {
		return
	}
	var body struct {
		Tag string `json:"tag"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Tag) == "" {
		writeError(w, http.StatusBadRequest, "tag wajib diisi")
		return
	}
	if err := h.Client.AddTag(r.Context(), id, strings.TrimSpace(body.Tag)); err != nil {
		writeACSErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *ACSHandler) RemoveTag(w http.ResponseWriter, r *http.Request) {
	id, _, _, ok := h.authorizeDevice(w, r)
	if !ok {
		return
	}
	tag := chi.URLParam(r, "tag")
	if err := h.Client.RemoveTag(r.Context(), id, tag); err != nil {
		writeACSErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *ACSHandler) filterFaultsForTenant(ctx context.Context, faults []map[string]any, tenantID int64) ([]map[string]any, error) {
	devIDs, serials, pppoes, err := h.tenantOwnershipSets(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var needLookup []string
	for _, f := range faults {
		did, _ := f["device"].(string)
		if did == "" || devIDs[did] || seen[did] {
			continue
		}
		seen[did] = true
		needLookup = append(needLookup, did)
	}
	allowed := map[string]bool{}
	for did := range devIDs {
		allowed[did] = true
	}
	if len(needLookup) > 0 {
		docs, _, err := h.Client.List(ctx, "devices", genieacs.ListOptions{
			Query:      map[string]any{"_id": map[string]any{"$in": needLookup}},
			Projection: genieacs.ListProjection,
			Limit:      len(needLookup),
		})
		if err != nil {
			return nil, err
		}
		now := time.Now()
		for _, doc := range docs {
			s := genieacs.Summarize(doc, now)
			if deviceBelongsToTenant(s, tenantID, devIDs, serials, pppoes) {
				allowed[s.ID] = true
			}
		}
	}
	out := make([]map[string]any, 0, len(faults))
	for _, f := range faults {
		if did, _ := f["device"].(string); allowed[did] {
			out = append(out, f)
		}
	}
	return out, nil
}

func (h *ACSHandler) ListFaults(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	faults, _, err := h.Client.List(r.Context(), "faults", genieacs.ListOptions{Limit: 100})
	if err != nil {
		writeACSErr(w, err)
		return
	}
	if scope != nil {
		faults, err = h.filterFaultsForTenant(r.Context(), faults, *scope)
		if err != nil {
			writeACSErr(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, faults)
}

func (h *ACSHandler) DeleteFault(w http.ResponseWriter, r *http.Request) {
	id, err := url.PathUnescape(chi.URLParam(r, "id"))
	if err != nil || id == "" {
		writeError(w, http.StatusBadRequest, "fault id tidak valid")
		return
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	if scope != nil {
		faults, _, err := h.Client.List(r.Context(), "faults", genieacs.ListOptions{
			Query: map[string]any{"_id": id},
			Limit: 1,
		})
		if err != nil {
			writeACSErr(w, err)
			return
		}
		if len(faults) == 0 {
			writeError(w, http.StatusNotFound, "fault tidak ditemukan")
			return
		}
		allowed, err := h.filterFaultsForTenant(r.Context(), faults, *scope)
		if err != nil {
			writeACSErr(w, err)
			return
		}
		if len(allowed) == 0 {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
	}
	if err := h.Client.DeleteFault(r.Context(), id); err != nil {
		writeACSErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *ACSHandler) ListConfig(w http.ResponseWriter, r *http.Request) {
	presets, _, err := h.Client.List(r.Context(), "presets", genieacs.ListOptions{Limit: 100})
	if err != nil {
		writeACSErr(w, err)
		return
	}
	provisions, _, err := h.Client.List(r.Context(), "provisions", genieacs.ListOptions{Limit: 100})
	if err != nil {
		writeACSErr(w, err)
		return
	}
	vparams, _, err := h.Client.List(r.Context(), "virtualParameters", genieacs.ListOptions{Limit: 100})
	if err != nil {
		writeACSErr(w, err)
		return
	}
	files, _, err := h.Client.List(r.Context(), "files", genieacs.ListOptions{Limit: 100})
	if err != nil {
		writeACSErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"presets":            presets,
		"provisions":         provisions,
		"virtual_parameters": vparams,
		"files":              files,
	})
}
