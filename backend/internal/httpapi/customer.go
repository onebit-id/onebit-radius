package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/models"
)

type CustomerHandler struct {
	Pool      *pgxpool.Pool
	JWTSecret []byte
}

type CustomerUser struct {
	ID             int64   `json:"id"`
	Username       string  `json:"username"`
	FullName       string  `json:"fullName"`
	Email          string  `json:"email"`
	PhoneNumber    string  `json:"phoneNumber"`
	Address        string  `json:"address"`
	ProfileID      *int64  `json:"profileId"`
	ProfileName    string  `json:"profileName"`
	Price          float64 `json:"price"`
	RateLimit      string  `json:"rateLimit"`
	IPAddress      *string `json:"ipAddress"`
	Status         string  `json:"status"`         // Online/Offline
	CustomerStatus string  `json:"customerStatus"` // Active/Isolated
	BillingDueDay  int     `json:"billingDueDay"`
	TenantID       int64   `json:"tenantId"`
	TenantName     string  `json:"tenantName"`
	Role           string  `json:"role"`           // "customer"
}

type CustomerDashboardResponse struct {
	Customer       CustomerUser       `json:"customer"`
	TotalUnpaid    float64            `json:"totalUnpaid"`
	UnpaidCount    int                `json:"unpaidCount"`
	UnpaidInvoices []models.Invoice   `json:"unpaidInvoices"`
	RecentInvoices []models.Invoice   `json:"recentInvoices"`
	ActiveSession  *ActiveSessionInfo `json:"activeSession"`
	TenantInfo     TenantSummary      `json:"tenantInfo"`
}

type ActiveSessionInfo struct {
	SessionID       string `json:"sessionId"`
	FramedIP        string `json:"framedIp"`
	MACAddress      string `json:"macAddress"`
	StartTime       string `json:"startTime"`
	SessionTimeSec  int64  `json:"sessionTimeSec"`
	UptimeFormatted string `json:"uptimeFormatted"`
	UploadBytes     int64  `json:"uploadBytes"`
	DownloadBytes   int64  `json:"downloadBytes"`
}

type TenantSummary struct {
	Name         string `json:"name"`
	SupportPhone string `json:"supportPhone"`
}

func formatDuration(seconds int64) string {
	days := seconds / 86400
	hours := (seconds % 86400) / 3600
	mins := (seconds % 3600) / 60
	secs := seconds % 60

	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm %ds", hours, mins, secs)
	}
	return fmt.Sprintf("%dm %ds", mins, secs)
}

