package payment

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"radius/backend/internal/models"
)

type XenditDriver struct{}

func (d *XenditDriver) GetPaymentChannels(ctx context.Context, cfg *models.PaymentGatewayConfig, amount float64) ([]models.PaymentChannel, error) {
	channels := []models.PaymentChannel{
		{
			Code:        "xendit_checkout",
			Name:        "Pembayaran Online Xendit (QRIS, VA Bank, E-Wallet, Retail)",
			Group:       "Xendit Checkout",
			FeeFlat:     0,
			FeePercent:  0,
			TotalFee:    0,
			TotalAmount: amount,
			Active:      true,
		},
	}
	return channels, nil
}

func (d *XenditDriver) CreateTransaction(ctx context.Context, cfg *models.PaymentGatewayConfig, inv *models.Invoice, channelCode string) (*models.PaymentTransactionResponse, error) {
	custName := inv.CustomerName
	if custName == "" {
		custName = inv.Username
	}

	payload := map[string]interface{}{
		"external_id":      inv.InvoiceNumber,
		"amount":           int64(inv.Amount),
		"payer_email":      fmt.Sprintf("%s@onebit.local", inv.Username),
		"description":      fmt.Sprintf("Tagihan Internet #%s (%s)", inv.InvoiceNumber, inv.ProfileName),
		"invoice_duration": 86400,
	}

	if redirectURL, ok := ctx.Value("redirect_url").(string); ok && redirectURL != "" {
		payload["success_redirect_url"] = redirectURL
		payload["failure_redirect_url"] = redirectURL
	}

	jsonBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	reqURL := "https://api.xendit.co/v2/invoices"
	req, err := http.NewRequestWithContext(ctx, "POST", reqURL, bytes.NewBuffer(jsonBytes))
	if err != nil {
		return nil, err
	}

	authString := base64.StdEncoding.EncodeToString([]byte(strings.TrimSpace(cfg.APIKey) + ":"))
	req.Header.Set("Authorization", "Basic "+authString)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("xendit connection failed: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)

	var xenditRes struct {
		ID         string  `json:"id"`
		ExternalID string  `json:"external_id"`
		InvoiceURL string  `json:"invoice_url"`
		Status     string  `json:"status"`
		Amount     float64 `json:"amount"`
		ExpiryDate string  `json:"expiry_date"`
	}

	if err := json.Unmarshal(bodyBytes, &xenditRes); err != nil || xenditRes.InvoiceURL == "" {
		return nil, fmt.Errorf("xendit error: %s", string(bodyBytes))
	}

	return &models.PaymentTransactionResponse{
		Success:       true,
		Message:       "Invoice Xendit berhasil dibuat",
		InvoiceNumber: inv.InvoiceNumber,
		Reference:     xenditRes.ID,
		Provider:      "xendit",
		PaymentMethod: "xendit_checkout",
		PayCode:       "",
		CheckoutURL:   xenditRes.InvoiceURL,
		BaseAmount:    inv.Amount,
		Fee:           0,
		TotalAmount:   inv.Amount,
		ExpiresAt:     xenditRes.ExpiryDate,
		Instructions:  []string{"Selesaikan pembayaran melalui halaman resmi Xendit."},
	}, nil
}

func (d *XenditDriver) VerifyWebhook(r *http.Request, cfg *models.PaymentGatewayConfig, body []byte) (*WebhookResult, error) {
	callbackToken := r.Header.Get("x-callback-token")
	if cfg.CallbackToken == "" {
		return nil, fmt.Errorf("xendit callback token is not configured")
	}
	if subtle.ConstantTimeCompare([]byte(callbackToken), []byte(cfg.CallbackToken)) != 1 {
		return nil, fmt.Errorf("invalid xendit callback token")
	}

	var payload struct {
		ID             string  `json:"id"`
		ExternalID     string  `json:"external_id"`
		Status         string  `json:"status"` // PAID, EXPIRED, SETTLED
		PaidAt         string  `json:"paid_at"`
		PaymentChannel string  `json:"payment_channel"`
		PaymentMethod  string  `json:"payment_method"`
		Amount         float64 `json:"amount"`
	}

	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}

	status := "UNPAID"
	if payload.Status == "PAID" || payload.Status == "SETTLED" {
		status = "PAID"
	} else if payload.Status == "EXPIRED" {
		status = "EXPIRED"
	}

	method := payload.PaymentMethod
	if method == "" {
		method = payload.PaymentChannel
	}

	paidTime := time.Now()
	if t, err := time.Parse(time.RFC3339, payload.PaidAt); err == nil {
		paidTime = t
	}

	return &WebhookResult{
		InvoiceNumber: payload.ExternalID,
		Reference:     payload.ID,
		Status:        status,
		PaidAt:        paidTime,
		PaymentMethod: method,
		Amount:        payload.Amount,
	}, nil
}
