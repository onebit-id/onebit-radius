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

type HotspotProfileHandler struct {
	Pool *pgxpool.Pool
}

func (h *HotspotProfileHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	query := `
		SELECT p.id, p.name, p.price, p.rate_limit, p.status, p.tenant_id, p.nas_id, n.name,
		       COALESCE(p.validity_seconds, 86400), COALESCE(p.shared_users, 1), COALESCE(p.quota_bytes, 0),
		       t.name
		FROM hotspot_profiles p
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

	profiles := []models.HotspotProfile{}
	for rows.Next() {
		var p models.HotspotProfile
		if err := rows.Scan(&p.ID, &p.Name, &p.Price, &p.RateLimit, &p.Status, &p.TenantID, &p.NasID, &p.NasName, &p.ValiditySeconds, &p.SharedUsers, &p.QuotaBytes, &p.TenantName); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		profiles = append(profiles, p)
	}
	writeJSON(w, http.StatusOK, profiles)
}

func (h *HotspotProfileHandler) Create(w http.ResponseWriter, r *http.Request) {
	var p models.HotspotProfile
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
	if p.ValiditySeconds <= 0 {
		p.ValiditySeconds = 86400
	}
	if p.SharedUsers <= 0 {
		p.SharedUsers = 1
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
	if err := mkClient.AddHotspotProfile(p.Name, p.RateLimit); err != nil {
		// Just log and continue
	}

	err = h.Pool.QueryRow(r.Context(),
		`INSERT INTO hotspot_profiles (name, price, rate_limit, status, tenant_id, nas_id, validity_seconds, shared_users, quota_bytes)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		p.Name, p.Price, p.RateLimit, p.Status, tenantID, p.NasID, p.ValiditySeconds, p.SharedUsers, p.QuotaBytes).Scan(&p.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	p.TenantID = tenantID
	writeJSON(w, http.StatusCreated, p)
}

func (h *HotspotProfileHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var p models.HotspotProfile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	if p.ValiditySeconds <= 0 {
		p.ValiditySeconds = 86400
	}
	if p.SharedUsers <= 0 {
		p.SharedUsers = 1
	}
	ownerTenant, err := rowTenant(r.Context(), h.Pool, "hotspot_profiles", id, scope)
	if err != nil {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	if p.NasID != nil {
		if !nasInTenant(r.Context(), h.Pool, *p.NasID, ownerTenant) {
			writeError(w, http.StatusBadRequest, "nasId not found")
			return
		}
	}

	if p.NasID != nil {
		var oldName string
		err = h.Pool.QueryRow(r.Context(), "SELECT name FROM hotspot_profiles WHERE id=$1", id).Scan(&oldName)
		if err == nil {
			var nas models.NAS
			errNas := h.Pool.QueryRow(r.Context(), "SELECT ip_address, api_username, api_password, api_port FROM nas WHERE id=$1", *p.NasID).Scan(&nas.IPAddress, &nas.APIUsername, &nas.APIPassword, &nas.APIPort)
			if errNas == nil {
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
				_ = mkClient.UpdateHotspotProfile(oldName, p.Name, p.RateLimit)
			}
		}
	}

	query := `
		UPDATE hotspot_profiles
		SET name = $1, price = $2, rate_limit = $3, status = $4, nas_id = $5,
		    validity_seconds = $6, shared_users = $7, quota_bytes = $8, updated_at = now()
		WHERE id = $9
	`
	args := []interface{}{p.Name, p.Price, p.RateLimit, p.Status, p.NasID, p.ValiditySeconds, p.SharedUsers, p.QuotaBytes, id}
	if scope != nil {
		query += " AND tenant_id = $10"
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

	p.ID = id
	writeJSON(w, http.StatusOK, p)
}

func (h *HotspotProfileHandler) Delete(w http.ResponseWriter, r *http.Request) {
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

	_, err = rowTenant(r.Context(), h.Pool, "hotspot_profiles", id, scope)
	if err != nil {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}

	var name string
	var nasID int64
	err = h.Pool.QueryRow(r.Context(), "SELECT name, nas_id FROM hotspot_profiles WHERE id=$1", id).Scan(&name, &nasID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch existing profile: "+err.Error())
		return
	}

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
		if err := mkClient.RemoveHotspotProfile(name); err != nil {
			// ignore
		}
	}

	query := `DELETE FROM hotspot_profiles WHERE id=$1`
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
