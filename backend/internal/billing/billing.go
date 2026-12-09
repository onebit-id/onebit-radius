package billing

import (
	"context"
	"fmt"
	"log"
	"math"
	"math/rand"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/mikrotik"
	"radius/backend/internal/radiusclient"
)

type Service struct {
	Pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{Pool: pool}
}

// KickUserSession attempts to disconnect an active user session using RADIUS CoA,
// with automatic fallback to MikroTik RouterOS API.
func (s *Service) KickUserSession(ctx context.Context, tenantID int64, username string) error {
	var (
		framedIP  *string
		sessionID *string
		nasIP     *string
		secret    *string
		apiUser   *string
		apiPass   *string
		apiPort   *int
	)

	query := `
		SELECT u.framed_ip_address, u.acct_session_id, n.ip_address, n.secret, n.api_username, n.api_password, n.api_port
		FROM pppoe_users u
		LEFT JOIN pppoe_profiles p ON p.id = u.profile_id
		LEFT JOIN nas n ON n.id = p.nas_id
		WHERE u.username = $1 AND u.tenant_id = $2
	`
	err := s.Pool.QueryRow(ctx, query, username, tenantID).Scan(
		&framedIP, &sessionID, &nasIP, &secret, &apiUser, &apiPass, &apiPort,
	)
	if err != nil {
		return fmt.Errorf("user %s not found: %w", username, err)
	}

	if nasIP == nil || *nasIP == "" {
		// If NAS is not explicitly linked to profile, try to find NAS by tenant
		var fallbackIP, fallbackSecret string
		var fallbackUser, fallbackPass *string
		var fallbackPort *int
		errNas := s.Pool.QueryRow(ctx, `SELECT ip_address, secret, api_username, api_password, api_port FROM nas WHERE tenant_id = $1 AND enabled = true LIMIT 1`, tenantID).
			Scan(&fallbackIP, &fallbackSecret, &fallbackUser, &fallbackPass, &fallbackPort)
		if errNas == nil {
			nasIP = &fallbackIP
			secret = &fallbackSecret
			apiUser = fallbackUser
			apiPass = fallbackPass
			apiPort = fallbackPort
		}
	}

	if nasIP == nil || *nasIP == "" {
		log.Printf("kick-session: no NAS found for user %s (tenant %d)", username, tenantID)
		return nil
	}

	fIP := ""
	if framedIP != nil {
		fIP = *framedIP
	}
	sID := ""
	if sessionID != nil {
		sID = *sessionID
	}
	sec := ""
	if secret != nil {
		sec = *secret
	}

	// 1. Try RADIUS RFC 3576 Disconnect-Request (UDP port 3799)
	coaErr := radiusclient.SendDisconnectRequest(ctx, radiusclient.DisconnectOptions{
		NASIP:     *nasIP,
		CoAPort:   3799,
		Secret:    sec,
		Username:  username,
		FramedIP:  fIP,
		SessionID: sID,
		Timeout:   1500 * time.Millisecond,
	})

	if coaErr == nil {
		log.Printf("kick-session: successfully disconnected %s on NAS %s via RADIUS CoA", username, *nasIP)
		return nil
	}

	log.Printf("kick-session: CoA failed for %s on %s (%v), attempting MikroTik API fallback", username, *nasIP, coaErr)

	// 2. Fallback to MikroTik API
	if apiUser != nil && *apiUser != "" && apiPass != nil {
		port := 8728
		if apiPort != nil && *apiPort > 0 {
			port = *apiPort
		}
		mtClient := mikrotik.NewClient(*nasIP, port, *apiUser, *apiPass)
		if err := mtClient.RemoveActiveSession(username); err != nil {
			log.Printf("kick-session: MikroTik API fallback also failed for %s: %v", username, err)
			return fmt.Errorf("both CoA and MikroTik API kick failed: CoA: %v, API: %w", coaErr, err)
		}
		log.Printf("kick-session: successfully disconnected %s via MikroTik API", username)
		return nil
	}

	return coaErr
}

