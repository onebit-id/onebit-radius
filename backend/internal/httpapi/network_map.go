package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/models"
)

type NetworkMapHandler struct {
	Pool *pgxpool.Pool
}

const odpSelectQuery = `
	SELECT o.id, o.tenant_id, t.name, o.pop_id, p.name, o.name, o.capacity,
	       (SELECT COUNT(*)::int FROM pppoe_users u WHERE u.odp_id = o.id),
	       o.status, o.address, o.notes, o.lat, o.lng,
	       to_char(o.created_at, 'YYYY-MM-DD HH24:MI'),
	       to_char(o.updated_at, 'YYYY-MM-DD HH24:MI')
	FROM odps o
	LEFT JOIN tenants t ON t.id = o.tenant_id
	LEFT JOIN pops p ON p.id = o.pop_id
`

func scanODP(row interface {
	Scan(dest ...interface{}) error
}) (models.ODP, error) {
	var o models.ODP
	err := row.Scan(
		&o.ID, &o.TenantID, &o.TenantName, &o.PopID, &o.PopName, &o.Name, &o.Capacity,
		&o.UsedPorts, &o.Status, &o.Address, &o.Notes, &o.Lat, &o.Lng,
		&o.CreatedAt, &o.UpdatedAt,
	)
	return o, err
}

func validODPStatus(s string) string {
	switch s {
	case "Active", "Maintenance", "Full":
		return s
	default:
		return "Active"
	}
}