func (h *CustomerHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username       string `json:"username"`
		Password       string `json:"password"`
		TurnstileToken string `json:"turnstileToken"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "format request JSON tidak valid")
		return
	}
	if err := verifyTurnstile(r.Context(), req.TurnstileToken, extractClientIP(r)); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "Username / ID Pelanggan dan password wajib diisi")
		return
	}

	var u CustomerUser
	var dbPassword string
	var enabled bool
	var tenantStatus string

	err := h.Pool.QueryRow(r.Context(), `
		SELECT u.id, u.username, u.password, COALESCE(u.full_name, u.username),
		       COALESCE(u.email, ''), COALESCE(u.phone_number, ''), COALESCE(u.address, ''),
		       u.profile_id, COALESCE(p.name, '-'), COALESCE(p.price, 0), COALESCE(p.rate_limit, '-'),
		       COALESCE(u.framed_ip_address, u.ip_address), u.status,
		       COALESCE(u.customer_status, 'Active'), COALESCE(u.billing_due_day, 1),
		       u.enabled, u.tenant_id, COALESCE(t.name, 'ONEBIT RADIUS'), COALESCE(t.status, 'Active')
		FROM pppoe_users u
		LEFT JOIN pppoe_profiles p ON p.id = u.profile_id
		LEFT JOIN tenants t ON t.id = u.tenant_id
		WHERE (u.username = $1 OR u.phone_number = $1)
	`, req.Username).Scan(
		&u.ID, &u.Username, &dbPassword, &u.FullName,
		&u.Email, &u.PhoneNumber, &u.Address,
		&u.ProfileID, &u.ProfileName, &u.Price, &u.RateLimit,
		&u.IPAddress, &u.Status,
		&u.CustomerStatus, &u.BillingDueDay,
		&enabled, &u.TenantID, &u.TenantName, &tenantStatus,
	)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Username / ID Pelanggan atau Password salah")
		return
	}

	if !enabled {
		writeError(w, http.StatusForbidden, "Akun pelanggan dinonaktifkan. Silakan hubungi admin.")
		return
	}

	if tenantStatus != "Active" {
		writeError(w, http.StatusForbidden, "Layanan tenant sedang tidak aktif.")
		return
	}

	if req.Password != dbPassword {
		writeError(w, http.StatusUnauthorized, "Username / ID Pelanggan atau Password salah")
		return
	}

	u.Role = "customer"

	token, err := auth.GenerateToken(h.JWTSecret, u.ID, &u.TenantID, "customer")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"token":    token,
		"customer": u,
		"user": map[string]interface{}{
			"id":       u.ID,
			"username": u.Username,
			"name":     u.FullName,
			"role":     "customer",
			"tenantId": u.TenantID,
		},
	})
}

func (h *CustomerHandler) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok || claims.Role != "customer" {
		writeError(w, http.StatusUnauthorized, "tidak memiliki akses sebagai pelanggan")
		return
	}

	var u CustomerUser
	err := h.Pool.QueryRow(r.Context(), `
		SELECT u.id, u.username, COALESCE(u.full_name, u.username),
		       COALESCE(u.email, ''), COALESCE(u.phone_number, ''), COALESCE(u.address, ''),
		       u.profile_id, COALESCE(p.name, '-'), COALESCE(p.price, 0), COALESCE(p.rate_limit, '-'),
		       COALESCE(u.framed_ip_address, u.ip_address), u.status,
		       COALESCE(u.customer_status, 'Active'), COALESCE(u.billing_due_day, 1),
		       u.tenant_id, COALESCE(t.name, 'ONEBIT RADIUS')
		FROM pppoe_users u
		LEFT JOIN pppoe_profiles p ON p.id = u.profile_id
		LEFT JOIN tenants t ON t.id = u.tenant_id
		WHERE u.id = $1 AND u.enabled = true
	`, claims.UserID).Scan(
		&u.ID, &u.Username, &u.FullName,
		&u.Email, &u.PhoneNumber, &u.Address,
		&u.ProfileID, &u.ProfileName, &u.Price, &u.RateLimit,
		&u.IPAddress, &u.Status,
		&u.CustomerStatus, &u.BillingDueDay,
		&u.TenantID, &u.TenantName,
	)
	if err != nil {
		writeError(w, http.StatusNotFound, "data pelanggan tidak ditemukan")
		return
	}
	u.Role = "customer"

	writeJSON(w, http.StatusOK, u)
}

func (h *CustomerHandler) Dashboard(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok || claims.Role != "customer" {
		writeError(w, http.StatusUnauthorized, "tidak memiliki akses sebagai pelanggan")
		return
	}

	var resp CustomerDashboardResponse
	var u CustomerUser
	err := h.Pool.QueryRow(r.Context(), `
		SELECT u.id, u.username, COALESCE(u.full_name, u.username),
		       COALESCE(u.email, ''), COALESCE(u.phone_number, ''), COALESCE(u.address, ''),
		       u.profile_id, COALESCE(p.name, '-'), COALESCE(p.price, 0), COALESCE(p.rate_limit, '-'),
		       COALESCE(u.framed_ip_address, u.ip_address), u.status,
		       COALESCE(u.customer_status, 'Active'), COALESCE(u.billing_due_day, 1),
		       u.tenant_id, COALESCE(t.name, 'ONEBIT RADIUS')
		FROM pppoe_users u
		LEFT JOIN pppoe_profiles p ON p.id = u.profile_id
		LEFT JOIN tenants t ON t.id = u.tenant_id
		WHERE u.id = $1 AND u.enabled = true
	`, claims.UserID).Scan(
		&u.ID, &u.Username, &u.FullName,
		&u.Email, &u.PhoneNumber, &u.Address,
		&u.ProfileID, &u.ProfileName, &u.Price, &u.RateLimit,
		&u.IPAddress, &u.Status,
		&u.CustomerStatus, &u.BillingDueDay,
		&u.TenantID, &u.TenantName,
	)
	if err != nil {
		writeError(w, http.StatusNotFound, "data pelanggan tidak ditemukan")
		return
	}
	u.Role = "customer"
	resp.Customer = u
	resp.TenantInfo = TenantSummary{
		Name:         u.TenantName,
		SupportPhone: "6281234567890",
	}

	// 1. Unpaid invoices
	resp.UnpaidInvoices = []models.Invoice{}
	unpaidRows, err := h.Pool.Query(r.Context(), invoiceListQuery+`
		WHERE i.user_id = $1 AND i.status IN ('UNPAID', 'OVERDUE')
		ORDER BY i.due_date ASC, i.id ASC
	`, claims.UserID)
	if err == nil {
		defer unpaidRows.Close()
		for unpaidRows.Next() {
			inv, err := scanInvoice(unpaidRows)
			if err == nil {
				resp.UnpaidInvoices = append(resp.UnpaidInvoices, inv)
				resp.TotalUnpaid += inv.Amount
			}
		}
	}
	resp.UnpaidCount = len(resp.UnpaidInvoices)

	// 2. Recent invoices (last 5)
	resp.RecentInvoices = []models.Invoice{}
	recentRows, err := h.Pool.Query(r.Context(), invoiceListQuery+`
		WHERE i.user_id = $1
		ORDER BY i.id DESC
		LIMIT 5
	`, claims.UserID)
	if err == nil {
		defer recentRows.Close()
		for recentRows.Next() {
			inv, err := scanInvoice(recentRows)
			if err == nil {
				resp.RecentInvoices = append(resp.RecentInvoices, inv)
			}
		}
	}

	// 3. Active session info from radacct
	var sess ActiveSessionInfo
	var sessionTimeSec int64
	var framedIP, mac string
	var startTime string
	err = h.Pool.QueryRow(r.Context(), `
		SELECT acctsessionid, COALESCE(framedipaddress, ''), COALESCE(callingstationid, ''),
		       to_char(acctstarttime, 'YYYY-MM-DD HH24:MI:SS'),
		       COALESCE(EXTRACT(EPOCH FROM (now() - acctstarttime))::bigint, 0),
		       acctinputoctets, acctoutputoctets
		FROM radacct
		WHERE username = $1 AND acctstoptime IS NULL
		ORDER BY acctstarttime DESC
		LIMIT 1
	`, u.Username).Scan(
		&sess.SessionID, &framedIP, &mac,
		&startTime, &sessionTimeSec,
		&sess.UploadBytes, &sess.DownloadBytes,
	)
	if err == nil {
		sess.FramedIP = framedIP
		sess.MACAddress = mac
		sess.StartTime = startTime
		sess.SessionTimeSec = sessionTimeSec
		sess.UptimeFormatted = formatDuration(sessionTimeSec)
		resp.ActiveSession = &sess
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *CustomerHandler) Invoices(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok || claims.Role != "customer" {
		writeError(w, http.StatusUnauthorized, "tidak memiliki akses sebagai pelanggan")
		return
	}

	statusFilter := r.URL.Query().Get("status")

	query := invoiceListQuery + " WHERE i.user_id = $1"
	args := []interface{}{claims.UserID}

	if statusFilter != "" && statusFilter != "ALL" {
		query += " AND i.status = $2"
		args = append(args, statusFilter)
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

func (h *CustomerHandler) InvoiceDetail(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok || claims.Role != "customer" {
		writeError(w, http.StatusUnauthorized, "tidak memiliki akses sebagai pelanggan")
		return
	}

	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid invoice id")
		return
	}

	query := `
		SELECT i.id, i.invoice_number, i.tenant_id, i.user_id, u.username, COALESCE(u.full_name, u.username), u.phone_number,
		       i.profile_id, COALESCE(p.name, ''),
		       CASE WHEN COALESCE(i.subtotal, 0) > 0 THEN i.subtotal ELSE i.amount END,
		       COALESCE(i.ppn_rate, 0), COALESCE(i.ppn_amount, 0), i.amount, i.status,
		       to_char(i.period_start, 'YYYY-MM-DD'), to_char(i.period_end, 'YYYY-MM-DD'), to_char(i.due_date, 'YYYY-MM-DD'),
		       to_char(i.paid_at, 'YYYY-MM-DD HH24:MI'), i.payment_method, i.payment_reference, i.notes,
		       to_char(i.created_at, 'YYYY-MM-DD HH24:MI'), to_char(i.updated_at, 'YYYY-MM-DD HH24:MI'),
		       t.name, t.brand_name, t.logo, t.address, t.city, t.phone, t.email, t.website, t.tax_id,
		       i.pg_provider, i.pg_reference, i.pg_pay_code, i.pg_checkout_url, i.pg_fee, i.pg_total_amount,
		       to_char(i.pg_expired_at, 'YYYY-MM-DD HH24:MI:SS')
		FROM invoices i
		JOIN pppoe_users u ON u.id = i.user_id
		LEFT JOIN pppoe_profiles p ON p.id = i.profile_id
		LEFT JOIN tenants t ON t.id = i.tenant_id
		WHERE i.id = $1 AND i.user_id = $2
	`

	var inv models.Invoice
	var phone, paidAt, method, ref, notes *string
	var pgProvider, pgRef, pgPayCode, pgCheckoutURL, pgExpiredAt *string
	var pgFee, pgTotalAmount *float64

	err = h.Pool.QueryRow(r.Context(), query, id, claims.UserID).Scan(
		&inv.ID, &inv.InvoiceNumber, &inv.TenantID, &inv.UserID, &inv.Username, &inv.CustomerName, &phone,
		&inv.ProfileID, &inv.ProfileName,
		&inv.Subtotal, &inv.PpnRate, &inv.PpnAmount, &inv.Amount, &inv.Status,
		&inv.PeriodStart, &inv.PeriodEnd, &inv.DueDate,
		&paidAt, &method, &ref, &notes,
		&inv.CreatedAt, &inv.UpdatedAt,
		&inv.TenantName, &inv.TenantBrandName, &inv.TenantLogo, &inv.TenantAddress, &inv.TenantCity,
		&inv.TenantPhone, &inv.TenantEmail, &inv.TenantWebsite, &inv.TenantTaxID,
		&pgProvider, &pgRef, &pgPayCode, &pgCheckoutURL, &pgFee, &pgTotalAmount, &pgExpiredAt,
	)
	if err != nil {
		writeError(w, http.StatusNotFound, "invoice tidak ditemukan")
		return
	}

	inv.PhoneNumber = phone
	inv.PaidAt = paidAt
	inv.PaymentMethod = method
	inv.PaymentReference = ref
	inv.Notes = notes
	inv.PGProvider = pgProvider
	inv.PGReference = pgRef
	inv.PGPayCode = pgPayCode
	inv.PGCheckoutURL = pgCheckoutURL
	inv.PGFee = pgFee
	inv.PGTotalAmount = pgTotalAmount
	inv.PGExpiredAt = pgExpiredAt

	writeJSON(w, http.StatusOK, inv)
}
