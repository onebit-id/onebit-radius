package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/mikrotik"
	"radius/backend/internal/models"
)

type NASHandler struct {
	Pool *pgxpool.Pool
}

func (h *NASHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	claims, _ := auth.ClaimsFromContext(r.Context())
	hideCreds := claims == nil || claims.Role == "viewer"

	query := `SELECT n.id, n.name, n.ip_address, n.type, n.secret, n.status, n.enabled, n.tenant_id, n.api_username, n.api_password, n.api_port, t.name
	          FROM nas n
	          LEFT JOIN tenants t ON t.id = n.tenant_id`
	args := []interface{}{}
	if scope != nil {
		query += " WHERE n.tenant_id = $1"
		args = append(args, *scope)
	}
	query += " ORDER BY n.id"

	rows, err := h.Pool.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	list := []models.NAS{}
	for rows.Next() {
		var n models.NAS
		var enabled bool
		if err := rows.Scan(&n.ID, &n.Name, &n.IPAddress, &n.Type, &n.Secret, &n.Status, &enabled, &n.TenantID, &n.APIUsername, &n.APIPassword, &n.APIPort, &n.TenantName); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		n.Enabled = &enabled
		if hideCreds {
			// Viewers are read-only: never hand them router or RADIUS credentials.
			n.Secret = ""
			n.APIPassword = nil
		}
		list = append(list, n)
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *NASHandler) Create(w http.ResponseWriter, r *http.Request) {
	var n models.NAS
	if err := json.NewDecoder(r.Body).Decode(&n); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	tenantID, err := auth.ResolveTenantForCreate(r, n.TenantID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if n.Type == "" {
		n.Type = "Mikrotik"
	}
	// Status now reflects live reachability (updated by the health-check
	// pinger), so newly created NAS rows start Offline until first probed.
	n.Status = "Offline"
	enabled := n.Enabled == nil || *n.Enabled
	if n.APIPort == nil || *n.APIPort == 0 {
		defaultPort := 8728
		n.APIPort = &defaultPort
	}
	err = h.Pool.QueryRow(r.Context(),
		`INSERT INTO nas (name, ip_address, type, secret, status, enabled, tenant_id, api_username, api_password, api_port)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		n.Name, n.IPAddress, n.Type, n.Secret, n.Status, enabled, tenantID, n.APIUsername, n.APIPassword, n.APIPort).Scan(&n.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	n.Enabled = &enabled
	n.TenantID = tenantID
	writeJSON(w, http.StatusCreated, n)
}

func (h *NASHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var n models.NAS
	if err := json.NewDecoder(r.Body).Decode(&n); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	n.ID = id
	enabled := n.Enabled == nil || *n.Enabled
	// status is intentionally left untouched here - it's owned by the
	// health-check pinger, not by manual edits.
	if n.APIPort == nil || *n.APIPort == 0 {
		defaultPort := 8728
		n.APIPort = &defaultPort
	}
	query := `UPDATE nas SET name=$1, ip_address=$2, type=$3, secret=$4, enabled=$5, api_username=$6, api_password=$7, api_port=$8, updated_at=now() WHERE id=$9`
	args := []interface{}{n.Name, n.IPAddress, n.Type, n.Secret, enabled, n.APIUsername, n.APIPassword, n.APIPort, id}
	if scope != nil {
		query += " AND tenant_id=$10"
		args = append(args, *scope)
	}
	query += " RETURNING status, tenant_id"

	err = h.Pool.QueryRow(r.Context(), query, args...).Scan(&n.Status, &n.TenantID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "nas not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	n.Enabled = &enabled
	writeJSON(w, http.StatusOK, n)
}

func (h *NASHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	query := `DELETE FROM nas WHERE id=$1`
	args := []interface{}{id}
	if scope != nil {
		query += " AND tenant_id=$2"
		args = append(args, *scope)
	}
	tag, err := h.Pool.Exec(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "nas not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *NASHandler) ConfigurePPPoE(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	var req struct {
		RadiusIP  string `json:"radiusIp"`
		Interface string `json:"interface"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.RadiusIP == "" || req.Interface == "" {
		writeError(w, http.StatusBadRequest, "radiusIp and interface are required")
		return
	}

	query := `SELECT ip_address, secret, api_username, api_password, api_port FROM nas WHERE id=$1`
	args := []interface{}{id}
	if scope != nil {
		query += " AND tenant_id=$2"
		args = append(args, *scope)
	}

	var nas models.NAS
	err = h.Pool.QueryRow(r.Context(), query, args...).Scan(&nas.IPAddress, &nas.Secret, &nas.APIUsername, &nas.APIPassword, &nas.APIPort)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "nas not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	apiUser := ""
	if nas.APIUsername != nil {
		apiUser = *nas.APIUsername
	}
	apiPass := ""
	if nas.APIPassword != nil {
		apiPass = *nas.APIPassword
	}
	apiPort := 8728
	if nas.APIPort != nil && *nas.APIPort != 0 {
		apiPort = *nas.APIPort
	}

	importMikrotik := mikrotik.NewClient(nas.IPAddress, apiPort, apiUser, apiPass)
	
	// 1. Configure Radius
	if err := importMikrotik.ConfigureRadius(req.RadiusIP, nas.Secret); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to configure radius: "+err.Error())
		return
	}

	// 2. Enable PPP AAA
	if err := importMikrotik.EnablePPPAAA(); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to enable PPP AAA: "+err.Error())
		return
	}

	// 3. Configure PPPoE Server
	if err := importMikrotik.ConfigurePPPoEServer(req.Interface); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to configure PPPoE server: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "Auto configuration successful"})
}
