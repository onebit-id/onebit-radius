package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"radius/backend/internal/auth"
	"radius/backend/internal/models"
)

type AdminUserHandler struct {
	Pool *pgxpool.Pool
}

var validAdminRoles = map[string]bool{
	"superadmin":   true,
	"tenant_admin": true,
	"operator":     true,
	"viewer":       true,
}

const adminUserListQuery = `SELECT a.id, a.username, a.email, a.role, a.tenant_id, a.enabled, a.must_change_password, t.name
	FROM admin_users a
	LEFT JOIN tenants t ON t.id = a.tenant_id`

func scanAdminUser(row interface{ Scan(dest ...interface{}) error }) (models.AdminUser, error) {
	var u models.AdminUser
	var enabled bool
	err := row.Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.TenantID, &enabled, &u.MustChangePassword, &u.TenantName)
	u.Enabled = &enabled
	return u, err
}

func (h *AdminUserHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	query := adminUserListQuery
	args := []interface{}{}
	if scope != nil {
		query += " WHERE a.tenant_id = $1"
		args = append(args, *scope)
	}
	query += " ORDER BY a.id"

	rows, err := h.Pool.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	list := []models.AdminUser{}
	for rows.Next() {
		u, err := scanAdminUser(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		list = append(list, u)
	}
	writeJSON(w, http.StatusOK, list)
}

// resolveAssignment applies the "who can assign what to whom" rules: a
// tenant_admin may only create/edit tenant_admin, operator, or viewer
// accounts within their own tenant; a superadmin may assign any role to any
// tenant (or no tenant, for another superadmin).
func resolveAssignment(r *http.Request, role string, requestedTenantID *int64) (tenantID *int64, apiErr string) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		return nil, "not authenticated"
	}
	if !validAdminRoles[role] {
		return nil, "invalid role"
	}
	if claims.Role == "tenant_admin" {
		if role == "superadmin" {
			return nil, "not allowed to assign the superadmin role"
		}
		return claims.TenantID, ""
	}
	// superadmin
	if role == "superadmin" {
		return nil, ""
	}
	if requestedTenantID == nil {
		return nil, "tenantId is required for this role"
	}
	return requestedTenantID, ""
}

func (h *AdminUserHandler) Create(w http.ResponseWriter, r *http.Request) {
	var u models.AdminUser
	if err := json.NewDecoder(r.Body).Decode(&u); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	tenantID, apiErr := resolveAssignment(r, u.Role, u.TenantID)
	if apiErr != "" {
		writeError(w, http.StatusForbidden, apiErr)
		return
	}
	if u.Password == "" {
		writeError(w, http.StatusBadRequest, "password is required")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(u.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	enabled := u.Enabled == nil || *u.Enabled

	err = h.Pool.QueryRow(r.Context(),
		`INSERT INTO admin_users (username, email, password_hash, role, tenant_id, enabled)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		u.Username, u.Email, string(hash), u.Role, tenantID, enabled).Scan(&u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	u.TenantID = tenantID
	u.Enabled = &enabled
	u.Password = ""
	writeJSON(w, http.StatusCreated, u)
}

func (h *AdminUserHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var u models.AdminUser
	if err := json.NewDecoder(r.Body).Decode(&u); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	tenantID, apiErr := resolveAssignment(r, u.Role, u.TenantID)
	if apiErr != "" {
		writeError(w, http.StatusForbidden, apiErr)
		return
	}
	enabled := u.Enabled == nil || *u.Enabled

	var hash string
	if u.Password != "" {
		h, err := bcrypt.GenerateFromPassword([]byte(u.Password), bcrypt.DefaultCost)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		hash = string(h)
	}

	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	query := `UPDATE admin_users
		SET username=$1, email=$2, password_hash=COALESCE(NULLIF($3, ''), password_hash),
		    role=$4, tenant_id=$5, enabled=$6, updated_at=now()
		WHERE id=$7`
	args := []interface{}{u.Username, u.Email, hash, u.Role, tenantID, enabled, id}
	if scope != nil {
		query += " AND tenant_id=$8"
		args = append(args, *scope)
	}

	tag, err := h.Pool.Exec(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "admin user not found")
		return
	}
	u.ID = id
	u.TenantID = tenantID
	u.Enabled = &enabled
	u.Password = ""
	writeJSON(w, http.StatusOK, u)
}

func (h *AdminUserHandler) Delete(w http.ResponseWriter, r *http.Request) {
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

	query := `DELETE FROM admin_users WHERE id=$1`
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
		writeError(w, http.StatusNotFound, "admin user not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