// GenerateAnniversaryInvoices scans for active users and generates their recurring monthly invoice.
func (s *Service) GenerateAnniversaryInvoices(ctx context.Context) (int, error) {
	now := time.Now()
	currentYear, currentMonth, _ := now.Date()

	rows, err := s.Pool.Query(ctx, `
		SELECT u.id, u.tenant_id, u.username, COALESCE(u.full_name, u.username), u.profile_id, COALESCE(p.price, 0), u.activated_at, COALESCE(u.billing_due_day, 1),
		       COALESCE(t.ppn_enabled, false), COALESCE(t.ppn_rate, 11)
		FROM pppoe_users u
		JOIN pppoe_profiles p ON p.id = u.profile_id
		JOIN tenants t ON t.id = u.tenant_id
		WHERE u.enabled = true AND u.customer_status IN ('Active', 'Isolated')
	`)
	if err != nil {
		return 0, fmt.Errorf("failed to query users for billing: %w", err)
	}
	defer rows.Close()

	type UserBill struct {
		ID          int64
		TenantID    int64
		Username    string
		FullName    string
		ProfileID   int64
		Price       float64
		ActivatedAt time.Time
		DueDay      int
		PpnEnabled  bool
		PpnRate     float64
	}

	var users []UserBill
	for rows.Next() {
		var ub UserBill
		if err := rows.Scan(&ub.ID, &ub.TenantID, &ub.Username, &ub.FullName, &ub.ProfileID, &ub.Price, &ub.ActivatedAt, &ub.DueDay, &ub.PpnEnabled, &ub.PpnRate); err != nil {
			continue
		}
		users = append(users, ub)
	}

	count := 0
	for _, u := range users {
		dueDay := u.DueDay
		if dueDay < 1 {
			dueDay = 1
		}
		if dueDay > 28 {
			dueDay = 28
		}

		periodStart := time.Date(currentYear, currentMonth, dueDay, 0, 0, 0, 0, time.Local)
		periodEnd := periodStart.AddDate(0, 1, -1)
		dueDate := periodStart

		// Check if invoice already exists for this user and period
		var exists bool
		err := s.Pool.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM invoices
				WHERE user_id = $1 AND period_start = $2 AND status != 'CANCELLED'
			)
		`, u.ID, periodStart.Format("2006-01-02")).Scan(&exists)

		if err != nil || exists {
			continue
		}

		invNum := fmt.Sprintf("INV-%04d%02d-%d-%d-%04d", currentYear, currentMonth, u.TenantID, u.ID, rand.Intn(9000)+1000)

		subtotal := u.Price
		ppnRate := 0.0
		ppnAmount := 0.0
		if u.PpnEnabled && u.PpnRate > 0 {
			ppnRate = u.PpnRate
			ppnAmount = math.Round(subtotal * ppnRate / 100)
		}
		totalAmount := subtotal + ppnAmount

		_, err = s.Pool.Exec(ctx, `
			INSERT INTO invoices (
				invoice_number, tenant_id, user_id, profile_id, subtotal, ppn_rate, ppn_amount, amount, status,
				period_start, period_end, due_date, source, created_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'UNPAID', $9, $10, $11, 'auto', now(), now())
		`, invNum, u.TenantID, u.ID, u.ProfileID, subtotal, ppnRate, ppnAmount, totalAmount,
			periodStart.Format("2006-01-02"), periodEnd.Format("2006-01-02"), dueDate.Format("2006-01-02"))

		if err == nil {
			count++
			log.Printf("billing: generated invoice %s for %s (subtotal: %.2f, ppn: %.2f, total: %.2f)", invNum, u.Username, subtotal, ppnAmount, totalAmount)
		}
	}

	return count, nil
}

// CheckOverdueAndAutoIsolate checks for unpaid invoices that have exceeded due date + grace days,
// sets invoice to OVERDUE, sets customer_status to Isolated, and kicks active session.
func (s *Service) CheckOverdueAndAutoIsolate(ctx context.Context) (int, error) {
	query := `
		SELECT i.id, i.tenant_id, i.user_id, u.username, u.customer_status, COALESCE(t.isolir_grace_days, 0)
		FROM invoices i
		JOIN pppoe_users u ON u.id = i.user_id
		JOIN tenants t ON t.id = i.tenant_id
		WHERE i.status = 'UNPAID'
		  AND i.due_date + (COALESCE(t.isolir_grace_days, 0) * interval '1 day') < CURRENT_DATE
		  AND COALESCE(t.auto_isolir_enabled, true) = true
		  AND COALESCE(u.auto_isolate, true) = true
		  AND u.customer_status = 'Active'
	`
	rows, err := s.Pool.Query(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("failed to query overdue invoices: %w", err)
	}
	defer rows.Close()

	type OverdueItem struct {
		InvoiceID      int64
		TenantID       int64
		UserID         int64
		Username       string
		CustomerStatus string
		GraceDays      int
	}

	var items []OverdueItem
	for rows.Next() {
		var it OverdueItem
		if err := rows.Scan(&it.InvoiceID, &it.TenantID, &it.UserID, &it.Username, &it.CustomerStatus, &it.GraceDays); err != nil {
			continue
		}
		items = append(items, it)
	}

	isolatedCount := 0
	for _, it := range items {
		// Mark invoice as OVERDUE
		_, _ = s.Pool.Exec(ctx, `UPDATE invoices SET status='OVERDUE', updated_at=now() WHERE id=$1`, it.InvoiceID)

		// Set user status to Isolated
		_, err = s.Pool.Exec(ctx, `UPDATE pppoe_users SET customer_status='Isolated', updated_at=now() WHERE id=$1`, it.UserID)
		if err == nil {
			isolatedCount++
			log.Printf("billing: user %s (tenant %d) auto-isolated due to overdue invoice %d", it.Username, it.TenantID, it.InvoiceID)
			// Kick session so user is forced to re-authenticate and gets ISOLIR address-list
			go func(tID int64, uname string) {
				kickCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = s.KickUserSession(kickCtx, tID, uname)
			}(it.TenantID, it.Username)
		}
	}

	return isolatedCount, nil
}

// MarkInvoicePaid marks an invoice as PAID, and if all pending invoices are resolved, restores customer status to Active.
func (s *Service) MarkInvoicePaid(ctx context.Context, invoiceID, tenantID int64, paymentMethod, reference, notes string) error {
	var userID int64
	var username string
	var currentStatus string
	var userCustomerStatus string

	err := s.Pool.QueryRow(ctx, `
		SELECT i.user_id, u.username, i.status, u.customer_status
		FROM invoices i
		JOIN pppoe_users u ON u.id = i.user_id
		WHERE i.id = $1 AND i.tenant_id = $2
	`, invoiceID, tenantID).Scan(&userID, &username, &currentStatus, &userCustomerStatus)

	if err != nil {
		return fmt.Errorf("invoice not found: %w", err)
	}

	if currentStatus == "PAID" {
		return fmt.Errorf("invoice is already paid")
	}

	// Update invoice to PAID
	_, err = s.Pool.Exec(ctx, `
		UPDATE invoices
		SET status='PAID', paid_at=now(), payment_method=$1, payment_reference=$2, notes=$3, updated_at=now()
		WHERE id=$4 AND tenant_id=$5
	`, paymentMethod, reference, notes, invoiceID, tenantID)
	if err != nil {
		return fmt.Errorf("failed to update invoice: %w", err)
	}

	// Check if user has any remaining UNPAID or OVERDUE invoices
	var remainingUnpaid int
	err = s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM invoices
		WHERE user_id = $1 AND tenant_id = $2 AND status IN ('UNPAID', 'OVERDUE')
	`, userID, tenantID).Scan(&remainingUnpaid)

	if err == nil && remainingUnpaid == 0 && userCustomerStatus == "Isolated" {
		// Restore user to Active
		_, _ = s.Pool.Exec(ctx, `UPDATE pppoe_users SET customer_status='Active', updated_at=now() WHERE id=$1`, userID)
		log.Printf("billing: restored user %s to Active after full invoice settlement", username)

		// Kick session so user is re-authenticated with normal internet access
		go func(tID int64, uname string) {
			kickCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = s.KickUserSession(kickCtx, tID, uname)
		}(tenantID, username)
	}

	return nil
}
