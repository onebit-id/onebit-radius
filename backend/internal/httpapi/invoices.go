package httpapi

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/billing"
	"radius/backend/internal/mikrotik"
	"radius/backend/internal/models"
)

type InvoiceHandler struct {
	Pool *pgxpool.Pool
}

const invoiceListQuery = `
	SELECT i.id, i.invoice_number, i.tenant_id, i.user_id, u.username, COALESCE(u.full_name, u.username), u.phone_number,
	       i.profile_id, COALESCE(p.name, ''),
	       CASE WHEN COALESCE(i.subtotal, 0) > 0 THEN i.subtotal ELSE i.amount END,
	       COALESCE(i.ppn_rate, 0), COALESCE(i.ppn_amount, 0), i.amount, i.status,
	       to_char(i.period_start, 'YYYY-MM-DD'), to_char(i.period_end, 'YYYY-MM-DD'), to_char(i.due_date, 'YYYY-MM-DD'),
	       to_char(i.paid_at, 'YYYY-MM-DD HH24:MI'), i.payment_method, i.payment_reference, i.notes,
	       to_char(i.created_at, 'YYYY-MM-DD HH24:MI'), to_char(i.updated_at, 'YYYY-MM-DD HH24:MI'),
	       t.name, t.brand_name, NULL::text, t.address, t.city, t.phone, t.email, t.website, t.tax_id
	FROM invoices i
	JOIN pppoe_users u ON u.id = i.user_id
	LEFT JOIN pppoe_profiles p ON p.id = i.profile_id
	LEFT JOIN tenants t ON t.id = i.tenant_id
`

const invoiceDetailQuery = `
	SELECT i.id, i.invoice_number, i.tenant_id, i.user_id, u.username, COALESCE(u.full_name, u.username), u.phone_number,
	       i.profile_id, COALESCE(p.name, ''),
	       CASE WHEN COALESCE(i.subtotal, 0) > 0 THEN i.subtotal ELSE i.amount END,
	       COALESCE(i.ppn_rate, 0), COALESCE(i.ppn_amount, 0), i.amount, i.status,
	       to_char(i.period_start, 'YYYY-MM-DD'), to_char(i.period_end, 'YYYY-MM-DD'), to_char(i.due_date, 'YYYY-MM-DD'),
	       to_char(i.paid_at, 'YYYY-MM-DD HH24:MI'), i.payment_method, i.payment_reference, i.notes,
	       to_char(i.created_at, 'YYYY-MM-DD HH24:MI'), to_char(i.updated_at, 'YYYY-MM-DD HH24:MI'),
	       t.name, t.brand_name, t.logo, t.address, t.city, t.phone, t.email, t.website, t.tax_id
	FROM invoices i
	JOIN pppoe_users u ON u.id = i.user_id
	LEFT JOIN pppoe_profiles p ON p.id = i.profile_id
	LEFT JOIN tenants t ON t.id = i.tenant_id
`

func scanInvoice(row interface{ Scan(dest ...interface{}) error }) (models.Invoice, error) {
	var inv models.Invoice
	var phone, paidAt, method, ref, notes, tenantName *string
	err := row.Scan(
		&inv.ID, &inv.InvoiceNumber, &inv.TenantID, &inv.UserID, &inv.Username, &inv.CustomerName, &phone,
		&inv.ProfileID, &inv.ProfileName,
		&inv.Subtotal, &inv.PpnRate, &inv.PpnAmount, &inv.Amount, &inv.Status,
		&inv.PeriodStart, &inv.PeriodEnd, &inv.DueDate,
		&paidAt, &method, &ref, &notes,
		&inv.CreatedAt, &inv.UpdatedAt,
		&tenantName, &inv.TenantBrandName, &inv.TenantLogo, &inv.TenantAddress, &inv.TenantCity,
		&inv.TenantPhone, &inv.TenantEmail, &inv.TenantWebsite, &inv.TenantTaxID,
	)
	inv.PhoneNumber = phone
	inv.PaidAt = paidAt
	inv.PaymentMethod = method
	inv.PaymentReference = ref
	inv.Notes = notes
	inv.TenantName = tenantName
	return inv, err
}

