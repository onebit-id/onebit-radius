package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/models"
)

type TenantHandler struct {
	Pool *pgxpool.Pool
}

// maxLogoLen caps the stored logo data URL (~375KB of image data).
const maxLogoLen = 500 * 1024

const tenantSelect = `SELECT id, name, status, global_pppoe_password,
	brand_name, logo, address, city, phone, email, website, tax_id,
	COALESCE(ppn_enabled, false), COALESCE(ppn_rate, 11),
	to_char(created_at, 'YYYY-MM-DD')
	FROM tenants`

func scanTenant(row pgx.Row) (models.Tenant, error) {
	var t models.Tenant
	err := row.Scan(&t.ID, &t.Name, &t.Status, &t.GlobalPppoePassword,
		&t.BrandName, &t.Logo, &t.Address, &t.City, &t.Phone, &t.Email, &t.Website, &t.TaxID,
		&t.PpnEnabled, &t.PpnRate,
		&t.CreatedAt)
	return t, err
}

// canAccessTenant reports whether the caller may read/write tenant id.
// Superadmin may access any tenant; everyone else only their own.
func canAccessTenant(r *http.Request, id int64) bool {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		return false
	}
	if claims.Role == "superadmin" {
		return true
	}
	return claims.TenantID != nil && *claims.TenantID == id
}

func (h *TenantHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	// Superadmin always sees every tenant (the tenant switcher and the
	// Tenants page both need the full list, regardless of X-Tenant-Id).
	query := tenantSelect
	args := []interface{}{}
	if claims.Role != "superadmin" {
		if claims.TenantID == nil {
			writeJSON(w, http.StatusOK, []models.Tenant{})
			return
		}
		query += " WHERE id = $1"
		args = append(args, *claims.TenantID)
	}
	query += " ORDER BY id"

	rows, err := h.Pool.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	list := []models.Tenant{}
	for rows.Next() {
		t, err := scanTenant(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		list = append(list, t)
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *TenantHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if !canAccessTenant(r, id) {
		writeError(w, http.StatusForbidden, "cannot access other tenant")
		return
	}
	t, err := scanTenant(h.Pool.QueryRow(r.Context(), tenantSelect+" WHERE id=$1", id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "tenant not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *TenantHandler) Create(w http.ResponseWriter, r *http.Request) {
	var t models.Tenant
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" {
		writeError(w, http.StatusBadRequest, "nama tenant wajib diisi")
		return
	}
	if t.Status == "" {
		t.Status = "Active"
	}
	if t.PpnRate <= 0 {
		t.PpnRate = 11
	}
	err := h.Pool.QueryRow(r.Context(),
		`INSERT INTO tenants (name, status, global_pppoe_password, ppn_enabled, ppn_rate) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		t.Name, t.Status, t.GlobalPppoePassword, t.PpnEnabled, t.PpnRate).Scan(&t.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func validateLogo(logo *string) error {
	if logo == nil || *logo == "" {
		return nil
	}
	if len(*logo) > maxLogoLen {
		return errors.New("logo terlalu besar (maks ~350KB)")
	}
	for _, prefix := range []string{"data:image/png;base64,", "data:image/jpeg;base64,", "data:image/webp;base64,", "data:image/svg+xml;base64,"} {
		if strings.HasPrefix(*logo, prefix) {
			return nil
		}
	}
	return errors.New("format logo harus PNG, JPG, WEBP, atau SVG")
}

// Update saves the tenant profile. Tenant users may edit their own tenant's
// profile/branding but never its status; superadmin may edit everything.
func (h *TenantHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if !canAccessTenant(r, id) {
		writeError(w, http.StatusForbidden, "cannot update other tenant")
		return
	}
	var t models.Tenant
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&t); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" {
		writeError(w, http.StatusBadRequest, "nama tenant wajib diisi")
		return
	}
	if err := validateLogo(t.Logo); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if t.PpnRate < 0 || t.PpnRate > 100 {
		writeError(w, http.StatusBadRequest, "tarif PPN harus antara 0% sampai 100%")
		return
	}
	if t.PpnEnabled && t.PpnRate == 0 {
		t.PpnRate = 11
	}

	claims, _ := auth.ClaimsFromContext(r.Context())
	var status *string
	if claims != nil && claims.Role == "superadmin" && t.Status != "" {
		status = &t.Status
	}

	tag, err := h.Pool.Exec(r.Context(),
		`UPDATE tenants SET name=$1, status=COALESCE($2, status), global_pppoe_password=$3,
		     brand_name=$4, logo=$5, address=$6, city=$7, phone=$8, email=$9, website=$10, tax_id=$11,
		     ppn_enabled=$12, ppn_rate=$13,
		     updated_at=now()
		 WHERE id=$14`,
		t.Name, status, t.GlobalPppoePassword,
		nullIfEmpty(t.BrandName), nullIfEmpty(t.Logo), nullIfEmpty(t.Address), nullIfEmpty(t.City),
		nullIfEmpty(t.Phone), nullIfEmpty(t.Email), nullIfEmpty(t.Website), nullIfEmpty(t.TaxID),
		t.PpnEnabled, t.PpnRate,
		id)
	if err != nil {
		if strings.Contains(err.Error(), "tenants_name_key") {
			writeError(w, http.StatusConflict, "nama tenant sudah dipakai")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "tenant not found")
		return
	}
	h.Get(w, r)
}

func nullIfEmpty(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}

// Delete suspends a tenant rather than hard-deleting it: every tenant-scoped
// table (nas, pppoe_users, pppoe_profiles, ip_pools, admin_users) has a
// restrict-by-default FK to tenants, so a hard delete would just fail with a
// raw FK-violation error once any data exists under the tenant.
func (h *TenantHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var t models.Tenant
	err = h.Pool.QueryRow(r.Context(),
		`UPDATE tenants SET status='Suspended', updated_at=now() WHERE id=$1 RETURNING id, name, status`,
		id).Scan(&t.ID, &t.Name, &t.Status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "tenant not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}
