package payment

import (
	"bytes"
	"context"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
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

type MidtransDriver struct{}

func (d *MidtransDriver) getBaseURL(isProduction bool) string {
	if isProduction {
		return "https://api.midtrans.com/v2"
	}
	return "https://api.sandbox.midtrans.com/v2"
}

func (d *MidtransDriver) GetPaymentChannels(ctx context.Context, cfg *models.PaymentGatewayConfig, amount float64) ([]models.PaymentChannel, error) {
	channels := []models.PaymentChannel{
		{Code: "qris", Name: "QRIS (GoPay, ShopeePay, Dana, OVO, LinkAja)", Group: "QRIS", FeeFlat: 0, FeePercent: 0.7, TotalFee: amount * 0.007, TotalAmount: amount + (amount * 0.007), Active: true},
		{Code: "bca_va", Name: "BCA Virtual Account", Group: "Virtual Account", FeeFlat: 4000, FeePercent: 0, TotalFee: 4000, TotalAmount: amount + 4000, Active: true},
		{Code: "bni_va", Name: "BNI Virtual Account", Group: "Virtual Account", FeeFlat: 4000, FeePercent: 0, TotalFee: 4000, TotalAmount: amount + 4000, Active: true},
		{Code: "bri_va", Name: "BRI Virtual Account", Group: "Virtual Account", FeeFlat: 4000, FeePercent: 0, TotalFee: 4000, TotalAmount: amount + 4000, Active: true},
		{Code: "permata_va", Name: "Permata Virtual Account", Group: "Virtual Account", FeeFlat: 4000, FeePercent: 0, TotalFee: 4000, TotalAmount: amount + 4000, Active: true},
		{Code: "echannel", Name: "Mandiri Bill Payment", Group: "Virtual Account", FeeFlat: 4000, FeePercent: 0, TotalFee: 4000, TotalAmount: amount + 4000, Active: true},
	}
	return channels, nil
}

func (d *MidtransDriver) CreateTransaction(ctx context.Context, cfg *models.PaymentGatewayConfig, inv *models.Invoice, channelCode string) (*models.PaymentTransactionResponse, error) {
	if channelCode == "" {
		channelCode = "qris"
	}

	amountInt := int64(inv.Amount)
	grossAmount := amountInt

	custName := inv.CustomerName
	if custName == "" {
		custName = inv.Username
	}
	custPhone := "08123456789"
	if inv.PhoneNumber != nil && *inv.PhoneNumber != "" {
		custPhone = *inv.PhoneNumber
	}

	payload := map[string]interface{}{
		"transaction_details": map[string]interface{}{
			"order_id":     inv.InvoiceNumber,
			"gross_amount": grossAmount,
		},
		"customer_details": map[string]interface{}{
			"first_name": custName,
			"email":      fmt.Sprintf("%s@onebit.local", inv.Username),
			"phone":      custPhone,
		},
		"item_details": []map[string]interface{}{
			{
				"id":       fmt.Sprintf("PKG-%d", inv.ID),
				"price":    grossAmount,
				"quantity": 1,
				"name":     fmt.Sprintf("Tagihan %s", inv.ProfileName),
			},
		},
	}

	switch channelCode {
	case "qris":
		payload["payment_type"] = "qris"
		payload["qris"] = map[string]string{"acquirer": "gopay"}
	case "bca_va":
		payload["payment_type"] = "bank_transfer"
		payload["bank_transfer"] = map[string]string{"bank": "bca"}
	case "bni_va":
		payload["payment_type"] = "bank_transfer"
		payload["bank_transfer"] = map[string]string{"bank": "bni"}
	case "bri_va":
		payload["payment_type"] = "bank_transfer"
		payload["bank_transfer"] = map[string]string{"bank": "bri"}
	case "permata_va":
		payload["payment_type"] = "permata"
	case "echannel":
		payload["payment_type"] = "echannel"
		payload["echannel"] = map[string]string{
			"bill_info1": "Tagihan Internet",
			"bill_key":   inv.InvoiceNumber,
		}
	default:
		payload["payment_type"] = "qris"
	}

	jsonBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	reqURL := d.getBaseURL(cfg.IsProduction) + "/charge"
	req, err := http.NewRequestWithContext(ctx, "POST", reqURL, bytes.NewBuffer(jsonBytes))
	if err != nil {
		return nil, err
	}

	authString := base64.StdEncoding.EncodeToString([]byte(strings.TrimSpace(cfg.APIKey) + ":"))
	req.Header.Set("Authorization", "Basic "+authString)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("midtrans connection failed: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)

	var midtransRes struct {
		StatusCode        string `json:"status_code"`
		StatusMessage     string `json:"status_message"`
		TransactionID     string `json:"transaction_id"`
		OrderID           string `json:"order_id"`
		GrossAmount       string `json:"gross_amount"`
		PaymentType       string `json:"payment_type"`
		TransactionStatus string `json:"transaction_status"`
		FraudStatus       string `json:"fraud_status"`
		QRString          string `json:"qr_string"`
		Actions           []struct {
			Name   string `json:"name"`
			Method string `json:"method"`
			URL    string `json:"url"`
		} `json:"actions"`
		VANumbers []struct {
			Bank     string `json:"bank"`
			VANumber string `json:"va_number"`
		} `json:"va_numbers"`
		PermataVANumber string `json:"permata_va_number"`
		BillKey         string `json:"bill_key"`
		BillerCode      string `json:"biller_code"`
	}

	if err := json.Unmarshal(bodyBytes, &midtransRes); err != nil || (midtransRes.StatusCode != "201" && midtransRes.StatusCode != "200") {
		return nil, fmt.Errorf("midtrans error: %s (%s)", midtransRes.StatusMessage, string(bodyBytes))
	}

	payCode := ""
	qrURL := ""
	checkoutURL := ""

	if len(midtransRes.VANumbers) > 0 {
		payCode = midtransRes.VANumbers[0].VANumber
	} else if midtransRes.PermataVANumber != "" {
		payCode = midtransRes.PermataVANumber
	} else if midtransRes.BillKey != "" {
		payCode = fmt.Sprintf("Kode: %s / Biller: %s", midtransRes.BillKey, midtransRes.BillerCode)
	} else if midtransRes.QRString != "" {
		payCode = midtransRes.QRString
	}

	for _, act := range midtransRes.Actions {
		if act.Name == "generate-qr-code" {
			qrURL = act.URL
		} else if act.Name == "deeplink-redirect" {
			checkoutURL = act.URL
		}
	}

	return &models.PaymentTransactionResponse{
		Success:       true,
		Message:       "Transaksi Midtrans berhasil dibuat",
		InvoiceNumber: inv.InvoiceNumber,
		Reference:     midtransRes.TransactionID,
		Provider:      "midtrans",
		PaymentMethod: midtransRes.PaymentType,
		PayCode:       payCode,
		QRImageURL:    qrURL,
		CheckoutURL:   checkoutURL,
		BaseAmount:    inv.Amount,
		Fee:           0,
		TotalAmount:   inv.Amount,
		ExpiresAt:     time.Now().Add(24 * time.Hour).Format("2006-01-02 15:04:05"),
		Instructions:  []string{"Selesaikan pembayaran melalui aplikasi e-wallet atau bank yang dipilih."},
	}, nil
}

func (d *MidtransDriver) VerifyWebhook(r *http.Request, cfg *models.PaymentGatewayConfig, body []byte) (*WebhookResult, error) {
	var payload struct {
		StatusCode        string `json:"status_code"`
		OrderID           string `json:"order_id"`
		GrossAmount       string `json:"gross_amount"`
		SignatureKey      string `json:"signature_key"`
		TransactionStatus string `json:"transaction_status"`
		FraudStatus       string `json:"fraud_status"`
		TransactionID     string `json:"transaction_id"`
		PaymentType       string `json:"payment_type"`
		SettlementTime    string `json:"settlement_time"`
	}

	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}

	if cfg.APIKey == "" {
		return nil, fmt.Errorf("midtrans server key is not configured")
	}

	// Signature verification: SHA512(order_id + status_code + gross_amount + server_key)
	signPayload := payload.OrderID + payload.StatusCode + payload.GrossAmount + cfg.APIKey
	hasher := sha512.New()
	hasher.Write([]byte(signPayload))
	expectedSignature := hex.EncodeToString(hasher.Sum(nil))

	if subtle.ConstantTimeCompare([]byte(strings.ToLower(payload.SignatureKey)), []byte(expectedSignature)) != 1 {
		return nil, fmt.Errorf("invalid midtrans signature")
	}

	isPaid := false
	if payload.TransactionStatus == "settlement" {
		isPaid = true
	} else if payload.TransactionStatus == "capture" && (payload.FraudStatus == "accept" || payload.FraudStatus == "") {
		isPaid = true
	}

	grossAmount, _ := strconv.ParseFloat(payload.GrossAmount, 64)

	status := "UNPAID"
	if isPaid {
		status = "PAID"
	} else if payload.TransactionStatus == "expire" || payload.TransactionStatus == "cancel" {
		status = "EXPIRED"
	}

	return &WebhookResult{
		InvoiceNumber: payload.OrderID,
		Reference:     payload.TransactionID,
		Status:        status,
		PaidAt:        time.Now(),
		PaymentMethod: payload.PaymentType,
		Amount:        grossAmount,
	}, nil
}
