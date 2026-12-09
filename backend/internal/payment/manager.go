package payment

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"radius/backend/internal/billing"
	"radius/backend/internal/models"
)

type Manager struct {
	Pool *pgxpool.Pool
}

func NewManager(pool *pgxpool.Pool) *Manager {
	return &Manager{Pool: pool}
}

func (m *Manager) GetDriver(provider string) (GatewayDriver, error) {
	switch provider {
	case "tripay":
		return &TripayDriver{}, nil
	case "midtrans":
		return &MidtransDriver{}, nil
	case "xendit":
		return &XenditDriver{}, nil
	case "duitku":
		return &DuitkuDriver{}, nil
	default:
		return nil, fmt.Errorf("unsupported payment gateway provider: %s", provider)
	}
}

func (m *Manager) GetActiveConfig(ctx context.Context, tenantID int64) (*models.PaymentGatewayConfig, GatewayDriver, error) {
	var cfg models.PaymentGatewayConfig
	err := m.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, provider, is_active, is_production,
		       merchant_code, api_key, private_key, client_key,
		       fee_borne_by, callback_token,
		       to_char(created_at, 'YYYY-MM-DD HH24:MI:SS'),
		       to_char(updated_at, 'YYYY-MM-DD HH24:MI:SS')
		FROM payment_gateway_configs
		WHERE tenant_id = $1 AND is_active = true
		ORDER BY id DESC LIMIT 1
	`, tenantID).Scan(
		&cfg.ID, &cfg.TenantID, &cfg.Provider, &cfg.IsActive, &cfg.IsProduction,
		&cfg.MerchantCode, &cfg.APIKey, &cfg.PrivateKey, &cfg.ClientKey,
		&cfg.FeeBorneBy, &cfg.CallbackToken,
		&cfg.CreatedAt, &cfg.UpdatedAt,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("no active payment gateway configured for this tenant")
	}

	driver, err := m.GetDriver(cfg.Provider)
	if err != nil {
		return nil, nil, err
	}

	return &cfg, driver, nil
}

// ProcessWebhookSuccess settles the invoice named in a verified webhook.
// configTenantID is the tenant whose gateway credentials verified the
// webhook; the invoice must belong to that same tenant.
func (m *Manager) ProcessWebhookSuccess(ctx context.Context, configTenantID int64, res *WebhookResult) error {
	if res.Status != "PAID" {
		return nil
	}

	// 1. Find invoice by invoice_number, scoped to the verifying tenant
	var invID int64
	var tenantID int64
	var status string
	var amount float64
	err := m.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, status, amount::float8 FROM invoices
		WHERE invoice_number = $1 AND tenant_id = $2
	`, res.InvoiceNumber, configTenantID).Scan(&invID, &tenantID, &status, &amount)
	if err != nil {
		return fmt.Errorf("invoice %s not found for tenant %d: %w", res.InvoiceNumber, configTenantID, err)
	}

	if status == "PAID" {
		return nil // Already settled
	}

	// The gateway must report at least the invoice amount (fees may be added on top).
	if res.Amount+1 < amount {
		return fmt.Errorf("invoice %s: paid amount %.2f is below invoice amount %.2f", res.InvoiceNumber, res.Amount, amount)
	}

	// 2. Mark invoice as paid
	billingSvc := billing.NewService(m.Pool)
	notes := fmt.Sprintf("Paid via %s (Ref: %s)", res.PaymentMethod, res.Reference)
	return billingSvc.MarkInvoicePaid(ctx, invID, tenantID, res.PaymentMethod, res.Reference, notes)
}