func (h *InvoiceHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	statusFilter := r.URL.Query().Get("status")
	userIDFilter := r.URL.Query().Get("userId")
	searchFilter := r.URL.Query().Get("search")

	query := invoiceListQuery + " WHERE 1=1"
	args := []interface{}{}
	argIdx := 1

	if scope != nil {
		query += fmt.Sprintf(" AND i.tenant_id = $%d", argIdx)
		args = append(args, *scope)
		argIdx++
	}

	if statusFilter != "" && statusFilter != "ALL" {
		query += fmt.Sprintf(" AND i.status = $%d", argIdx)
		args = append(args, statusFilter)
		argIdx++
	}

	if userIDFilter != "" {
		if uid, err := strconv.ParseInt(userIDFilter, 10, 64); err == nil {
			query += fmt.Sprintf(" AND i.user_id = $%d", argIdx)
			args = append(args, uid)
			argIdx++
		}
	}

	if searchFilter != "" {
		query += fmt.Sprintf(" AND (i.invoice_number ILIKE $%d OR u.username ILIKE $%d OR u.full_name ILIKE $%d)", argIdx, argIdx, argIdx)
		args = append(args, "%"+searchFilter+"%")
		argIdx++
	}

	query += " ORDER BY i.id DESC"

	rows, err := h.Pool.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	invoices := []models.Invoice{}
	for rows.Next() {
		inv, err := scanInvoice(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		invoices = append(invoices, inv)
	}

	writeJSON(w, http.StatusOK, invoices)
}

func (h *InvoiceHandler) Get(w http.ResponseWriter, r *http.Request) {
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

	query := invoiceDetailQuery + " WHERE i.id = $1"
	args := []interface{}{id}
	if scope != nil {
		query += " AND i.tenant_id = $2"
		args = append(args, *scope)
	}

	row := h.Pool.QueryRow(r.Context(), query, args...)
	inv, err := scanInvoice(row)
	if err != nil {
		writeError(w, http.StatusNotFound, "invoice not found")
		return
	}

	writeJSON(w, http.StatusOK, inv)
}

type CreateInvoiceRequest struct {
	UserID      int64   `json:"userId"`
	Amount      float64 `json:"amount"`
	PeriodStart string  `json:"periodStart"`
	PeriodEnd   string  `json:"periodEnd"`
	DueDate     string  `json:"dueDate"`
	Notes       *string `json:"notes"`
	TenantID    *int64  `json:"tenantId"`
}

func (h *InvoiceHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateInvoiceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	tenantID, err := auth.ResolveTenantForCreate(r, req.TenantID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Fetch user's profile_id & tenant's PPN config
	var profileID *int64
	var userTenantID int64
	var ppnEnabled bool
	var tenantPpnRate float64
	err = h.Pool.QueryRow(r.Context(), `
		SELECT u.profile_id, u.tenant_id, COALESCE(t.ppn_enabled, false), COALESCE(t.ppn_rate, 11)
		FROM pppoe_users u
		JOIN tenants t ON t.id = u.tenant_id
		WHERE u.id = $1
	`, req.UserID).Scan(&profileID, &userTenantID, &ppnEnabled, &tenantPpnRate)
	if err != nil || userTenantID != *tenantID {
		writeError(w, http.StatusBadRequest, "user not found in this tenant")
		return
	}

	subtotal := req.Amount
	ppnRate := 0.0
	ppnAmount := 0.0
	if ppnEnabled && tenantPpnRate > 0 {
		ppnRate = tenantPpnRate
		ppnAmount = math.Round(subtotal * ppnRate / 100)
	}
	totalAmount := subtotal + ppnAmount

	now := time.Now()
	invNum := fmt.Sprintf("INV-%04d%02d-%d-%d-%04d", now.Year(), now.Month(), *tenantID, req.UserID, rand.Intn(9000)+1000)

	var invoiceID int64
	err = h.Pool.QueryRow(r.Context(), `
		INSERT INTO invoices (
			invoice_number, tenant_id, user_id, profile_id, subtotal, ppn_rate, ppn_amount, amount, status,
			period_start, period_end, due_date, notes, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'UNPAID', $9, $10, $11, $12, now(), now())
		RETURNING id
	`, invNum, *tenantID, req.UserID, profileID, subtotal, ppnRate, ppnAmount, totalAmount, req.PeriodStart, req.PeriodEnd, req.DueDate, req.Notes).Scan(&invoiceID)

	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	row := h.Pool.QueryRow(r.Context(), invoiceListQuery+" WHERE i.id = $1", invoiceID)
	result, err := scanInvoice(row)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, result)
}

type PayInvoiceRequest struct {
	PaymentMethod    string `json:"paymentMethod"`
	PaymentReference string `json:"paymentReference"`
	Notes            string `json:"notes"`
}

func (h *InvoiceHandler) Pay(w http.ResponseWriter, r *http.Request) {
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

	var req PayInvoiceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if req.PaymentMethod == "" {
		req.PaymentMethod = "CASH"
	}

	var tenantID int64
	if scope != nil {
		tenantID = *scope
	} else {
		err = h.Pool.QueryRow(r.Context(), `SELECT tenant_id FROM invoices WHERE id = $1`, id).Scan(&tenantID)
		if err != nil {
			writeError(w, http.StatusNotFound, "invoice not found")
			return
		}
	}

	svc := billing.NewService(h.Pool)
	if err := svc.MarkInvoicePaid(r.Context(), id, tenantID, req.PaymentMethod, req.PaymentReference, req.Notes); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	row := h.Pool.QueryRow(r.Context(), invoiceListQuery+" WHERE i.id = $1", id)
	result, err := scanInvoice(row)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (h *InvoiceHandler) Cancel(w http.ResponseWriter, r *http.Request) {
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

	query := `UPDATE invoices SET status = 'CANCELLED', updated_at = now() WHERE id = $1`
	args := []interface{}{id}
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
		writeError(w, http.StatusNotFound, "invoice not found")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "invoice cancelled"})
}

