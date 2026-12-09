package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/models"
	"radius/backend/internal/payment"
)

type PaymentGatewayHandler struct {
	Pool *pgxpool.Pool
}

func (h *PaymentGatewayHandler) ListConfigs(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	tenantID := int64(1)
	if scope != nil {
		tenantID = *scope
	}

	rows, err := h.Pool.Query(r.Context(), `
		SELECT id, tenant_id, provider, is_active, is_production,
		       merchant_code, api_key, private_key, client_key,
		       fee_borne_by, callback_token,
		       to_char(created_at, 'YYYY-MM-DD HH24:MI:SS'),
		       to_char(updated_at, 'YYYY-MM-DD HH24:MI:SS')
		FROM payment_gateway_configs
		WHERE tenant_id = $1
		ORDER BY id
	`, tenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	configsMap := make(map[string]models.PaymentGatewayConfig)
	for rows.Next() {
		var c models.PaymentGatewayConfig
		if err := rows.Scan(
			&c.ID, &c.TenantID, &c.Provider, &c.IsActive, &c.IsProduction,
			&c.MerchantCode, &c.APIKey, &c.PrivateKey, &c.ClientKey,
			&c.FeeBorneBy, &c.CallbackToken,
			&c.CreatedAt, &c.UpdatedAt,
		); err == nil {
			configsMap[c.Provider] = c
		}
	}

	// Always ensure all 4 standard providers exist in response
	providers := []string{"tripay", "midtrans", "xendit", "duitku"}
	result := []models.PaymentGatewayConfig{}

	scheme := "https"
	if r.TLS == nil && !isSecureHeader(r) {
		scheme = "http"
	}
	baseURL := fmt.Sprintf("%s://%s", scheme, r.Host)

	for _, p := range providers {
		if c, exists := configsMap[p]; exists {
			c.WebhookURL = fmt.Sprintf("%s/api/public/webhook/%s", baseURL, p)
			result = append(result, c)
		} else {
			result = append(result, models.PaymentGatewayConfig{
				TenantID:     tenantID,
				Provider:     p,
				IsActive:     false,
				IsProduction: false,
				FeeBorneBy:   "customer",
				WebhookURL:   fmt.Sprintf("%s/api/public/webhook/%s", baseURL, p),
			})
		}
	}

	writeJSON(w, http.StatusOK, result)
}

func isSecureHeader(r *http.Request) bool {
	return r.Header.Get("X-Forwarded-Proto") == "https"
}

func (h *PaymentGatewayHandler) UpdateConfig(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	if provider == "" {
		writeError(w, http.StatusBadRequest, "provider parameter required")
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

	var req models.PaymentGatewayConfig
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if req.FeeBorneBy == "" {
		req.FeeBorneBy = "customer"
	}
	req.MerchantCode = strings.TrimSpace(req.MerchantCode)
	req.APIKey = strings.TrimSpace(req.APIKey)
	req.PrivateKey = strings.TrimSpace(req.PrivateKey)
	req.ClientKey = strings.TrimSpace(req.ClientKey)
	req.CallbackToken = strings.TrimSpace(req.CallbackToken)

	// If activating this provider, deactivate other providers for this tenant
	if req.IsActive {
		_, _ = h.Pool.Exec(r.Context(), `
			UPDATE payment_gateway_configs SET is_active = false, updated_at = now()
			WHERE tenant_id = $1 AND provider != $2
		`, tenantID, provider)
	}

	query := `
		INSERT INTO payment_gateway_configs (
			tenant_id, provider, is_active, is_production,
			merchant_code, api_key, private_key, client_key,
			fee_borne_by, callback_token, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now(), now())
		ON CONFLICT (tenant_id, provider) DO UPDATE SET
			is_active = EXCLUDED.is_active,
			is_production = EXCLUDED.is_production,
			merchant_code = EXCLUDED.merchant_code,
			api_key = EXCLUDED.api_key,
			private_key = EXCLUDED.private_key,
			client_key = EXCLUDED.client_key,
			fee_borne_by = EXCLUDED.fee_borne_by,
			callback_token = EXCLUDED.callback_token,
			updated_at = now()
		RETURNING id
	`

	err = h.Pool.QueryRow(r.Context(), query,
		tenantID, provider, req.IsActive, req.IsProduction,
		req.MerchantCode, req.APIKey, req.PrivateKey, req.ClientKey,
		req.FeeBorneBy, req.CallbackToken,
	).Scan(&req.ID)

	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	req.TenantID = tenantID
	req.Provider = provider
	writeJSON(w, http.StatusOK, req)
}

func (h *PaymentGatewayHandler) GetPublicPaymentChannels(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	invID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid invoice id")
		return
	}

	var tenantID int64
	var amount float64
	var status string
	err = h.Pool.QueryRow(r.Context(), `
		SELECT tenant_id, amount, status FROM invoices WHERE id = $1
	`, invID).Scan(&tenantID, &amount, &status)
	if err != nil {
		writeError(w, http.StatusNotFound, "invoice not found")
		return
	}

	if status == "PAID" {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status":   "PAID",
			"message":  "Tagihan sudah lunas",
			"channels": []models.PaymentChannel{},
		})
		return
	}

	mgr := payment.NewManager(h.Pool)
	cfg, driver, err := mgr.GetActiveConfig(r.Context(), tenantID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Metode pembayaran online belum diaktifkan oleh pengelola jaringan.")
		return
	}

	channels, err := driver.GetPaymentChannels(r.Context(), cfg, amount)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat channel pembayaran: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"provider":   cfg.Provider,
		"feeBorneBy": cfg.FeeBorneBy,
		"channels":   channels,
	})
}

