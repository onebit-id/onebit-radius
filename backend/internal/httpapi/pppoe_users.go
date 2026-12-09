package httpapi

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/billing"
	"radius/backend/internal/models"
)

type PppoeUserHandler struct {
	Pool *pgxpool.Pool
}

const pppoeUserListQuery = `
	SELECT u.id, u.username, u.profile_id, COALESCE(p.name, ''), u.ip_address, u.framed_ip_address, u.status, u.enabled,
	       to_char(u.last_login, 'YYYY-MM-DD HH24:MI'), u.tenant_id,
	       u.full_name, u.email, u.phone_number, u.address,
	       COALESCE(u.customer_status, 'Active'), COALESCE(u.billing_due_day, 1), COALESCE(u.auto_isolate, true),
	       to_char(u.activated_at, 'YYYY-MM-DD'),
	       u.odp_id, o.name, u.lat, u.lng,
	       t.name
	FROM pppoe_users u
	LEFT JOIN pppoe_profiles p ON p.id = u.profile_id
	LEFT JOIN odps o ON o.id = u.odp_id
	LEFT JOIN tenants t ON t.id = u.tenant_id
`

func scanPppoeUser(row interface {
	Scan(dest ...interface{}) error
}) (models.PppoeUser, error) {
	var u models.PppoeUser
	var enabled bool
	var lastLogin *string
	var autoIsolate bool
	var activatedAt *string
	var tenantName *string
	err := row.Scan(&u.ID, &u.Username, &u.ProfileID, &u.Profile, &u.IPAddress, &u.FramedIPAddress, &u.Status, &enabled, &lastLogin, &u.TenantID,
		&u.FullName, &u.Email, &u.PhoneNumber, &u.Address,
		&u.CustomerStatus, &u.BillingDueDay, &autoIsolate, &activatedAt,
		&u.OdpID, &u.OdpName, &u.Lat, &u.Lng,
		&tenantName)
	u.Enabled = &enabled
	u.LastLogin = lastLogin
	u.AutoIsolate = &autoIsolate
	u.ActivatedAt = activatedAt
	u.TenantName = tenantName
	return u, err
}

func (h *PppoeUserHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	query := pppoeUserListQuery
	args := []interface{}{}
	if scope != nil {
		query += " WHERE u.tenant_id = $1"
		args = append(args, *scope)
	}
	query += " ORDER BY u.id"

	rows, err := h.Pool.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	users := []models.PppoeUser{}
	for rows.Next() {
		u, err := scanPppoeUser(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		users = append(users, u)
	}
	writeJSON(w, http.StatusOK, users)
}

func (h *PppoeUserHandler) Create(w http.ResponseWriter, r *http.Request) {
	var u models.PppoeUser
	if err := json.NewDecoder(r.Body).Decode(&u); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	tenantID, err := auth.ResolveTenantForCreate(r, u.TenantID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	
	// Generate Username (CID) if empty
	if u.Username == "" {
		b := make([]byte, 4)
		if _, err := rand.Read(b); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to generate CID")
			return
		}
		num := binary.BigEndian.Uint32(b) % 100000000
		u.Username = fmt.Sprintf("%08d", num)
	}

	// Fetch Global PPPoE Password if password is empty
	if u.Password == "" {
		var globalPass *string
		err := h.Pool.QueryRow(r.Context(), `SELECT global_pppoe_password FROM tenants WHERE id=$1`, tenantID).Scan(&globalPass)
		if err == nil && globalPass != nil && *globalPass != "" {
			u.Password = *globalPass
		} else {
			b := make([]byte, 3)
			rand.Read(b)
			u.Password = fmt.Sprintf("%x", b)
		}
	}

	// Force new users to Offline by default until a RADIUS session starts
	u.Status = "Offline"
	if u.CustomerStatus == "" {
		u.CustomerStatus = "Active"
	}
	if u.BillingDueDay <= 0 {
		u.BillingDueDay = 1
	}
	enabled := u.Enabled == nil || *u.Enabled
	autoIsolate := u.AutoIsolate == nil || *u.AutoIsolate

	err = h.Pool.QueryRow(r.Context(),
		`INSERT INTO pppoe_users (username, password, profile_id, ip_address, status, enabled, tenant_id, full_name, email, phone_number, address, customer_status, billing_due_day, auto_isolate, odp_id, lat, lng, activated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, now()) RETURNING id`,
		u.Username, u.Password, u.ProfileID, u.IPAddress, u.Status, enabled, tenantID, u.FullName, u.Email, u.PhoneNumber, u.Address,
		u.CustomerStatus, u.BillingDueDay, autoIsolate, u.OdpID, u.Lat, u.Lng).Scan(&u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	row := h.Pool.QueryRow(r.Context(), pppoeUserListQuery+" WHERE u.id=$1", u.ID)
	result, err := scanPppoeUser(row)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (h *PppoeUserHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var u models.PppoeUser
	if err := json.NewDecoder(r.Body).Decode(&u); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	if u.CustomerStatus == "" {
		u.CustomerStatus = "Active"
	}
	if u.BillingDueDay <= 0 {
		u.BillingDueDay = 1
	}
	enabled := u.Enabled == nil || *u.Enabled
	autoIsolate := u.AutoIsolate == nil || *u.AutoIsolate

	query := `UPDATE pppoe_users
		 SET username=$1, password=COALESCE(NULLIF($2, ''), password), profile_id=$3,
		     ip_address=$4, enabled=$5, full_name=$6, email=$7, phone_number=$8, address=$9,
		     customer_status=$10, billing_due_day=$11, auto_isolate=$12, odp_id=$13, lat=$14, lng=$15, updated_at=now()
		 WHERE id=$16`
	args := []interface{}{
		u.Username, u.Password, u.ProfileID, u.IPAddress, enabled,
		u.FullName, u.Email, u.PhoneNumber, u.Address,
		u.CustomerStatus, u.BillingDueDay, autoIsolate, u.OdpID, u.Lat, u.Lng, id,
	}
	if scope != nil {
		query += " AND tenant_id=$17"
		args = append(args, *scope)
	}
	tag, err := h.Pool.Exec(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}

	row := h.Pool.QueryRow(r.Context(), pppoeUserListQuery+" WHERE u.id=$1", id)
	result, err := scanPppoeUser(row)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *PppoeUserHandler) Delete(w http.ResponseWriter, r *http.Request) {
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
	query := `DELETE FROM pppoe_users WHERE id=$1`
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
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *PppoeUserHandler) Kick(w http.ResponseWriter, r *http.Request) {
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

	var username string
	var tenantID int64
	query := `SELECT username, tenant_id FROM pppoe_users WHERE id=$1`
	args := []interface{}{id}
	if scope != nil {
		query += " AND tenant_id=$2"
		args = append(args, *scope)
	}

	err = h.Pool.QueryRow(r.Context(), query, args...).Scan(&username, &tenantID)
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}

	svc := billing.NewService(h.Pool)
	if err := svc.KickUserSession(r.Context(), tenantID, username); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to kick session: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "session kicked successfully"})
}