func (h *InvoiceHandler) GenerateBatch(w http.ResponseWriter, r *http.Request) {
	svc := billing.NewService(h.Pool)
	count, err := svc.GenerateAnniversaryInvoices(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message": fmt.Sprintf("%d invoices generated successfully", count),
		"count":   count,
	})
}

func (h *InvoiceHandler) CheckOverdue(w http.ResponseWriter, r *http.Request) {
	svc := billing.NewService(h.Pool)
	count, err := svc.CheckOverdueAndAutoIsolate(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message": fmt.Sprintf("%d overdue users checked and isolated", count),
		"count":   count,
	})
}

type BillingSettings struct {
	AutoIsolirEnabled bool    `json:"autoIsolirEnabled"`
	IsolirGraceDays   int     `json:"isolirGraceDays"`
	IsolirPool        *string `json:"isolirPool"`
	PortalServerIP    *string `json:"portalServerIP"`
}

func (h *InvoiceHandler) GetSettings(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	tenantID := int64(1)
	if scope != nil {
		tenantID = *scope
	}

	var s BillingSettings
	err = h.Pool.QueryRow(r.Context(), `
		SELECT COALESCE(auto_isolir_enabled, true), COALESCE(isolir_grace_days, 0), isolir_pool, portal_server_ip
		FROM tenants WHERE id = $1
	`, tenantID).Scan(&s.AutoIsolirEnabled, &s.IsolirGraceDays, &s.IsolirPool, &s.PortalServerIP)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, s)
}

func (h *InvoiceHandler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	tenantID := int64(1)
	if scope != nil {
		tenantID = *scope
	}

	var s BillingSettings
	if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	_, err = h.Pool.Exec(r.Context(), `
		UPDATE tenants SET auto_isolir_enabled = $1, isolir_grace_days = $2, isolir_pool = $3, portal_server_ip = $4, updated_at = now()
		WHERE id = $5
	`, s.AutoIsolirEnabled, s.IsolirGraceDays, s.IsolirPool, s.PortalServerIP, tenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, s)
}

func (h *InvoiceHandler) SyncIsolirRules(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	tenantID := int64(1)
	if scope != nil {
		tenantID = *scope
	}

	var portalServerIP *string
	var isolirPool *string
	err = h.Pool.QueryRow(r.Context(), "SELECT portal_server_ip, isolir_pool FROM tenants WHERE id=$1", tenantID).
		Scan(&portalServerIP, &isolirPool)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch tenant settings: "+err.Error())
		return
	}

	if portalServerIP == nil || *portalServerIP == "" {
		writeError(w, http.StatusBadRequest, "Alamat IP Server Portal belum diisi di Pengaturan Billing")
		return
	}

	srcRange := ""
	if isolirPool != nil && *isolirPool != "" {
		var rangeStart, rangeEnd string
		err := h.Pool.QueryRow(r.Context(), "SELECT range_start, range_end FROM ip_pools WHERE name=$1 AND tenant_id=$2", *isolirPool, tenantID).
			Scan(&rangeStart, &rangeEnd)
		if err == nil {
			if rangeEnd != "" && rangeEnd != rangeStart {
				srcRange = fmt.Sprintf("%s-%s", rangeStart, rangeEnd)
			} else {
				srcRange = rangeStart
			}
		}
	}

	rows, err := h.Pool.Query(r.Context(), "SELECT ip_address, api_username, api_password, api_port FROM nas WHERE tenant_id=$1 AND enabled=true", tenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch NAS: "+err.Error())
		return
	}
	defer rows.Close()

	updatedNASCount := 0
	var syncErrors []string
	for rows.Next() {
		var nas models.NAS
		if err := rows.Scan(&nas.IPAddress, &nas.APIUsername, &nas.APIPassword, &nas.APIPort); err != nil {
			continue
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
		if err := mkClient.ConfigureIsolirRules(*portalServerIP, srcRange); err != nil {
			syncErrors = append(syncErrors, fmt.Sprintf("%s: %v", nas.IPAddress, err))
		} else {
			updatedNASCount++
		}
	}

	if len(syncErrors) > 0 && updatedNASCount == 0 {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Gagal sinkronisasi ke MikroTik: %v", syncErrors))
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":  true,
		"message":  fmt.Sprintf("Rule isolir berhasil diterapkan ke %d router MikroTik", updatedNASCount),
		"nasCount": updatedNASCount,
		"errors":   syncErrors,
	})
}

