package httpapi

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/billing"
	"radius/backend/internal/models"
)

type HotspotVoucherHandler struct {
	Pool *pgxpool.Pool
}

const voucherListQuery = `
	SELECT v.id, v.code, v.password, v.profile_id, COALESCE(p.name, ''),
	       COALESCE(p.rate_limit, ''), COALESCE(p.validity_seconds, 86400),
	       v.batch_id, v.price, v.status,
	       to_char(v.first_login, 'YYYY-MM-DD HH24:MI:SS'),
	       to_char(v.last_login, 'YYYY-MM-DD HH24:MI:SS'),
	       to_char(v.expires_at, 'YYYY-MM-DD HH24:MI:SS'),
	       v.uptime_used, v.bytes_in, v.bytes_out,
	       v.tenant_id, to_char(v.created_at, 'YYYY-MM-DD HH24:MI:SS'),
	       t.name
	FROM hotspot_vouchers v
	LEFT JOIN hotspot_profiles p ON p.id = v.profile_id
	LEFT JOIN tenants t ON t.id = v.tenant_id
`

func scanVoucher(row interface{ Scan(dest ...interface{}) error }) (models.HotspotVoucher, error) {
	var v models.HotspotVoucher
	var firstLogin, lastLogin, expiresAt, tenantName *string
	err := row.Scan(
		&v.ID, &v.Code, &v.Password, &v.ProfileID, &v.ProfileName,
		&v.RateLimit, &v.ValiditySeconds,
		&v.BatchID, &v.Price, &v.Status,
		&firstLogin, &lastLogin, &expiresAt,
		&v.UptimeUsed, &v.BytesIn, &v.BytesOut,
		&v.TenantID, &v.CreatedAt,
		&tenantName,
	)
	v.FirstLogin = firstLogin
	v.LastLogin = lastLogin
	v.ExpiresAt = expiresAt
	v.TenantName = tenantName
	return v, err
}

func (h *HotspotVoucherHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	statusFilter := r.URL.Query().Get("status") // NEW, ACTIVE, EXPIRED, ALL
	profileIDFilter := r.URL.Query().Get("profileId")
	batchIDFilter := r.URL.Query().Get("batchId")
	searchFilter := r.URL.Query().Get("search")
	limitStr := r.URL.Query().Get("limit")

	limit := 200
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 1000 {
		limit = l
	}

	query := voucherListQuery + " WHERE 1=1"
	args := []interface{}{}
	argIdx := 1

	if scope != nil {
		query += fmt.Sprintf(" AND v.tenant_id = $%d", argIdx)
		args = append(args, *scope)
		argIdx++
	}

	if statusFilter != "" && statusFilter != "ALL" {
		query += fmt.Sprintf(" AND v.status = $%d", argIdx)
		args = append(args, statusFilter)
		argIdx++
	}

	if profileIDFilter != "" {
		if pid, err := strconv.ParseInt(profileIDFilter, 10, 64); err == nil {
			query += fmt.Sprintf(" AND v.profile_id = $%d", argIdx)
			args = append(args, pid)
			argIdx++
		}
	}

	if batchIDFilter != "" {
		query += fmt.Sprintf(" AND v.batch_id = $%d", argIdx)
		args = append(args, batchIDFilter)
		argIdx++
	}

	if searchFilter != "" {
		query += fmt.Sprintf(" AND (v.code ILIKE $%d OR v.batch_id ILIKE $%d OR p.name ILIKE $%d)", argIdx, argIdx, argIdx)
		args = append(args, "%"+searchFilter+"%")
		argIdx++
	}

	query += fmt.Sprintf(" ORDER BY v.id DESC LIMIT $%d", argIdx)
	args = append(args, limit)

	rows, err := h.Pool.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	vouchers := []models.HotspotVoucher{}
	for rows.Next() {
		v, err := scanVoucher(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		vouchers = append(vouchers, v)
	}

	writeJSON(w, http.StatusOK, vouchers)
}

func (h *HotspotVoucherHandler) ListBatches(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	query := `
		SELECT v.batch_id, v.profile_id, COALESCE(p.name, ''), COALESCE(p.price, 0),
		       COUNT(v.id) as count,
		       to_char(MIN(v.created_at), 'YYYY-MM-DD HH24:MI') as created_at
		FROM hotspot_vouchers v
		LEFT JOIN hotspot_profiles p ON p.id = v.profile_id
		WHERE v.batch_id != ''
	`
	var args []interface{}
	if scope != nil {
		query += " AND v.tenant_id = $1"
		args = append(args, *scope)
	}
	query += " GROUP BY v.batch_id, v.profile_id, p.name, p.price ORDER BY MIN(v.created_at) DESC LIMIT 50"

	rows, err := h.Pool.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	batches := []models.HotspotBatch{}
	for rows.Next() {
		var b models.HotspotBatch
		if err := rows.Scan(&b.BatchID, &b.ProfileID, &b.ProfileName, &b.Price, &b.Count, &b.CreatedAt); err == nil {
			batches = append(batches, b)
		}
	}

	writeJSON(w, http.StatusOK, batches)
}

type GenerateVoucherRequest struct {
	ProfileID   int64  `json:"profileId"`
	Count       int    `json:"count"`       // e.g. 50
	CodeLength  int    `json:"codeLength"`  // e.g. 6
	CharType    string `json:"charType"`    // numbers, lowercase, uppercase, alphanumeric
	Prefix      string `json:"prefix"`      // e.g. "HOT-"
	UserMode    string `json:"userMode"`    // user_equals_pass, user_and_pass
	TenantID    *int64 `json:"tenantId"`
}

func generateRandomString(length int, charType string) string {
	var charset string
	switch charType {
	case "numbers":
		charset = "23456789" // omit 0, 1 to avoid confusion
	case "lowercase":
		charset = "abcdefghjkmnpqrstuvwxyz23456789" // omit l, o, 0, 1
	case "uppercase":
		charset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // omit I, O, 0, 1
	default: // alphanumeric
		charset = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789"
	}

	result := make([]byte, length)
	charsetLen := big.NewInt(int64(len(charset)))
	for i := range result {
		num, _ := rand.Int(rand.Reader, charsetLen)
		result[i] = charset[num.Int64()]
	}
	return string(result)
}

func (h *HotspotVoucherHandler) Generate(w http.ResponseWriter, r *http.Request) {
	var req GenerateVoucherRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	tenantID, err := auth.ResolveTenantForCreate(r, req.TenantID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if req.ProfileID == 0 {
		writeError(w, http.StatusBadRequest, "profileId is required")
		return
	}
	if req.Count <= 0 || req.Count > 500 {
		req.Count = 20
	}
	if req.CodeLength < 3 || req.CodeLength > 16 {
		req.CodeLength = 6
	}

	// Fetch Profile price & rate limit
	var profilePrice float64
	var profileName string
	err = h.Pool.QueryRow(r.Context(), `SELECT price, name FROM hotspot_profiles WHERE id=$1 AND tenant_id=$2`, req.ProfileID, *tenantID).
		Scan(&profilePrice, &profileName)
	if err != nil {
		writeError(w, http.StatusBadRequest, "profile not found")
		return
	}

	now := time.Now()
	batchID := fmt.Sprintf("BATCH-%04d%02d%02d-%02d%02d%02d", now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second())

	generatedCount := 0
	for i := 0; i < req.Count; i++ {
		code := req.Prefix + generateRandomString(req.CodeLength, req.CharType)
		password := code
		if req.UserMode == "user_and_pass" {
			password = generateRandomString(req.CodeLength, req.CharType)
		}

		_, err := h.Pool.Exec(r.Context(), `
			INSERT INTO hotspot_vouchers (
				code, password, profile_id, batch_id, price, status, tenant_id, created_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, 'NEW', $6, now(), now())
			ON CONFLICT DO NOTHING
		`, code, password, req.ProfileID, batchID, profilePrice, *tenantID)

		if err == nil {
			generatedCount++
		}
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"message":   fmt.Sprintf("%d voucher hotspot berhasil dibuat dalam batch %s", generatedCount, batchID),
		"batchId":   batchID,
		"count":     generatedCount,
		"profileId": req.ProfileID,
	})
}

func (h *HotspotVoucherHandler) Delete(w http.ResponseWriter, r *http.Request) {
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

	query := `DELETE FROM hotspot_vouchers WHERE id=$1`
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
		writeError(w, http.StatusNotFound, "voucher not found")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "voucher deleted"})
}

