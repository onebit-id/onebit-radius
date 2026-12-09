package payment

import (
	"context"
	"net/http"
	"time"

	"radius/backend/internal/models"
)

type WebhookResult struct {
	InvoiceNumber string
	Reference     string
	Status        string // "PAID", "FAILED", "EXPIRED"
	PaidAt        time.Time
	PaymentMethod string
	Amount        float64
}

type GatewayDriver interface {
	CreateTransaction(ctx context.Context, cfg *models.PaymentGatewayConfig, inv *models.Invoice, channelCode string) (*models.PaymentTransactionResponse, error)
	GetPaymentChannels(ctx context.Context, cfg *models.PaymentGatewayConfig, amount float64) ([]models.PaymentChannel, error)
	VerifyWebhook(r *http.Request, cfg *models.PaymentGatewayConfig, body []byte) (*WebhookResult, error)
}