func (h *NetworkMapHandler) ListODPs(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	query := odpSelectQuery
	args := []any{}
	if scope != nil {
		query += " WHERE o.tenant_id = $1"
		args = append(args, *scope)
	}
	query += " ORDER BY o.name, o.id"

	rows, err := h.Pool.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	list := []models.ODP{}
	for rows.Next() {
		item, err := scanODP(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		list = append(list, item)
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *NetworkMapHandler) CreateODP(w http.ResponseWriter, r *http.Request) {
	var body models.ODP
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" {
		writeError(w, http.StatusBadRequest, "nama ODP wajib diisi")
		return
	}
	if body.Capacity <= 0 {
		body.Capacity = 8
	}
	body.Status = validODPStatus(body.Status)

	tenantID, err := auth.ResolveTenantForCreate(r, body.TenantID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var id int64
	err = h.Pool.QueryRow(r.Context(), `
		INSERT INTO odps (tenant_id, pop_id, name, capacity, status, address, notes, lat, lng)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id
	`, tenantID, body.PopID, body.Name, body.Capacity, body.Status, body.Address, body.Notes, body.Lat, body.Lng).Scan(&id)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	row := h.Pool.QueryRow(r.Context(), odpSelectQuery+" WHERE o.id = $1", id)
	created, err := scanODP(row)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *NetworkMapHandler) UpdateODP(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var body models.ODP
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" {
		writeError(w, http.StatusBadRequest, "nama ODP wajib diisi")
		return
	}
	if body.Capacity <= 0 {
		body.Capacity = 8
	}
	body.Status = validODPStatus(body.Status)

	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	query := `
		UPDATE odps
		SET pop_id = $1, name = $2, capacity = $3, status = $4, address = $5, notes = $6, lat = $7, lng = $8, updated_at = now()
		WHERE id = $9
	`
	args := []any{body.PopID, body.Name, body.Capacity, body.Status, body.Address, body.Notes, body.Lat, body.Lng, id}
	if scope != nil {
		query += " AND tenant_id = $10"
		args = append(args, *scope)
	}

	tag, err := h.Pool.Exec(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "ODP tidak ditemukan")
		return
	}

	row := h.Pool.QueryRow(r.Context(), odpSelectQuery+" WHERE o.id = $1", id)
	updated, err := scanODP(row)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *NetworkMapHandler) UpdateODPCoords(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var body struct {
		Lat *float64 `json:"lat"`
		Lng *float64 `json:"lng"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	query := `UPDATE odps SET lat = $1, lng = $2, updated_at = now() WHERE id = $3`
	args := []any{body.Lat, body.Lng, id}
	if scope != nil {
		query += " AND tenant_id = $4"
		args = append(args, *scope)
	}
	tag, err := h.Pool.Exec(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "ODP tidak ditemukan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "lat": body.Lat, "lng": body.Lng})
}

func (h *NetworkMapHandler) DeleteODP(w http.ResponseWriter, r *http.Request) {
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
	query := `DELETE FROM odps WHERE id = $1`
	args := []any{id}
	if scope != nil {
		query += " AND tenant_id = $2"
		args = append(args, *scope)
	}
	tag, err := h.Pool.Exec(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "ODP tidak ditemukan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (h *NetworkMapHandler) UpdateCustomerCoords(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var body struct {
		Lat   *float64 `json:"lat"`
		Lng   *float64 `json:"lng"`
		OdpID *int64   `json:"odpId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}
	query := `UPDATE pppoe_users SET lat = $1, lng = $2, odp_id = COALESCE($3, odp_id), updated_at = now() WHERE id = $4`
	args := []any{body.Lat, body.Lng, body.OdpID, id}
	if scope != nil {
		query += " AND tenant_id = $5"
		args = append(args, *scope)
	}
	tag, err := h.Pool.Exec(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "pelanggan tidak ditemukan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "lat": body.Lat, "lng": body.Lng})
}

type mapPOPItem struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	CityID     int64    `json:"cityId"`
	CityName   string   `json:"cityName"`
	RegionName string   `json:"regionName"`
	TenantID   int64    `json:"tenantId"`
	Lat        *float64 `json:"lat"`
	Lng        *float64 `json:"lng"`
	OltCount   int      `json:"oltCount"`
	OdpCount   int      `json:"odpCount"`
}

type mapCustomerItem struct {
	ID             int64    `json:"id"`
	Username       string   `json:"username"`
	FullName       *string  `json:"fullName"`
	PhoneNumber    *string  `json:"phoneNumber"`
	Address        *string  `json:"address"`
	Status         string   `json:"status"`
	CustomerStatus string   `json:"customerStatus"`
	Enabled        bool     `json:"enabled"`
	Profile        string   `json:"profile"`
	TenantID       int64    `json:"tenantId"`
	OdpID          *int64   `json:"odpId"`
	OdpName        *string  `json:"odpName"`
	Lat            *float64 `json:"lat"`
	Lng            *float64 `json:"lng"`
}

func (h *NetworkMapHandler) GetMapData(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	// 1. POPs
	popQuery := `
		SELECT p.id, p.name, c.id, c.name, r.name, r.tenant_id, p.lat, p.lng,
		       (SELECT COUNT(*)::int FROM olts o WHERE o.pop_id = p.id),
		       (SELECT COUNT(*)::int FROM odps d WHERE d.pop_id = p.id)
		FROM pops p
		JOIN cities c ON c.id = p.city_id
		JOIN regions r ON r.id = c.region_id
	`
	popArgs := []any{}
	if scope != nil {
		popQuery += " WHERE r.tenant_id = $1"
		popArgs = append(popArgs, *scope)
	}
	popQuery += " ORDER BY r.name, c.name, p.name"

	popRows, err := h.Pool.Query(r.Context(), popQuery, popArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer popRows.Close()

	pops := []mapPOPItem{}
	for popRows.Next() {
		var p mapPOPItem
		if err := popRows.Scan(&p.ID, &p.Name, &p.CityID, &p.CityName, &p.RegionName, &p.TenantID, &p.Lat, &p.Lng, &p.OltCount, &p.OdpCount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		pops = append(pops, p)
	}

	// 2. ODPs
	odpQuery := odpSelectQuery
	odpArgs := []any{}
	if scope != nil {
		odpQuery += " WHERE o.tenant_id = $1"
		odpArgs = append(odpArgs, *scope)
	}
	odpQuery += " ORDER BY o.name, o.id"

	odpRows, err := h.Pool.Query(r.Context(), odpQuery, odpArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer odpRows.Close()

	odps := []models.ODP{}
	for odpRows.Next() {
		o, err := scanODP(odpRows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		odps = append(odps, o)
	}

	// 3. Customers
	custQuery := `
		SELECT u.id, u.username, u.full_name, u.phone_number, u.address,
		       COALESCE(u.status, 'Offline'), COALESCE(u.customer_status, 'Active'), u.enabled,
		       COALESCE(pr.name, ''), u.tenant_id, u.odp_id, o.name, u.lat, u.lng
		FROM pppoe_users u
		LEFT JOIN pppoe_profiles pr ON pr.id = u.profile_id
		LEFT JOIN odps o ON o.id = u.odp_id
	`
	custArgs := []any{}
	if scope != nil {
		custQuery += " WHERE u.tenant_id = $1"
		custArgs = append(custArgs, *scope)
	}
	custQuery += " ORDER BY u.id"

	custRows, err := h.Pool.Query(r.Context(), custQuery, custArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer custRows.Close()

	customers := []mapCustomerItem{}
	for custRows.Next() {
		var c mapCustomerItem
		if err := custRows.Scan(&c.ID, &c.Username, &c.FullName, &c.PhoneNumber, &c.Address,
			&c.Status, &c.CustomerStatus, &c.Enabled, &c.Profile, &c.TenantID,
			&c.OdpID, &c.OdpName, &c.Lat, &c.Lng); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		customers = append(customers, c)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"pops":      pops,
		"odps":      odps,
		"customers": customers,
	})
}
