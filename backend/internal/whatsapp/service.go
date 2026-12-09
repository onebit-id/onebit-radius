package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/config"
)

const (
	StatusConnected    = "connected"
	StatusReconnecting = "reconnecting"
	StatusDisconnected = "disconnected"

	maxAttempts            = 5
	maxConsecutiveFailures = 5
	failurePause           = 30 * time.Minute
	banPause               = 24 * time.Hour
	stuckSendingAfter      = 10 * time.Minute
	maxParallelSends       = 5 // concurrent requests into the single GoWA instance

	sendTick    = 5 * time.Second
	statusTick  = time.Minute
	enqueueTick = 5 * time.Minute
)

// ErrAlreadyQueued means the invoice already has a pending/in-flight message.
var ErrAlreadyQueued = errors.New("invoice ini sudah ada di antrean WhatsApp")

type Service struct {
	Pool   *pgxpool.Pool
	Client *Client
	Cfg    config.WhatsAppConfig
}

func NewService(pool *pgxpool.Pool, cfg config.WhatsAppConfig) *Service {
	return &Service{Pool: pool, Client: NewClient(cfg.GowaURL, cfg.GowaBasicAuth), Cfg: cfg}
}

func DeviceIDForTenant(tenantID int64) string { return fmt.Sprintf("tenant-%d", tenantID) }

// ---------------------------------------------------------------------------
// Rate-limit primitives (pure, unit-tested)

// InSendWindow reports whether t (any zone) falls inside [start, end) WIB.
func InSendWindow(t time.Time, startHour, endHour int) bool {
	h := t.In(WIB).Hour()
	return h >= startHour && h < endHour
}

// DayStartWIB is midnight WIB of the day containing t; daily quotas reset there.
func DayStartWIB(t time.Time) time.Time {
	w := t.In(WIB)
	return time.Date(w.Year(), w.Month(), w.Day(), 0, 0, 0, 0, WIB)
}

// NextGap is the wait before the same number may send again.
func NextGap(min, jitter time.Duration, rnd func(int64) int64) time.Duration {
	if jitter <= 0 {
		return min
	}
	return min + time.Duration(rnd(int64(jitter)+1))
}

// RetryBackoff is the delay before retry number `attempts` (1-based).
func RetryBackoff(attempts int) time.Duration {
	switch attempts {
	case 1:
		return time.Minute
	case 2:
		return 5 * time.Minute
	case 3:
		return 30 * time.Minute
	default:
		return 2 * time.Hour
	}
}

// ---------------------------------------------------------------------------
// Tenant device management

// EnsureTenant makes sure the tenant has a tenant_whatsapp row and returns its device id.
func (s *Service) EnsureTenant(ctx context.Context, tenantID int64) (string, error) {
	var deviceID string
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO tenant_whatsapp (tenant_id, device_id) VALUES ($1, $2)
		ON CONFLICT (tenant_id) DO UPDATE SET tenant_id = EXCLUDED.tenant_id
		RETURNING device_id`, tenantID, DeviceIDForTenant(tenantID)).Scan(&deviceID)
	return deviceID, err
}

// RefreshStatus asks GoWA for the device state and stores it.
func (s *Service) RefreshStatus(ctx context.Context, tenantID int64, deviceID string) (string, error) {
	status := StatusDisconnected
	var phone *string
	st, err := s.Client.Status(ctx, deviceID)
	switch {
	case errors.Is(err, ErrDeviceNotFound):
		err = nil
	case err != nil:
		_, _ = s.Pool.Exec(ctx, `UPDATE tenant_whatsapp SET last_error=$2, last_checked_at=now(), updated_at=now() WHERE tenant_id=$1`,
			tenantID, "GoWA tidak bisa dihubungi: "+err.Error())
		return "", err
	case st.IsLoggedIn && st.IsConnected:
		status = StatusConnected
		if d, derr := s.Client.GetDevice(ctx, deviceID); derr == nil {
			if p := devicePhone(d); p != "" {
				phone = &p
			}
		}
	case st.IsLoggedIn:
		status = StatusReconnecting
		_ = s.Client.Reconnect(ctx, deviceID)
	}
	_, dbErr := s.Pool.Exec(ctx, `
		UPDATE tenant_whatsapp
		SET status=$2, phone=COALESCE($3, phone), last_checked_at=now(), updated_at=now(),
		    last_error = CASE WHEN $2 = 'connected' THEN NULL ELSE last_error END
		WHERE tenant_id=$1`, tenantID, status, phone)
	if dbErr != nil {
		return "", dbErr
	}
	return status, err
}

func devicePhone(d Device) string {
	if d.PhoneNumber != "" {
		return d.PhoneNumber
	}
	if i := strings.IndexAny(d.JID, ":@"); i > 0 {
		return d.JID[:i]
	}
	return ""
}

// MarkLoggedOut is called from the webhook when the phone unlinked the device.
func (s *Service) MarkLoggedOut(ctx context.Context, deviceID, reason string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE tenant_whatsapp SET status='disconnected', last_error=$2, updated_at=now() WHERE device_id=$1`,
		deviceID, "WhatsApp logout dari HP: "+reason)
	return err
}

