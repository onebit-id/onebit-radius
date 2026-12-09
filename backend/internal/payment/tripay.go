package payment

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"radius/backend/internal/models"
)

type TripayDriver struct{}

func (d *TripayDriver) getBaseURL(isProduction bool) string {
	if isProduction {
		return "https://tripay.co.id/api"
	}
	return "https://tripay.co.id/api-sandbox"
}

func (d *TripayDriver) generateSignature(merchantCode, merchantRef string, amount int, privateKey string) string {
	payload := fmt.Sprintf("%s%s%d", merchantCode, merchantRef, amount)
	h := hmac.New(sha256.New, []byte(privateKey))
	h.Write([]byte(payload))
	return hex.EncodeToString(h.Sum(nil))
}

func (d *TripayDriver) GetPaymentChannels(ctx context.Context, cfg *models.PaymentGatewayConfig, amount float64) ([]models.PaymentChannel, error) {
	apiKey := strings.TrimSpace(cfg.APIKey)
	reqURL := d.getBaseURL(cfg.IsProduction) + "/merchant/payment-channel"
	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		// Fallback to standard default Tripay channels if API request fails (e.g. offline/testing)
		return d.defaultChannels(amount, cfg.FeeBorneBy), nil
	}
	defer resp.Body.Close()

	var tripayResp struct {
		Success bool `json:"success"`
		Data    []struct {
			Code   string `json:"code"`
			Name   string `json:"name"`
			Group  string `json:"group"`
			Active bool   `json:"active"`
			Fee    struct {
				Flat    float64 `json:"flat"`
				Percent float64 `json:"percent"`
			} `json:"fee_customer"`
			FeeMerchant struct {
				Flat    float64 `json:"flat"`
				Percent float64 `json:"percent"`
			} `json:"fee_merchant"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&tripayResp); err != nil || !tripayResp.Success {
		return d.defaultChannels(amount, cfg.FeeBorneBy), nil
	}

	channels := []models.PaymentChannel{}
	for _, c := range tripayResp.Data {
		if !c.Active {
			continue
		}
		flatFee := c.Fee.Flat
		pctFee := c.Fee.Percent
		if cfg.FeeBorneBy == "merchant" {
			flatFee = c.FeeMerchant.Flat
			pctFee = c.FeeMerchant.Percent
		}
		calcFee := flatFee + (amount * pctFee / 100)
		totalAmount := amount
		if cfg.FeeBorneBy == "customer" {
			totalAmount = amount + calcFee
		}

		channels = append(channels, models.PaymentChannel{
			Code:        c.Code,
			Name:        c.Name,
			Group:       c.Group,
			FeeFlat:     flatFee,
			FeePercent:  pctFee,
			TotalFee:    calcFee,
			TotalAmount: totalAmount,
			Active:      c.Active,
		})
	}

	if len(channels) == 0 {
		return d.defaultChannels(amount, cfg.FeeBorneBy), nil
	}
	return channels, nil
}

func (d *TripayDriver) defaultChannels(amount float64, feeBorneBy string) []models.PaymentChannel {
	defs := []struct {
		code, name, group string
		flat, percent     float64
	}{
		{"QRIS", "QRIS (GoPay, OVO, Dana, ShopeePay, BCA, LinkAja)", "QRIS", 750, 0.7},
		{"BCAVA", "BCA Virtual Account", "Virtual Account", 4250, 0},
		{"BNIVA", "BNI Virtual Account", "Virtual Account", 3500, 0},
		{"BRIVA", "BRI Virtual Account", "Virtual Account", 3500, 0},
		{"MANDIRIVA", "Mandiri Virtual Account", "Virtual Account", 3500, 0},
		{"PERMATAVA", "Permata Virtual Account", "Virtual Account", 3500, 0},
	}

	channels := []models.PaymentChannel{}
	for _, d := range defs {
		calcFee := d.flat + (amount * d.percent / 100)
		total := amount
		if feeBorneBy == "customer" {
			total = amount + calcFee
		}
		channels = append(channels, models.PaymentChannel{
			Code:        d.code,
			Name:        d.name,
			Group:       d.group,
			FeeFlat:     d.flat,
			FeePercent:  d.percent,
			TotalFee:    calcFee,
			TotalAmount: total,
			Active:      true,
		})
	}
	return channels
}

func (d *TripayDriver) CreateTransaction(ctx context.Context, cfg *models.PaymentGatewayConfig, inv *models.Invoice, channelCode string) (*models.PaymentTransactionResponse, error) {
	if channelCode == "" {
		channelCode = "QRIS"
	}
	amountInt := int(inv.Amount)
	merchantCode := strings.TrimSpace(cfg.MerchantCode)
	apiKey := strings.TrimSpace(cfg.APIKey)
	privateKey := strings.TrimSpace(cfg.PrivateKey)

	signature := d.generateSignature(merchantCode, inv.InvoiceNumber, amountInt, privateKey)

	orderItems := []map[string]interface{}{
		{
			"name":     fmt.Sprintf("Tagihan Internet (%s)", inv.ProfileName),
			"price":    amountInt,
			"quantity": 1,
		},
	}

	custName := strings.TrimSpace(inv.CustomerName)
	if custName == "" {
		custName = strings.TrimSpace(inv.Username)
	}
	custPhone := "08123456789"
	if inv.PhoneNumber != nil && strings.TrimSpace(*inv.PhoneNumber) != "" {
		custPhone = strings.TrimSpace(*inv.PhoneNumber)
	}

	expiryTime := time.Now().Add(24 * time.Hour).Unix()

	payload := map[string]interface{}{
		"method":         channelCode,
		"merchant_ref":   inv.InvoiceNumber,
		"amount":         amountInt,
		"customer_name":  custName,
		"customer_email": fmt.Sprintf("%s@onebit.local", inv.Username),
		"customer_phone": custPhone,
		"order_items":    orderItems,
		"expired_time":   expiryTime,
		"signature":      signature,
	}

	jsonBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	reqURL := d.getBaseURL(cfg.IsProduction) + "/transaction/create"
	req, err := http.NewRequestWithContext(ctx, "POST", reqURL, bytes.NewBuffer(jsonBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tripay connection failed: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)

	var tripayRes struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Data    struct {
			Reference     string  `json:"reference"`
			MerchantRef   string  `json:"merchant_ref"`
			PaymentMethod string  `json:"payment_name"`
			PaymentName   string  `json:"payment_name"`
			PayCode       string  `json:"pay_code"`
			PayURL        string  `json:"pay_url"`
			QRString      string  `json:"qr_string"`
			QRURL         string  `json:"qr_url"`
			Amount        float64 `json:"amount"`
			FeeMerchant   float64 `json:"fee_merchant"`
			FeeCustomer   float64 `json:"fee_customer"`
			TotalAmount   float64 `json:"amount_received"`
			CheckoutURL   string  `json:"checkout_url"`
			Status        string  `json:"status"`
			ExpiredTime   int64   `json:"expired_time"`
			Instructions  []struct {
				Title string   `json:"title"`
				Steps []string `json:"steps"`
			} `json:"instructions"`
		} `json:"data"`
	}

	if err := json.Unmarshal(bodyBytes, &tripayRes); err != nil || !tripayRes.Success {
		errMsg := tripayRes.Message
		if errMsg == "" {
			errMsg = string(bodyBytes)
		}
		if strings.Contains(strings.ToLower(errMsg), "invalid api key") {
			envMode := "Sandbox (Development)"
			if cfg.IsProduction {
				envMode = "Production (Live)"
			}
			return nil, fmt.Errorf("tripay error: Invalid API Key. Pastikan API Key sesuai dengan mode '%s' di menu Pengaturan Payment Gateway dan tidak ada typo", envMode)
		}
		return nil, fmt.Errorf("tripay error: %s", errMsg)
	}

	payCode := tripayRes.Data.PayCode
	if payCode == "" {
		payCode = tripayRes.Data.QRString
	}

	fee := tripayRes.Data.FeeCustomer
	if cfg.FeeBorneBy == "merchant" {
		fee = tripayRes.Data.FeeMerchant
	}

	expDate := time.Unix(tripayRes.Data.ExpiredTime, 0).Format("2006-01-02 15:04:05")

	steps := []string{}
	for _, inst := range tripayRes.Data.Instructions {
		for _, s := range inst.Steps {
			steps = append(steps, s)
		}
	}

	return &models.PaymentTransactionResponse{
		Success:       true,
		Message:       "Transaksi online berhasil dibuat",
		InvoiceNumber: inv.InvoiceNumber,
		Reference:     tripayRes.Data.Reference,
		Provider:      "tripay",
		PaymentMethod: tripayRes.Data.PaymentMethod,
		PayCode:       payCode,
		QRImageURL:    tripayRes.Data.QRURL,
		CheckoutURL:   tripayRes.Data.CheckoutURL,
		BaseAmount:    inv.Amount,
		Fee:           fee,
		TotalAmount:   tripayRes.Data.TotalAmount,
		ExpiresAt:     expDate,
		Instructions:  steps,
	}, nil
}

func (d *TripayDriver) VerifyWebhook(r *http.Request, cfg *models.PaymentGatewayConfig, body []byte) (*WebhookResult, error) {
	sigHeader := r.Header.Get("X-Callback-Signature")
	eventHeader := r.Header.Get("X-Callback-Event")

	if eventHeader != "payment_status" {
		return nil, fmt.Errorf("unsupported callback event: %s", eventHeader)
	}

	privateKey := strings.TrimSpace(cfg.PrivateKey)
	if privateKey == "" {
		return nil, fmt.Errorf("tripay private key is not configured")
	}
	h := hmac.New(sha256.New, []byte(privateKey))
	h.Write(body)
	expectedSig := hex.EncodeToString(h.Sum(nil))

	if !hmac.Equal([]byte(sigHeader), []byte(expectedSig)) {
		return nil, fmt.Errorf("invalid tripay signature")
	}

	var payload struct {
		Reference     string  `json:"reference"`
		MerchantRef   string  `json:"merchant_ref"`
		PaymentMethod string  `json:"payment_method"`
		Status        string  `json:"status"` // PAID, EXPIRED, FAILED
		PaidAt        int64   `json:"paid_at"`
		TotalAmount   float64 `json:"total_amount"`
	}

	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}

	paidTime := time.Now()
	if payload.PaidAt > 0 {
		paidTime = time.Unix(payload.PaidAt, 0)
	}

	return &WebhookResult{
		InvoiceNumber: payload.MerchantRef,
		Reference:     payload.Reference,
		Status:        strings.ToUpper(payload.Status),
		PaidAt:        paidTime,
		PaymentMethod: payload.PaymentMethod,
		Amount:        payload.TotalAmount,
	}, nil
}
