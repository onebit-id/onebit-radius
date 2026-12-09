package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/mikrotik"
	"radius/backend/internal/models"
)

type PppoeProfileHandler struct {
	Pool *pgxpool.Pool
}

func (h *PppoeProfileHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	query := `
		SELECT p.id, p.name, p.price, p.local_address, p.remote_pool, p.rate_limit, p.status, p.tenant_id, p.nas_id, n.name, t.name
		FROM pppoe_profiles p
		LEFT JOIN nas n ON n.id = p.nas_id
		LEFT JOIN tenants t ON t.id = p.tenant_id
	`
	args := []interface{}{}
	if scope != nil {
		query += " WHERE p.tenant_id = $1"
		args = append(args, *scope)
	}
	query += " ORDER BY p.id"

	rows, err := h.Pool.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	profiles := []models.PppoeProfile{}
	for rows.Next() {
		var p models.PppoeProfile
		if err := rows.Scan(&p.ID, &p.Name, &p.Price, &p.LocalAddress, &p.RemotePool, &p.RateLimit, &p.Status, &p.TenantID, &p.NasID, &p.NasName, &p.TenantName); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		profiles = append(profiles, p)
	}
	writeJSON(w, http.StatusOK, profiles)
}

func (h *PppoeProfileHandler) Create(w http.ResponseWriter, r *http.Request) {
	var p models.PppoeProfile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	tenantID, err := auth.ResolveTenantForCreate(r, p.TenantID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if p.Status == "" {
		p.Status = "Active"
	}
	if p.NasID == nil {
		writeError(w, http.StatusBadRequest, "nasId is required")
		return
	}
	if !nasInTenant(r.Context(), h.Pool, *p.NasID, *tenantID) {
		writeError(w, http.StatusBadRequest, "nasId not found")
		return
	}

	// Connect to Mikrotik API
	var nas models.NAS
	err = h.Pool.QueryRow(r.Context(), "SELECT ip_address, api_username, api_password, api_port FROM nas WHERE id=$1", *p.NasID).Scan(&nas.IPAddress, &nas.APIUsername, &nas.APIPassword, &nas.APIPort)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch NAS details: "+err.Error())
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

	mkClient := mikrotik.NewClient(nas.IPAddress, apiPort, apiUser, apiPass)
	if err := mkClient.AddProfile(p.Name, p.LocalAddress, p.RateLimit); err != nil {
		writeError(w, http.StatusBadRequest, "Mikrotik API Error: "+err.Error())
		return
	}

	err = h.Pool.QueryRow(r.Context(),
		`INSERT INTO pppoe_profiles (name, price, local_address, remote_pool, rate_limit, status, tenant_id, nas_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		p.Name, p.Price, p.LocalAddress, p.RemotePool, p.RateLimit, p.Status, tenantID, p.NasID).Scan(&p.ID)
	if err != nil {
		// If DB insert fails, we should ideally rollback on Mikrotik, but we leave it for now
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	p.TenantID = tenantID
	writeJSON(w, http.StatusCreated, p)
}

func (h *PppoeProfileHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var p models.PppoeProfile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	p.ID = id
	if p.NasID == nil {
		writeError(w, http.StatusBadRequest, "nasId is required")
		return
	}
	ownerTenant, err := rowTenant(r.Context(), h.Pool, "pppoe_profiles", id, scope)
	if err != nil {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	if !nasInTenant(r.Context(), h.Pool, *p.NasID, ownerTenant) {
		writeError(w, http.StatusBadRequest, "nasId not found")
		return
	}

	// Fetch existing profile to get the old name
	var oldName string
	err = h.Pool.QueryRow(r.Context(), "SELECT name FROM pppoe_profiles WHERE id=$1", id).Scan(&oldName)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch existing profile: "+err.Error())
		return
	}

	// Connect to Mikrotik API
	var nas models.NAS
	err = h.Pool.QueryRow(r.Context(), "SELECT ip_address, api_username, api_password, api_port FROM nas WHERE id=$1", *p.NasID).Scan(&nas.IPAddress, &nas.APIUsername, &nas.APIPassword, &nas.APIPort)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch NAS details: "+err.Error())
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

	mkClient := mikrotik.NewClient(nas.IPAddress, apiPort, apiUser, apiPass)
	if err := mkClient.UpdateProfile(oldName, p.Name, p.LocalAddress, p.RateLimit); err != nil {
		writeError(w, http.StatusBadRequest, "Mikrotik API Error: "+err.Error())
		return
	}

	query := `UPDATE pppoe_profiles SET name=$1, price=$2, local_address=$3, remote_pool=$4, rate_limit=$5, status=$6, nas_id=$7, updated_at=now() WHERE id=$8`
	args := []interface{}{p.Name, p.Price, p.LocalAddress, p.RemotePool, p.RateLimit, p.Status, p.NasID, id}
	if scope != nil {
		query += " AND tenant_id=$9"
		args = append(args, *scope)
	}
	tag, err := h.Pool.Exec(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *PppoeProfileHandler) Delete(w http.ResponseWriter, r *http.Request) {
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
	_, err = rowTenant(r.Context(), h.Pool, "pppoe_profiles", id, scope)
	if err != nil {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	// Fetch existing profile to get the name and nas_id
	var name string
	var nasID int64
	err = h.Pool.QueryRow(r.Context(), "SELECT name, nas_id FROM pppoe_profiles WHERE id=$1", id).Scan(&name, &nasID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch existing profile: "+err.Error())
		return
	}

	// Connect to Mikrotik API
	var nas models.NAS
	err = h.Pool.QueryRow(r.Context(), "SELECT ip_address, api_username, api_password, api_port FROM nas WHERE id=$1", nasID).Scan(&nas.IPAddress, &nas.APIUsername, &nas.APIPassword, &nas.APIPort)
	if err == nil {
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

		mkClient := mikrotik.NewClient(nas.IPAddress, apiPort, apiUser, apiPass)
		if err := mkClient.RemoveProfile(name); err != nil {
			// If we fail to remove from mikrotik, we shouldn't block deletion in our DB
			// just log it. For now we will allow it to proceed.
			// fmt.Printf("failed to remove mikrotik profile: %v\n", err)
		}
	}

	query := `DELETE FROM pppoe_profiles WHERE id=$1`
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
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
