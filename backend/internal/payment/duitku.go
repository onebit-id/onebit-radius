package payment

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"radius/backend/internal/models"
)

type DuitkuDriver struct{}

func (d *DuitkuDriver) getBaseURL(isProduction bool) string {
	if isProduction {
		return "https://passport.duitku.com/webapi/api/merchant/v2/inquiry"
	}
	return "https://sandbox.duitku.com/webapi/api/merchant/v2/inquiry"
}

func (d *DuitkuDriver) generateSignature(merchantCode, merchantRef string, amount int, apiKey string) string {
	raw := fmt.Sprintf("%s%s%d%s", merchantCode, merchantRef, amount, apiKey)
	hasher := md5.New()
	hasher.Write([]byte(raw))
	return hex.EncodeToString(hasher.Sum(nil))
}

func (d *DuitkuDriver) GetPaymentChannels(ctx context.Context, cfg *models.PaymentGatewayConfig, amount float64) ([]models.PaymentChannel, error) {
	channels := []models.PaymentChannel{
		{Code: "SP", Name: "QRIS (ShopeePay, GoPay, Dana, LinkAja)", Group: "QRIS", FeeFlat: 0, FeePercent: 0.7, TotalFee: amount * 0.007, TotalAmount: amount + (amount * 0.007), Active: true},
		{Code: "BC", Name: "BCA Virtual Account", Group: "Virtual Account", FeeFlat: 4000, FeePercent: 0, TotalFee: 4000, TotalAmount: amount + 4000, Active: true},
		{Code: "I1", Name: "BNI Virtual Account", Group: "Virtual Account", FeeFlat: 3000, FeePercent: 0, TotalFee: 3000, TotalAmount: amount + 3000, Active: true},
		{Code: "BR", Name: "BRI Virtual Account", Group: "Virtual Account", FeeFlat: 3000, FeePercent: 0, TotalFee: 3000, TotalAmount: amount + 3000, Active: true},
		{Code: "M2", Name: "Mandiri Virtual Account", Group: "Virtual Account", FeeFlat: 4000, FeePercent: 0, TotalFee: 4000, TotalAmount: amount + 4000, Active: true},
	}
	return channels, nil
}

func (d *DuitkuDriver) CreateTransaction(ctx context.Context, cfg *models.PaymentGatewayConfig, inv *models.Invoice, channelCode string) (*models.PaymentTransactionResponse, error) {
	if channelCode == "" {
		channelCode = "SP"
	}
	amountInt := int(inv.Amount)
	merchantCode := strings.TrimSpace(cfg.MerchantCode)
	apiKey := strings.TrimSpace(cfg.APIKey)
	signature := d.generateSignature(merchantCode, inv.InvoiceNumber, amountInt, apiKey)

	custName := inv.CustomerName
	if custName == "" {
		custName = inv.Username
	}

	payload := map[string]interface{}{
		"merchantCode":    merchantCode,
		"paymentAmount":   amountInt,
		"paymentMethod":   channelCode,
		"merchantOrderId": inv.InvoiceNumber,
		"productDetails":  fmt.Sprintf("Tagihan %s", inv.ProfileName),
		"email":           fmt.Sprintf("%s@onebit.local", inv.Username),
		"customerVaName":  custName,
		"callbackUrl":     "",
		"returnUrl":       "",
		"signature":       signature,
		"expiryPeriod":    1440, // 24 hours
	}

	jsonBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	reqURL := d.getBaseURL(cfg.IsProduction)
	req, err := http.NewRequestWithContext(ctx, "POST", reqURL, bytes.NewBuffer(jsonBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("duitku connection failed: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)

	var duitkuRes struct {
		StatusCode    string `json:"statusCode"`
		StatusMessage string `json:"statusMessage"`
		PaymentURL    string `json:"paymentUrl"`
		VaNumber      string `json:"vaNumber"`
		QRString      string `json:"qrString"`
		Reference     string `json:"reference"`
		Amount        string `json:"amount"`
	}

	if err := json.Unmarshal(bodyBytes, &duitkuRes); err != nil || duitkuRes.StatusCode != "00" {
		return nil, fmt.Errorf("duitku error: %s (%s)", duitkuRes.StatusMessage, string(bodyBytes))
	}

	payCode := duitkuRes.VaNumber
	if payCode == "" {
		payCode = duitkuRes.QRString
	}

	return &models.PaymentTransactionResponse{
		Success:       true,
		Message:       "Transaksi Duitku berhasil dibuat",
		InvoiceNumber: inv.InvoiceNumber,
		Reference:     duitkuRes.Reference,
		Provider:      "duitku",
		PaymentMethod: channelCode,
		PayCode:       payCode,
		CheckoutURL:   duitkuRes.PaymentURL,
		BaseAmount:    inv.Amount,
		Fee:           0,
		TotalAmount:   inv.Amount,
		ExpiresAt:     time.Now().Add(24 * time.Hour).Format("2006-01-02 15:04:05"),
		Instructions:  []string{"Selesaikan pembayaran melalui Virtual Account atau QRIS yang tersedia."},
	}, nil
}

func (d *DuitkuDriver) VerifyWebhook(r *http.Request, cfg *models.PaymentGatewayConfig, body []byte) (*WebhookResult, error) {
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("duitku api key is not configured")
	}

	// Duitku posts application/x-www-form-urlencoded; read only the body,
	// never the URL query string.
	merchantCode := r.PostFormValue("merchantCode")
	amount := r.PostFormValue("amount")
	merchantOrderID := r.PostFormValue("merchantOrderId")
	signature := r.PostFormValue("signature")
	resultCode := r.PostFormValue("resultCode")
	reference := r.PostFormValue("reference")

	expectedSigRaw := merchantCode + amount + merchantOrderID + cfg.APIKey
	hasher := md5.New()
	hasher.Write([]byte(expectedSigRaw))
	expectedSig := hex.EncodeToString(hasher.Sum(nil))

	if subtle.ConstantTimeCompare([]byte(strings.ToLower(signature)), []byte(expectedSig)) != 1 {
		return nil, fmt.Errorf("invalid duitku signature")
	}

	paidAmount, _ := strconv.ParseFloat(amount, 64)

	status := "UNPAID"
	if resultCode == "00" {
		status = "PAID"
	} else {
		status = "FAILED"
	}

	return &WebhookResult{
		InvoiceNumber: merchantOrderID,
		Reference:     reference,
		Status:        status,
		PaidAt:        time.Now(),
		PaymentMethod: "duitku",
		Amount:        paidAmount,
	}, nil
}