// MarkTemporaryBan pauses a number for a day after WhatsApp flags it.
func (s *Service) MarkTemporaryBan(ctx context.Context, deviceID string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE tenant_whatsapp
		SET next_send_at = now() + make_interval(secs => $2), last_error=$3, updated_at=now()
		WHERE device_id=$1`, deviceID, banPause.Seconds(),
		"Nomor terkena pembatasan sementara oleh WhatsApp; pengiriman dijeda 24 jam.")
	return err
}

// ---------------------------------------------------------------------------
// Queue

// EnqueueManual queues an invoice for sending right away (still rate limited).
func (s *Service) EnqueueManual(ctx context.Context, tenantID, invoiceID int64, createdBy *int64) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO wa_outbox (tenant_id, invoice_id, source, created_by)
		VALUES ($1, $2, 'manual', $3) RETURNING id`, tenantID, invoiceID, createdBy).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return 0, ErrAlreadyQueued
	}
	return id, err
}

// EnqueueDueInvoices queues auto-generated UNPAID invoices whose due date is
// within LeadDays from today (WIB). Each auto invoice is queued only once.
// Spill-over past the daily cap needs no special handling: whatever is not
// sent today simply stays pending and goes out first tomorrow.
func (s *Service) EnqueueDueInvoices(ctx context.Context) (int64, error) {
	today := DayStartWIB(time.Now()).Format("2006-01-02")
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO wa_outbox (tenant_id, invoice_id, source)
		SELECT i.tenant_id, i.id, 'auto'
		FROM invoices i
		JOIN tenant_whatsapp tw ON tw.tenant_id = i.tenant_id AND tw.enabled
		WHERE i.source = 'auto' AND i.status = 'UNPAID'
		  AND i.due_date BETWEEN $1::date AND $1::date + $2::int
		ON CONFLICT DO NOTHING`, today, s.Cfg.LeadDays)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ---------------------------------------------------------------------------
// Worker

// Run blocks, driving the enqueue, status and send loops until ctx ends.
func (s *Service) Run(ctx context.Context) {
	window := "kirim kapan saja"
	if s.Cfg.SendWindow {
		window = fmt.Sprintf("%02d:00-%02d:00 WIB", s.Cfg.SendStartHour, s.Cfg.SendEndHour)
	}
	log.Printf("[whatsapp] worker started (gap %s+%s, %d/jam, %d/hari, %s, H-%d)",
		s.Cfg.MinInterval, s.Cfg.IntervalJitter, s.Cfg.HourlyLimit, s.Cfg.DailyLimit, window, s.Cfg.LeadDays)

	send := time.NewTicker(sendTick)
	status := time.NewTicker(statusTick)
	enqueue := time.NewTicker(enqueueTick)
	defer send.Stop()
	defer status.Stop()
	defer enqueue.Stop()

	s.refreshAll(ctx)
	s.enqueue(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-enqueue.C:
			s.enqueue(ctx)
		case <-status.C:
			s.refreshAll(ctx)
		case <-send.C:
			s.sendTick(ctx)
		}
	}
}

func (s *Service) enqueue(ctx context.Context) {
	if n, err := s.EnqueueDueInvoices(ctx); err != nil {
		log.Printf("[whatsapp] enqueue: %v", err)
	} else if n > 0 {
		log.Printf("[whatsapp] queued %d invoice(s)", n)
	}
}

func (s *Service) refreshAll(ctx context.Context) {
	rows, err := s.Pool.Query(ctx, `SELECT tenant_id, device_id FROM tenant_whatsapp`)
	if err != nil {
		log.Printf("[whatsapp] status: %v", err)
		return
	}
	type dev struct {
		tenantID int64
		deviceID string
	}
	var devs []dev
	for rows.Next() {
		var d dev
		if rows.Scan(&d.tenantID, &d.deviceID) == nil {
			devs = append(devs, d)
		}
	}
	rows.Close()
	for _, d := range devs {
		if _, err := s.RefreshStatus(ctx, d.tenantID, d.deviceID); err != nil {
			log.Printf("[whatsapp] status tenant %d: %v", d.tenantID, err)
		}
	}
}

func (s *Service) sendTick(ctx context.Context) {
	now := time.Now()
	// The send window is per tenant (override) with the env value as default,
	// so the hour check happens in SQL: $4 = env default, $5 = inside hours now.
	inWindow := InSendWindow(now, s.Cfg.SendStartHour, s.Cfg.SendEndHour)
	// Recover rows left in 'sending' by a crash mid-send.
	_, _ = s.Pool.Exec(ctx, `UPDATE wa_outbox SET status='pending', updated_at=now()
		WHERE status='sending' AND updated_at < now() - make_interval(secs => $1)`, stuckSendingAfter.Seconds())

	rows, err := s.Pool.Query(ctx, `
		SELECT tw.tenant_id, tw.device_id
		FROM tenant_whatsapp tw
		WHERE tw.status = 'connected' AND tw.next_send_at <= now()
		  AND (NOT COALESCE(tw.send_window_enabled, $4) OR $5)
		  AND EXISTS (SELECT 1 FROM wa_outbox o
		              WHERE o.tenant_id = tw.tenant_id AND o.status = 'pending' AND o.next_attempt_at <= now()
		                AND (o.source = 'manual' OR tw.enabled))
		  AND (SELECT count(*) FROM wa_outbox o
		       WHERE o.tenant_id = tw.tenant_id AND o.sent_at >= now() - interval '1 hour') < $1
		  AND (SELECT count(*) FROM wa_outbox o
		       WHERE o.tenant_id = tw.tenant_id AND o.sent_at >= $3) < $2`,
		s.Cfg.HourlyLimit, s.Cfg.DailyLimit, DayStartWIB(now), s.Cfg.SendWindow, inWindow)
	if err != nil {
		log.Printf("[whatsapp] send tick: %v", err)
		return
	}
	type dev struct {
		tenantID int64
		deviceID string
	}
	var devs []dev
	for rows.Next() {
		var d dev
		if rows.Scan(&d.tenantID, &d.deviceID) == nil {
			devs = append(devs, d)
		}
	}
	rows.Close()

	sem := make(chan struct{}, maxParallelSends)
	var wg sync.WaitGroup
	for _, d := range devs {
		wg.Add(1)
		sem <- struct{}{}
		go func(d dev) {
			defer wg.Done()
			defer func() { <-sem }()
			s.sendOne(ctx, d.tenantID, d.deviceID)
		}(d)
	}
	wg.Wait()
}

type outboxJob struct {
	id        int64
	invoiceID int64
	source    string
	attempts  int
}

// sendOne sends at most one message for a tenant. The per-number gap is
// claimed atomically on tenant_whatsapp.next_send_at, so it holds even with
// several backend replicas.
func (s *Service) sendOne(ctx context.Context, tenantID int64, deviceID string) {
	gap := NextGap(s.Cfg.MinInterval, s.Cfg.IntervalJitter, rand.Int63n)
	tag, err := s.Pool.Exec(ctx, `
		UPDATE tenant_whatsapp SET next_send_at = now() + make_interval(secs => $2), updated_at=now()
		WHERE tenant_id=$1 AND status='connected' AND next_send_at <= now()`,
		tenantID, gap.Seconds())
	if err != nil || tag.RowsAffected() == 0 {
		return
	}
	releaseSlot := func() {
		_, _ = s.Pool.Exec(ctx, `UPDATE tenant_whatsapp SET next_send_at=now() WHERE tenant_id=$1`, tenantID)
	}

	// Manual sends first, then the nearest due date. The auto-send toggle
	// (tenant_whatsapp.enabled) only gates auto messages: manual "Kirim WA"
	// sends go out whenever the number is connected.
	var job outboxJob
	err = s.Pool.QueryRow(ctx, `
		UPDATE wa_outbox SET status='sending', attempts=attempts+1, updated_at=now()
		WHERE id = (
			SELECT o.id FROM wa_outbox o
			LEFT JOIN invoices i ON i.id = o.invoice_id
			JOIN tenant_whatsapp tw ON tw.tenant_id = o.tenant_id
			WHERE o.tenant_id=$1 AND o.status='pending' AND o.next_attempt_at <= now()
			  AND (o.source = 'manual' OR tw.enabled)
			ORDER BY (o.source = 'manual') DESC, i.due_date ASC NULLS LAST, o.id
			LIMIT 1
			FOR UPDATE OF o SKIP LOCKED)
		RETURNING id, invoice_id, source, attempts`, tenantID).Scan(&job.id, &job.invoiceID, &job.source, &job.attempts)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			log.Printf("[whatsapp] claim tenant %d: %v", tenantID, err)
		}
		releaseSlot()
		return
	}

	msg, phoneRaw, invStatus, err := s.loadInvoice(ctx, tenantID, job.invoiceID)
	if err != nil {
		s.finish(ctx, job, "failed", "", "", "invoice tidak ditemukan: "+err.Error())
		releaseSlot()
		return
	}
	// Don't send a bill that no longer needs paying. Auto reminders only go
	// out for UNPAID; a manual send may also target an OVERDUE invoice.
	if invStatus != "UNPAID" && !(job.source == "manual" && invStatus == "OVERDUE") {
		s.finish(ctx, job, "skipped", "", "", "status invoice "+invStatus)
		releaseSlot()
		return
	}
	phone, err := NormalizePhone(phoneRaw)
	if err != nil {
		s.finish(ctx, job, "failed", phoneRaw, "", "nomor HP pelanggan: "+err.Error())
		releaseSlot()
		return
	}

	sendCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	onWA, err := s.Client.IsOnWhatsApp(sendCtx, deviceID, phone)
	if err == nil && !onWA {
		s.finish(ctx, job, "failed", phone, "", "nomor tidak terdaftar di WhatsApp")
		return
	}
	var msgID string
	if err == nil {
		msgID, err = s.Client.SendText(sendCtx, deviceID, phone, msg.Render())
	}
	if err == nil {
		s.finish(ctx, job, "sent", phone, msgID, "")
		_, _ = s.Pool.Exec(ctx, `UPDATE tenant_whatsapp SET consecutive_failures=0, last_error=NULL WHERE tenant_id=$1`, tenantID)
		return
	}

	log.Printf("[whatsapp] send tenant %d outbox %d: %v", tenantID, job.id, err)
	// If the device dropped, it's not this message's fault: requeue without
	// burning an attempt; the tenant becomes ineligible until reconnected.
	if st, serr := s.RefreshStatus(ctx, tenantID, deviceID); serr == nil && st != StatusConnected {
		_, _ = s.Pool.Exec(ctx, `UPDATE wa_outbox SET status='pending', attempts=attempts-1, last_error=$2, updated_at=now() WHERE id=$1`,
			job.id, "WhatsApp tenant terputus")
		return
	}
	if job.attempts >= maxAttempts {
		s.finish(ctx, job, "failed", phone, "", err.Error())
	} else {
		_, _ = s.Pool.Exec(ctx, `
			UPDATE wa_outbox SET status='pending', phone=$2, last_error=$3,
			       next_attempt_at = now() + make_interval(secs => $4), updated_at=now()
			WHERE id=$1`, job.id, phone, err.Error(), RetryBackoff(job.attempts).Seconds())
	}
	// Circuit breaker: repeated failures pause the whole number for a while.
	_, _ = s.Pool.Exec(ctx, `
		UPDATE tenant_whatsapp
		SET consecutive_failures = consecutive_failures + 1, last_error = $2,
		    next_send_at = CASE WHEN consecutive_failures + 1 >= $3
		                        THEN now() + make_interval(secs => $4) ELSE next_send_at END,
		    updated_at = now()
		WHERE tenant_id=$1`, tenantID, err.Error(), maxConsecutiveFailures, failurePause.Seconds())
}

func (s *Service) finish(ctx context.Context, job outboxJob, status, phone, msgID, lastErr string) {
	_, err := s.Pool.Exec(ctx, `
		UPDATE wa_outbox
		SET status=$2, phone=NULLIF($3, ''), message_id=NULLIF($4, ''), last_error=NULLIF($5, ''),
		    sent_at = CASE WHEN $2 = 'sent' THEN now() ELSE sent_at END, updated_at=now()
		WHERE id=$1`, job.id, status, phone, msgID, lastErr)
	if err != nil {
		log.Printf("[whatsapp] finish outbox %d: %v", job.id, err)
	}
}

func (s *Service) loadInvoice(ctx context.Context, tenantID, invoiceID int64) (InvoiceMessage, string, string, error) {
	var m InvoiceMessage
	var phone *string
	var status string
	err := s.Pool.QueryRow(ctx, `
		SELECT i.status, i.invoice_number, i.amount, i.period_start, i.period_end, i.due_date,
		       COALESCE(NULLIF(u.full_name, ''), u.username), u.phone_number, COALESCE(p.name, ''),
		       COALESCE(NULLIF(t.brand_name, ''), t.name)
		FROM invoices i
		JOIN pppoe_users u ON u.id = i.user_id
		LEFT JOIN pppoe_profiles p ON p.id = i.profile_id
		JOIN tenants t ON t.id = i.tenant_id
		WHERE i.id=$1 AND i.tenant_id=$2`, invoiceID, tenantID).Scan(
		&status, &m.InvoiceNumber, &m.Amount, &m.PeriodStart, &m.PeriodEnd, &m.DueDate,
		&m.CustomerName, &phone, &m.ProfileName, &m.BrandName)
	if err != nil {
		return m, "", "", err
	}
	if s.Cfg.PortalURL != "" {
		m.PortalURL = strings.TrimRight(s.Cfg.PortalURL, "/") + "/invoices"
	}
	p := ""
	if phone != nil {
		p = *phone
	}
	return m, p, status, nil
}

// ---------------------------------------------------------------------------
// Reporting

type TenantState struct {
	Configured   bool    `json:"configured"` // GoWA URL set on the server
	Enabled      bool    `json:"enabled"`
	Status       string  `json:"status"`
	Phone        *string `json:"phone"`
	LastError    *string `json:"lastError"`
	NextSendAt   *string `json:"nextSendAt"`
	PendingCount int     `json:"pendingCount"`
	SentToday    int     `json:"sentToday"`
	SentLastHour int     `json:"sentLastHour"`
	FailedWeek   int     `json:"failedWeek"`
	Limits       Limits  `json:"limits"`
}

type Limits struct {
	MinIntervalSec int  `json:"minIntervalSec"`
	JitterSec      int  `json:"jitterSec"`
	HourlyLimit    int  `json:"hourlyLimit"`
	DailyLimit     int  `json:"dailyLimit"`
	SendWindow     bool `json:"sendWindow"`
	SendStartHour  int  `json:"sendStartHour"`
	SendEndHour    int  `json:"sendEndHour"`
	LeadDays       int  `json:"leadDays"`
}

func (s *Service) Limits() Limits {
	return Limits{
		MinIntervalSec: int(s.Cfg.MinInterval.Seconds()), JitterSec: int(s.Cfg.IntervalJitter.Seconds()),
		HourlyLimit: s.Cfg.HourlyLimit, DailyLimit: s.Cfg.DailyLimit,
		SendWindow: s.Cfg.SendWindow, SendStartHour: s.Cfg.SendStartHour, SendEndHour: s.Cfg.SendEndHour, LeadDays: s.Cfg.LeadDays,
	}
}

func (s *Service) State(ctx context.Context, tenantID int64) (TenantState, error) {
	st := TenantState{Configured: s.Cfg.Enabled(), Status: StatusDisconnected, Limits: s.Limits()}
	err := s.Pool.QueryRow(ctx, `
		SELECT tw.enabled, COALESCE(tw.send_window_enabled, $3), tw.status, tw.phone, tw.last_error,
		       CASE WHEN tw.next_send_at > now() THEN to_char(tw.next_send_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI:SS') END,
		       (SELECT count(*) FROM wa_outbox o WHERE o.tenant_id=tw.tenant_id AND o.status IN ('pending','sending')),
		       (SELECT count(*) FROM wa_outbox o WHERE o.tenant_id=tw.tenant_id AND o.sent_at >= $2),
		       (SELECT count(*) FROM wa_outbox o WHERE o.tenant_id=tw.tenant_id AND o.sent_at >= now() - interval '1 hour'),
		       (SELECT count(*) FROM wa_outbox o WHERE o.tenant_id=tw.tenant_id AND o.status='failed' AND o.updated_at >= now() - interval '7 days')
		FROM tenant_whatsapp tw WHERE tw.tenant_id=$1`, tenantID, DayStartWIB(time.Now()), s.Cfg.SendWindow).Scan(
		&st.Enabled, &st.Limits.SendWindow, &st.Status, &st.Phone, &st.LastError, &st.NextSendAt,
		&st.PendingCount, &st.SentToday, &st.SentLastHour, &st.FailedWeek)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	return st, err
}

type OutboxItem struct {
	ID            int64   `json:"id"`
	InvoiceID     *int64  `json:"invoiceId"`
	InvoiceNumber *string `json:"invoiceNumber"`
	CustomerName  *string `json:"customerName"`
	Source        string  `json:"source"`
	Status        string  `json:"status"`
	Phone         *string `json:"phone"`
	Attempts      int     `json:"attempts"`
	LastError     *string `json:"lastError"`
	NextAttemptAt string  `json:"nextAttemptAt"`
	SentAt        *string `json:"sentAt"`
	CreatedAt     string  `json:"createdAt"`
}

func (s *Service) Outbox(ctx context.Context, tenantID int64, limit int) ([]OutboxItem, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT o.id, o.invoice_id, i.invoice_number, COALESCE(NULLIF(u.full_name, ''), u.username),
		       o.source, o.status, o.phone, o.attempts, o.last_error,
		       to_char(o.next_attempt_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'),
		       to_char(o.sent_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'),
		       to_char(o.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI')
		FROM wa_outbox o
		LEFT JOIN invoices i ON i.id = o.invoice_id
		LEFT JOIN pppoe_users u ON u.id = i.user_id
		WHERE o.tenant_id=$1
		ORDER BY (o.status IN ('pending','sending')) DESC, o.id DESC
		LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []OutboxItem{}
	for rows.Next() {
		var it OutboxItem
		if err := rows.Scan(&it.ID, &it.InvoiceID, &it.InvoiceNumber, &it.CustomerName,
			&it.Source, &it.Status, &it.Phone, &it.Attempts, &it.LastError,
			&it.NextAttemptAt, &it.SentAt, &it.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}