type CreatePGPaymentRequest struct {
	ChannelCode string `json:"channelCode"` // e.g. "QRIS", "BCAVA", "qris", "bca_va"
	RedirectURL string `json:"redirectUrl"`
}

func (h *PaymentGatewayHandler) CreatePublicPayment(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	invID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid invoice id")
		return
	}

	var req CreatePGPaymentRequest
	_ = json.NewDecoder(r.Body).Decode(&req)

	var inv models.Invoice
	var pgProvider, pgRef, pgPayCode, pgCheckoutURL *string
	var pgFee, pgTotalAmount *float64
	var pgExpiredAt *time.Time

	err = h.Pool.QueryRow(r.Context(), `
		SELECT i.id, i.invoice_number, i.tenant_id, i.user_id, u.username, COALESCE(u.full_name, u.username), u.phone_number,
		       i.profile_id, COALESCE(p.name, ''), i.amount, i.status,
		       i.pg_provider, i.pg_reference, i.pg_pay_code, i.pg_checkout_url,
		       i.pg_fee, i.pg_total_amount, i.pg_expired_at
		FROM invoices i
		JOIN pppoe_users u ON u.id = i.user_id
		LEFT JOIN pppoe_profiles p ON p.id = i.profile_id
		WHERE i.id = $1
	`, invID).Scan(
		&inv.ID, &inv.InvoiceNumber, &inv.TenantID, &inv.UserID, &inv.Username,
		&inv.CustomerName, &inv.PhoneNumber, &inv.ProfileID, &inv.ProfileName,
		&inv.Amount, &inv.Status,
		&pgProvider, &pgRef, &pgPayCode, &pgCheckoutURL,
		&pgFee, &pgTotalAmount, &pgExpiredAt,
	)
	if err != nil {
		writeError(w, http.StatusNotFound, "invoice not found")
		return
	}

	if inv.Status == "PAID" {
		writeError(w, http.StatusBadRequest, "Invoice sudah lunas")
		return
	}

	mgr := payment.NewManager(h.Pool)
	cfg, driver, err := mgr.GetActiveConfig(r.Context(), inv.TenantID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Payment Gateway belum diaktifkan: "+err.Error())
		return
	}

	// Reuse existing active checkout if available and not expired
	if pgCheckoutURL != nil && *pgCheckoutURL != "" && pgExpiredAt != nil && pgExpiredAt.After(time.Now()) && pgProvider != nil && *pgProvider == cfg.Provider {
		ref := ""
		if pgRef != nil {
			ref = *pgRef
		}
		payCode := ""
		if pgPayCode != nil {
			payCode = *pgPayCode
		}
		fee := 0.0
		if pgFee != nil {
			fee = *pgFee
		}
		total := inv.Amount
		if pgTotalAmount != nil {
			total = *pgTotalAmount
		}
		writeJSON(w, http.StatusOK, &models.PaymentTransactionResponse{
			Success:       true,
			Message:       "Tautan pembayaran aktif ditemukan",
			InvoiceNumber: inv.InvoiceNumber,
			Reference:     ref,
			Provider:      *pgProvider,
			PaymentMethod: "xendit_checkout",
			PayCode:       payCode,
			CheckoutURL:   *pgCheckoutURL,
			BaseAmount:    inv.Amount,
			Fee:           fee,
			TotalAmount:   total,
			ExpiresAt:     pgExpiredAt.Format(time.RFC3339),
			Instructions:  []string{"Selesaikan pembayaran melalui halaman resmi pembayaran."},
		})
		return
	}

	ctx := r.Context()
	if req.RedirectURL != "" {
		ctx = context.WithValue(ctx, "redirect_url", req.RedirectURL)
	}

	pgResp, err := driver.CreateTransaction(ctx, cfg, &inv, req.ChannelCode)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Update invoice with PG details
	_, _ = h.Pool.Exec(r.Context(), `
		UPDATE invoices
		SET pg_provider = $1, pg_reference = $2, pg_pay_code = $3, pg_checkout_url = $4,
		    pg_fee = $5, pg_total_amount = $6, pg_expired_at = now() + interval '24 hours',
		    updated_at = now()
		WHERE id = $7
	`, pgResp.Provider, pgResp.Reference, pgResp.PayCode, pgResp.CheckoutURL, pgResp.Fee, pgResp.TotalAmount, inv.ID)

	writeJSON(w, http.StatusOK, pgResp)
}