func (h *HotspotVoucherHandler) DeleteBatch(w http.ResponseWriter, r *http.Request) {
	batchID := chi.URLParam(r, "batchId")
	if batchID == "" {
		writeError(w, http.StatusBadRequest, "batchId required")
		return
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	query := `DELETE FROM hotspot_vouchers WHERE batch_id=$1`
	args := []interface{}{batchID}
	if scope != nil {
		query += " AND tenant_id=$2"
		args = append(args, *scope)
	}

	tag, err := h.Pool.Exec(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message": fmt.Sprintf("%d vouchers from batch %s deleted", tag.RowsAffected(), batchID),
		"count":   tag.RowsAffected(),
	})
}

type HotspotVoucherStats struct {
	TotalVouchers   int64   `json:"totalVouchers"`
	NewVouchers     int64   `json:"newVouchers"`
	ActiveVouchers  int64   `json:"activeVouchers"`
	ExpiredVouchers int64   `json:"expiredVouchers"`
	TotalRevenue    float64 `json:"totalRevenue"`
}

func (h *HotspotVoucherHandler) Stats(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	var stats HotspotVoucherStats
	query := `
		SELECT
			COUNT(id) as total,
			COUNT(CASE WHEN status='NEW' THEN 1 END) as new_count,
			COUNT(CASE WHEN status='ACTIVE' THEN 1 END) as active_count,
			COUNT(CASE WHEN status='EXPIRED' THEN 1 END) as expired_count,
			COALESCE(SUM(CASE WHEN status IN ('ACTIVE', 'EXPIRED', 'USED') THEN price ELSE 0 END), 0) as revenue
		FROM hotspot_vouchers
	`
	var args []interface{}
	if scope != nil {
		query += " WHERE tenant_id = $1"
		args = append(args, *scope)
	}

	err = h.Pool.QueryRow(r.Context(), query, args...).Scan(
		&stats.TotalVouchers,
		&stats.NewVouchers,
		&stats.ActiveVouchers,
		&stats.ExpiredVouchers,
		&stats.TotalRevenue,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, stats)
}

func (h *HotspotVoucherHandler) Kick(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if code == "" {
		writeError(w, http.StatusBadRequest, "code parameter required")
		return
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	tenantID := int64(1)
	if scope != nil {
		tenantID = *scope
	}

	svc := billing.NewService(h.Pool)
	if err := svc.KickUserSession(r.Context(), tenantID, code); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": fmt.Sprintf("Voucher session %s kicked successfully", code),
	})
}
