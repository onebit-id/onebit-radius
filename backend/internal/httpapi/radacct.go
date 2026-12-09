package httpapi

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/billing"
	"radius/backend/internal/models"
)

type RadAcctHandler struct {
	Pool *pgxpool.Pool
}

const radacctListQuery = `
	SELECT r.radacctid, r.acctsessionid, r.acctuniqueid, r.username,
	       COALESCE(u.full_name, r.username) as customer_name,
	       r.nasipaddress, r.framedipaddress, r.callingstationid, r.calledstationid,
	       to_char(r.acctstarttime, 'YYYY-MM-DD HH24:MI:SS'),
	       to_char(r.acctupdatetime, 'YYYY-MM-DD HH24:MI:SS'),
	       to_char(r.acctstoptime, 'YYYY-MM-DD HH24:MI:SS'),
	       r.acctsessiontime, r.acctinputoctets, r.acctoutputoctets,
	       r.acctterminatecause,
	       (r.acctstoptime IS NULL) as is_active,
	       r.tenant_id,
	       t.name
	FROM radacct r
	LEFT JOIN pppoe_users u ON u.username = r.username AND u.tenant_id = r.tenant_id
	LEFT JOIN tenants t ON t.id = r.tenant_id
`

func scanRadAcct(row interface{ Scan(dest ...interface{}) error }) (models.RadAcct, error) {
	var ra models.RadAcct
	var framedIP, callingID, calledID, updateTime, stopTime, termCause, tenantName *string
	err := row.Scan(
		&ra.RadAcctID, &ra.AcctSessionID, &ra.AcctUniqueID, &ra.Username,
		&ra.CustomerName, &ra.NASIPAddress, &framedIP, &callingID, &calledID,
		&ra.AcctStartTime, &updateTime, &stopTime,
		&ra.AcctSessionTime, &ra.AcctInputOctets, &ra.AcctOutputOctets,
		&termCause, &ra.IsActive, &ra.TenantID,
		&tenantName,
	)
	ra.FramedIPAddress = framedIP
	ra.CallingStationID = callingID
	ra.CalledStationID = calledID
	ra.AcctUpdateTime = updateTime
	ra.AcctStopTime = stopTime
	ra.TerminateCause = termCause
	ra.TenantName = tenantName
	return ra, err
}

func (h *RadAcctHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	statusFilter := r.URL.Query().Get("status") // ACTIVE, CLOSED, ALL
	usernameFilter := r.URL.Query().Get("username")
	searchFilter := r.URL.Query().Get("search")
	limitStr := r.URL.Query().Get("limit")

	limit := 100
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 500 {
		limit = l
	}

	query := radacctListQuery + " WHERE 1=1"
	args := []interface{}{}
	argIdx := 1

	if scope != nil {
		query += fmt.Sprintf(" AND r.tenant_id = $%d", argIdx)
		args = append(args, *scope)
		argIdx++
	}

	if statusFilter == "ACTIVE" {
		query += " AND r.acctstoptime IS NULL"
	} else if statusFilter == "CLOSED" {
		query += " AND r.acctstoptime IS NOT NULL"
	}

	if usernameFilter != "" {
		query += fmt.Sprintf(" AND r.username = $%d", argIdx)
		args = append(args, usernameFilter)
		argIdx++
	}

	if searchFilter != "" {
		query += fmt.Sprintf(" AND (r.username ILIKE $%d OR r.framedipaddress ILIKE $%d OR r.callingstationid ILIKE $%d OR u.full_name ILIKE $%d)", argIdx, argIdx, argIdx, argIdx)
		args = append(args, "%"+searchFilter+"%")
		argIdx++
	}

	query += fmt.Sprintf(" ORDER BY r.radacctid DESC LIMIT $%d", argIdx)
	args = append(args, limit)

	rows, err := h.Pool.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	records := []models.RadAcct{}
	for rows.Next() {
		ra, err := scanRadAcct(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		records = append(records, ra)
	}

	writeJSON(w, http.StatusOK, records)
}

type RadAcctStats struct {
	TotalSessions       int64 `json:"totalSessions"`
	ActiveSessions      int64 `json:"activeSessions"`
	TotalUploadOctets   int64 `json:"totalUploadOctets"`
	TotalDownloadOctets int64 `json:"totalDownloadOctets"`
	TotalSessionSeconds int64 `json:"totalSessionSeconds"`
}

func (h *RadAcctHandler) Stats(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	var stats RadAcctStats

	query := `
		SELECT
			COUNT(radacctid) as total_sessions,
			COUNT(CASE WHEN acctstoptime IS NULL THEN 1 END) as active_sessions,
			COALESCE(SUM(acctinputoctets), 0) as total_upload,
			COALESCE(SUM(acctoutputoctets), 0) as total_download,
			COALESCE(SUM(acctsessiontime), 0) as total_time
		FROM radacct
	`
	var args []interface{}
	if scope != nil {
		query += " WHERE tenant_id = $1"
		args = append(args, *scope)
	}

	err = h.Pool.QueryRow(r.Context(), query, args...).Scan(
		&stats.TotalSessions,
		&stats.ActiveSessions,
		&stats.TotalUploadOctets,
		&stats.TotalDownloadOctets,
		&stats.TotalSessionSeconds,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, stats)
}

type KickSessionRequest struct {
	Username string `json:"username"`
	TenantID *int64 `json:"tenantId"`
}

func (h *RadAcctHandler) Kick(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	username := r.URL.Query().Get("username")
	if username == "" {
		writeError(w, http.StatusBadRequest, "username parameter required")
		return
	}

	tenantID := int64(1)
	if scope != nil {
		tenantID = *scope
	}

	svc := billing.NewService(h.Pool)
	if err := svc.KickUserSession(r.Context(), tenantID, username); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": fmt.Sprintf("Session for user %s kicked successfully", username),
	})
}