func (h *PaymentGatewayHandler) CheckStatus(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	invID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid invoice id")
		return
	}

	var status string
	var paidAt *string
	var method *string
	err = h.Pool.QueryRow(r.Context(), `
		SELECT status, to_char(paid_at, 'YYYY-MM-DD HH24:MI:SS'), payment_method
		FROM invoices WHERE id = $1
	`, invID).Scan(&status, &paidAt, &method)
	if err != nil {
		writeError(w, http.StatusNotFound, "invoice not found")
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"invoiceId":     invID,
		"status":        status,
		"isPaid":        status == "PAID",
		"paidAt":        paidAt,
		"paymentMethod": method,
	})
}

func (h *PaymentGatewayHandler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	if provider == "" {
		http.Error(w, "provider required", http.StatusBadRequest)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "cannot read request body", http.StatusBadRequest)
		return
	}

	mgr := payment.NewManager(h.Pool)
	driver, err := mgr.GetDriver(provider)
	if err != nil {
		http.Error(w, "unsupported provider", http.StatusBadRequest)
		return
	}

	// Restore the body so form-encoded callbacks (Duitku) can be parsed.
	r.Body = io.NopCloser(bytes.NewReader(body))

	// 1. Read the invoice number from the one field the provider's driver
	// signs and settles. Peeking a different field than the driver uses
	// would let a request be verified with tenant A's key while settling
	// tenant B's invoice.
	var peek struct {
		MerchantRef string `json:"merchant_ref"` // Tripay
		OrderID     string `json:"order_id"`     // Midtrans
		ExternalID  string `json:"external_id"`  // Xendit
	}
	_ = json.Unmarshal(body, &peek)

	var invoiceNum string
	switch provider {
	case "tripay":
		invoiceNum = peek.MerchantRef
	case "midtrans":
		invoiceNum = peek.OrderID
	case "xendit":
		invoiceNum = peek.ExternalID
	case "duitku":
		invoiceNum = r.PostFormValue("merchantOrderId")
	}

	if invoiceNum == "" {
		log.Printf("webhook %s: cannot detect invoice number in payload", provider)
		http.Error(w, "cannot detect invoice number", http.StatusBadRequest)
		return
	}

	// 2. Lookup invoice and its tenant
	var tenantID int64
	err = h.Pool.QueryRow(r.Context(), `SELECT tenant_id FROM invoices WHERE invoice_number = $1`, invoiceNum).Scan(&tenantID)
	if err != nil {
		log.Printf("webhook %s: invoice %s not found", provider, invoiceNum)
		http.Error(w, "invalid webhook", http.StatusBadRequest)
		return
	}

	// 3. Lookup tenant's active config for this provider
	var cfg models.PaymentGatewayConfig
	err = h.Pool.QueryRow(r.Context(), `
		SELECT id, tenant_id, provider, is_active, is_production,
		       merchant_code, api_key, private_key, client_key,
		       fee_borne_by, callback_token
		FROM payment_gateway_configs
		WHERE tenant_id = $1 AND provider = $2 AND is_active = true
	`, tenantID, provider).Scan(
		&cfg.ID, &cfg.TenantID, &cfg.Provider, &cfg.IsActive, &cfg.IsProduction,
		&cfg.MerchantCode, &cfg.APIKey, &cfg.PrivateKey, &cfg.ClientKey,
		&cfg.FeeBorneBy, &cfg.CallbackToken,
	)
	if err != nil {
		log.Printf("webhook %s: active config for tenant %d not found", provider, tenantID)
		http.Error(w, "invalid webhook", http.StatusBadRequest)
		return
	}

	// 4. Verify signature and parse webhook payload
	res, err := driver.VerifyWebhook(r, &cfg, body)
	if err != nil {
		log.Printf("webhook %s: signature verification failed for %s: %v", provider, invoiceNum, err)
		http.Error(w, "invalid webhook", http.StatusBadRequest)
		return
	}
	if res.InvoiceNumber != invoiceNum {
		log.Printf("webhook %s: invoice mismatch (peek=%s, signed=%s)", provider, invoiceNum, res.InvoiceNumber)
		http.Error(w, "invalid webhook", http.StatusBadRequest)
		return
	}

	// 5. Process successful payment (un-isolir + RADIUS CoA kick)
	if err := mgr.ProcessWebhookSuccess(r.Context(), cfg.TenantID, res); err != nil {
		log.Printf("webhook %s: failed to process payment success for %s: %v", provider, invoiceNum, err)
		http.Error(w, "internal processing error", http.StatusInternalServerError)
		return
	}

	log.Printf("webhook %s: invoice %s successfully settled (Status=%s, Method=%s)", provider, res.InvoiceNumber, res.Status, res.PaymentMethod)

	// Return standard 200 response to payment gateway
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Webhook processed successfully",
	})
}
