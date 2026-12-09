package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/mikrotik"
	"radius/backend/internal/models"
)

type IPPoolHandler struct {
	Pool *pgxpool.Pool
}

func (h *IPPoolHandler) countUsedIPs(ctx context.Context, tenantID *int64, rangeStart, rangeEnd string) int {
	var count int
	query := `
		SELECT COUNT(DISTINCT u.id)
		FROM pppoe_users u
		WHERE (
			  (u.status = 'Online' AND u.framed_ip_address IS NOT NULL AND u.framed_ip_address ~ '^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}$'
			   AND inet(u.framed_ip_address) >= inet($1) AND inet(u.framed_ip_address) <= inet($2))
			  OR
			  (u.ip_address IS NOT NULL AND u.ip_address ~ '^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}$'
			   AND inet(u.ip_address) >= inet($1) AND inet(u.ip_address) <= inet($2))
		  )
	`
	args := []interface{}{rangeStart, rangeEnd}
	if tenantID != nil {
		query += " AND u.tenant_id = $3"
		args = append(args, *tenantID)
	}
	_ = h.Pool.QueryRow(ctx, query, args...).Scan(&count)
	return count
}

func (h *IPPoolHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	query := `
		SELECT p.id, p.name, p.gateway, p.range_start, p.range_end, p.total_ip,
			CASE 
				WHEN p.range_start ~ '^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}$' 
				 AND p.range_end ~ '^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}$' THEN
					(
						SELECT COUNT(DISTINCT u.id)
						FROM pppoe_users u
						WHERE u.tenant_id = p.tenant_id
						  AND (
							  (u.status = 'Online' 
							   AND u.framed_ip_address IS NOT NULL 
							   AND u.framed_ip_address ~ '^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}$'
							   AND inet(u.framed_ip_address) >= inet(p.range_start) 
							   AND inet(u.framed_ip_address) <= inet(p.range_end))
							  OR
							  (u.ip_address IS NOT NULL 
							   AND u.ip_address ~ '^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}$'
							   AND inet(u.ip_address) >= inet(p.range_start) 
							   AND inet(u.ip_address) <= inet(p.range_end))
						  )
					)
				ELSE 0
			END AS used,
			p.tenant_id, p.nas_id, n.name, t.name
		FROM ip_pools p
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

	pools := []models.IPPool{}
	for rows.Next() {
		var p models.IPPool
		if err := rows.Scan(&p.ID, &p.Name, &p.Gateway, &p.RangeStart, &p.RangeEnd, &p.Total, &p.Used, &p.TenantID, &p.NasID, &p.NasName, &p.TenantName); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		pools = append(pools, p)
	}
	writeJSON(w, http.StatusOK, pools)
}

func (h *IPPoolHandler) Create(w http.ResponseWriter, r *http.Request) {
	var p models.IPPool
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	tenantID, err := auth.ResolveTenantForCreate(r, p.TenantID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if p.NasID != nil {
		if !nasInTenant(r.Context(), h.Pool, *p.NasID, *tenantID) {
			writeError(w, http.StatusBadRequest, "nasId not found")
			return
		}
	}

	targetNasID := p.NasID
	if targetNasID == nil {
		var defaultNasID int64
		err := h.Pool.QueryRow(r.Context(), "SELECT id FROM nas WHERE tenant_id=$1 ORDER BY id LIMIT 1", tenantID).Scan(&defaultNasID)
		if err == nil {
			targetNasID = &defaultNasID
		}
	}

	if targetNasID != nil {
		var nas models.NAS
		err := h.Pool.QueryRow(r.Context(), "SELECT ip_address, api_username, api_password, api_port FROM nas WHERE id=$1", *targetNasID).
			Scan(&nas.IPAddress, &nas.APIUsername, &nas.APIPassword, &nas.APIPort)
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

			srcAddress := p.RangeStart
			if p.RangeEnd != "" && p.RangeEnd != p.RangeStart {
				srcAddress = fmt.Sprintf("%s-%s", p.RangeStart, p.RangeEnd)
			}

			mkClient := mikrotik.NewClient(nas.IPAddress, apiPort, apiUser, apiPass)
			if err := mkClient.AddNatRule(p.Name, srcAddress); err != nil {
				writeError(w, http.StatusBadRequest, "Mikrotik API Error: "+err.Error())
				return
			}
			_ = mkClient.AddPool(p.Name, srcAddress)
		}
	}

	p.Used = h.countUsedIPs(r.Context(), tenantID, p.RangeStart, p.RangeEnd)

	err = h.Pool.QueryRow(r.Context(),
		`INSERT INTO ip_pools (name, gateway, range_start, range_end, total_ip, used, tenant_id, nas_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		p.Name, p.Gateway, p.RangeStart, p.RangeEnd, p.Total, p.Used, tenantID, targetNasID).Scan(&p.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	p.TenantID = tenantID
	p.NasID = targetNasID
	writeJSON(w, http.StatusCreated, p)
}

func (h *IPPoolHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var p models.IPPool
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

	var oldName string
	var oldNasID *int64
	var tenantID int64
	err = h.Pool.QueryRow(r.Context(), "SELECT name, nas_id, tenant_id FROM ip_pools WHERE id=$1 AND ($2::bigint IS NULL OR tenant_id=$2)", id, scope).Scan(&oldName, &oldNasID, &tenantID)
	if err != nil {
		writeError(w, http.StatusNotFound, "pool not found")
		return
	}
	if p.NasID != nil {
		if !nasInTenant(r.Context(), h.Pool, *p.NasID, tenantID) {
			writeError(w, http.StatusBadRequest, "nasId not found")
			return
		}
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch existing pool: "+err.Error())
		return
	}

	targetNasID := p.NasID
	if targetNasID == nil {
		targetNasID = oldNasID
	}

	if targetNasID != nil {
		var nas models.NAS
		err := h.Pool.QueryRow(r.Context(), "SELECT ip_address, api_username, api_password, api_port FROM nas WHERE id=$1", *targetNasID).
			Scan(&nas.IPAddress, &nas.APIUsername, &nas.APIPassword, &nas.APIPort)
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

			srcAddress := p.RangeStart
			if p.RangeEnd != "" && p.RangeEnd != p.RangeStart {
				srcAddress = fmt.Sprintf("%s-%s", p.RangeStart, p.RangeEnd)
			}

			mkClient := mikrotik.NewClient(nas.IPAddress, apiPort, apiUser, apiPass)
			if err := mkClient.UpdateNatRule(oldName, p.Name, srcAddress); err != nil {
				writeError(w, http.StatusBadRequest, "Mikrotik API Error: "+err.Error())
				return
			}
			_ = mkClient.UpdatePool(oldName, p.Name, srcAddress)
		}
	}

	p.Used = h.countUsedIPs(r.Context(), &tenantID, p.RangeStart, p.RangeEnd)

	query := `UPDATE ip_pools SET name=$1, gateway=$2, range_start=$3, range_end=$4, total_ip=$5, used=$6, nas_id=$7, updated_at=now() WHERE id=$8`
	args := []interface{}{p.Name, p.Gateway, p.RangeStart, p.RangeEnd, p.Total, p.Used, targetNasID, id}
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
		writeError(w, http.StatusNotFound, "ip pool not found")
		return
	}
	p.NasID = targetNasID
	p.TenantID = &tenantID
	writeJSON(w, http.StatusOK, p)
}

func (h *IPPoolHandler) Delete(w http.ResponseWriter, r *http.Request) {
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

	_, err = rowTenant(r.Context(), h.Pool, "ip_pools", id, scope)
	if err != nil {
		writeError(w, http.StatusNotFound, "pool not found")
		return
	}

	var name string
	var nasID *int64
	err = h.Pool.QueryRow(r.Context(), "SELECT name, nas_id FROM ip_pools WHERE id=$1", id).Scan(&name, &nasID)
	if err == nil && nasID != nil {
		var nas models.NAS
		err := h.Pool.QueryRow(r.Context(), "SELECT ip_address, api_username, api_password, api_port FROM nas WHERE id=$1", *nasID).
			Scan(&nas.IPAddress, &nas.APIUsername, &nas.APIPassword, &nas.APIPort)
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
			_ = mkClient.RemoveNatRule(name)
			_ = mkClient.RemovePool(name)
		}
	}

	query := `DELETE FROM ip_pools WHERE id=$1`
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
		writeError(w, http.StatusNotFound, "ip pool not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