// PublicIsolatedInfo provides unpaid invoice & isolation details for landing page (no auth required)
func (h *InvoiceHandler) PublicIsolatedInfo(w http.ResponseWriter, r *http.Request) {
	cid := strings.TrimSpace(r.URL.Query().Get("cid"))

	// Never trust an IP from the query string or X-Forwarded-For: either would
	// let anyone look up any customer by IP. X-Real-IP is overwritten by our
	// nginx with the real peer address; otherwise use the TCP peer.
	var ip string
	if cid == "" {
		ip = strings.TrimSpace(r.Header.Get("X-Real-IP"))
		if ip == "" {
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err == nil {
				ip = host
			} else {
				ip = r.RemoteAddr
			}
		}
	}

	if cid == "" && ip == "" {
		writeError(w, http.StatusBadRequest, "cid or ip parameter required")
		return
	}

	type IsolatedInfoResponse struct {
		Username       string           `json:"username"`
		FullName       string           `json:"fullName"`
		CustomerStatus string           `json:"customerStatus"`
		ProfileName    string           `json:"profileName"`
		TotalUnpaid    float64          `json:"totalUnpaid"`
		Invoices       []models.Invoice `json:"invoices"`
	}

	var resp IsolatedInfoResponse
	var userID int64
	var userTenantID int64

	var userQuery string
	var userArg interface{}
	if cid != "" {
		userQuery = `
			SELECT u.id, u.tenant_id, u.username, COALESCE(u.full_name, u.username), COALESCE(u.customer_status, 'Active'), COALESCE(p.name, '')
			FROM pppoe_users u
			LEFT JOIN pppoe_profiles p ON p.id = u.profile_id
			WHERE u.username = $1 LIMIT 1
		`
		userArg = cid
	} else {
		userQuery = `
			SELECT u.id, u.tenant_id, u.username, COALESCE(u.full_name, u.username), COALESCE(u.customer_status, 'Active'), COALESCE(p.name, '')
			FROM pppoe_users u
			LEFT JOIN pppoe_profiles p ON p.id = u.profile_id
			WHERE u.framed_ip_address = $1 OR u.ip_address = $1 LIMIT 1
		`
		userArg = ip
	}

	err := h.Pool.QueryRow(r.Context(), userQuery, userArg).Scan(
		&userID, &userTenantID, &resp.Username, &resp.FullName, &resp.CustomerStatus, &resp.ProfileName,
	)
	if err != nil {
		writeError(w, http.StatusNotFound, "pelanggan tidak ditemukan")
		return
	}

	resp.FullName = maskName(resp.FullName)

	// Fetch unpaid/overdue invoices
	invRows, err := h.Pool.Query(r.Context(), invoiceListQuery+" WHERE i.user_id = $1 AND i.status IN ('UNPAID', 'OVERDUE') ORDER BY i.due_date ASC", userID)
	if err == nil {
		defer invRows.Close()
		for invRows.Next() {
			inv, err := scanInvoice(invRows)
			if err == nil {
				// Public page: send only what the customer needs to pay.
				inv.CustomerName = maskName(inv.CustomerName)
				inv.PhoneNumber = nil
				inv.Notes = nil
				inv.PaymentReference = nil
				inv.TenantTaxID = nil
				resp.Invoices = append(resp.Invoices, inv)
				resp.TotalUnpaid += inv.Amount
			}
		}
	}

	writeJSON(w, http.StatusOK, resp)
}

// maskName keeps the first two letters of each word and hides the rest
// ("Budi Santoso" -> "Bu*** Sa***"), enough for a customer to recognise
// their own account without exposing full names on a public endpoint.
func maskName(name string) string {
	words := strings.Fields(name)
	for i, w := range words {
		rs := []rune(w)
		if len(rs) <= 2 {
			continue
		}
		words[i] = string(rs[:2]) + "***"
	}
	return strings.Join(words, " ")
}
