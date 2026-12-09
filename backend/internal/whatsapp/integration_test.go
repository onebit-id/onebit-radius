package whatsapp

// Integration test against a real (throwaway!) Postgres. It drops and recreates
// the public schema, so it only runs when WA_TEST_DSN is set explicitly:
//
//	docker run -d --rm --name wa-test-pg -e POSTGRES_PASSWORD=t -p 55432:5432 postgres:16-alpine
//	WA_TEST_DSN=postgres://postgres:t@localhost:55432/postgres?sslmode=disable go test ./internal/whatsapp/ -run Integration -v

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/config"
	"radius/backend/internal/db"
)

type fakeGowa struct {
	mu   sync.Mutex
	sent []map[string]string
}

func (f *fakeGowa) handler() http.Handler {
	ok := func(w http.ResponseWriter, results interface{}) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"code": "SUCCESS", "results": results})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/user/check", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]bool{"is_on_whatsapp": !strings.HasSuffix(r.URL.Query().Get("phone"), "000")})
	})
	mux.HandleFunc("/send/message", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		body["device"] = r.Header.Get("X-Device-Id")
		f.mu.Lock()
		f.sent = append(f.sent, body)
		f.mu.Unlock()
		ok(w, map[string]string{"message_id": "MSG1"})
	})
	mux.HandleFunc("/devices/", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]interface{}{"is_connected": true, "is_logged_in": true, "phone_number": "628111"})
	})
	return mux
}

func TestIntegrationQueueAndRateLimit(t *testing.T) {
	dsn := os.Getenv("WA_TEST_DSN")
	if dsn == "" {
		t.Skip("WA_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	mustExec := func(q string, args ...interface{}) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustExec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// Migration must be re-runnable.
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate twice: %v", err)
	}

	fake := &fakeGowa{}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	cfg := config.WhatsAppConfig{
		GowaURL: srv.URL, MinInterval: time.Minute, HourlyLimit: 60, DailyLimit: 400,
		SendWindow: true, SendStartHour: 0, SendEndHour: 24, LeadDays: 7, PortalURL: "https://portal.test",
	}
	svc := NewService(pool, cfg)

	var tenantID, profileID, userID, badUserID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM tenants WHERE name='Default Tenant'`).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	mustExec(`UPDATE tenants SET brand_name='ContohNet' WHERE id=$1`, tenantID)
	if err := pool.QueryRow(ctx, `INSERT INTO pppoe_profiles (name, tenant_id, price, local_address, remote_pool, rate_limit) VALUES ('10M', $1, 150000, '10.0.0.1', 'pool', '10M/10M') RETURNING id`, tenantID).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO pppoe_users (username, password, tenant_id, profile_id, full_name, phone_number) VALUES ('budi','x',$1,$2,'Budi','0812-3456-7890') RETURNING id`, tenantID, profileID).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO pppoe_users (username, password, tenant_id, profile_id, phone_number) VALUES ('nowa','x',$1,$2,'081200000000') RETURNING id`, tenantID, profileID).Scan(&badUserID); err != nil {
		t.Fatal(err)
	}

	newInvoice := func(num, source, status string, uid int64, dueInDays int) int64 {
		var id int64
		err := pool.QueryRow(ctx, `
			INSERT INTO invoices (invoice_number, tenant_id, user_id, profile_id, amount, status, period_start, period_end, due_date, source)
			VALUES ($1,$2,$3,$4,166500,$5, CURRENT_DATE, CURRENT_DATE + 30, CURRENT_DATE + $6::int, $7) RETURNING id`,
			num, tenantID, uid, profileID, status, dueInDays, source).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	autoSoon := newInvoice("A-SOON", "auto", "UNPAID", userID, 3)
	newInvoice("A-LATER", "auto", "UNPAID", userID, 10) // outside H-7
	newInvoice("A-PAID", "auto", "PAID", userID, 2)     // already paid
	newInvoice("M-1", "manual", "UNPAID", userID, 2)    // manual: never auto-queued
	autoNoWA := newInvoice("A-NOWA", "auto", "UNPAID", badUserID, 5)

	// Not enabled yet -> nothing queued.
	if n, _ := svc.EnqueueDueInvoices(ctx); n != 0 {
		t.Fatalf("queued %d before enabling", n)
	}
	deviceID, err := svc.EnsureTenant(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(`UPDATE tenant_whatsapp SET enabled=true WHERE tenant_id=$1`, tenantID)
	if st, err := svc.RefreshStatus(ctx, tenantID, deviceID); err != nil || st != StatusConnected {
		t.Fatalf("refresh = %q, %v", st, err)
	}

	if n, err := svc.EnqueueDueInvoices(ctx); err != nil || n != 2 {
		t.Fatalf("enqueue = %d, %v; want 2 (A-SOON, A-NOWA)", n, err)
	}
	if n, _ := svc.EnqueueDueInvoices(ctx); n != 0 {
		t.Fatalf("re-enqueue = %d; want 0", n)
	}

	// Manual send jumps the queue; a second click is rejected.
	manualID := newInvoice("M-2", "manual", "OVERDUE", userID, -3)
	if _, err := svc.EnqueueManual(ctx, tenantID, manualID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.EnqueueManual(ctx, tenantID, manualID, nil); !errors.Is(err, ErrAlreadyQueued) {
		t.Fatalf("double manual enqueue err = %v", err)
	}

	openSlot := func() { mustExec(`UPDATE tenant_whatsapp SET next_send_at = now() WHERE tenant_id=$1`, tenantID) }
	statusOf := func(invoiceID int64) (st string) {
		pool.QueryRow(ctx, `SELECT status FROM wa_outbox WHERE invoice_id=$1 ORDER BY id DESC LIMIT 1`, invoiceID).Scan(&st)
		return
	}

	// 1st tick: the manual one goes first.
	svc.sendTick(ctx)
	if len(fake.sent) != 1 || !strings.Contains(fake.sent[0]["message"], "M-2") {
		t.Fatalf("first send = %+v; want M-2", fake.sent)
	}
	if fake.sent[0]["phone"] != "6281234567890@s.whatsapp.net" || fake.sent[0]["device"] != deviceID {
		t.Fatalf("bad phone/device: %+v", fake.sent[0])
	}
	// Gap: an immediate second tick sends nothing.
	svc.sendTick(ctx)
	if len(fake.sent) != 1 {
		t.Fatalf("gap not enforced: %d sent", len(fake.sent))
	}
	var gapSec float64
	pool.QueryRow(ctx, `SELECT EXTRACT(EPOCH FROM next_send_at - now()) FROM tenant_whatsapp WHERE tenant_id=$1`, tenantID).Scan(&gapSec)
	if gapSec < 55 || gapSec > 61 {
		t.Fatalf("next slot in %.0fs; want ~60s", gapSec)
	}

	// 2nd: nearest due date next -> A-SOON (due +3) before A-NOWA (due +5).
	openSlot()
	svc.sendTick(ctx)
	if len(fake.sent) != 2 || !strings.Contains(fake.sent[1]["message"], "A-SOON") {
		t.Fatalf("second send = %+v", fake.sent)
	}
	if !strings.Contains(fake.sent[1]["message"], "https://portal.test/invoices") {
		t.Fatalf("portal link missing:\n%s", fake.sent[1]["message"])
	}
	if statusOf(autoSoon) != "sent" {
		t.Fatalf("A-SOON status %q", statusOf(autoSoon))
	}

	// 3rd: number not on WhatsApp -> failed, nothing sent.
	openSlot()
	svc.sendTick(ctx)
	if len(fake.sent) != 2 || statusOf(autoNoWA) != "failed" {
		t.Fatalf("no-WA: sent=%d status=%q", len(fake.sent), statusOf(autoNoWA))
	}

	// Paid before sending -> skipped.
	paidLater := newInvoice("M-3", "manual", "UNPAID", userID, 1)
	svc.EnqueueManual(ctx, tenantID, paidLater, nil)
	mustExec(`UPDATE invoices SET status='PAID' WHERE id=$1`, paidLater)
	openSlot()
	svc.sendTick(ctx)
	if len(fake.sent) != 2 || statusOf(paidLater) != "skipped" {
		t.Fatalf("paid: sent=%d status=%q", len(fake.sent), statusOf(paidLater))
	}

	// Daily cap: 2 sent today; with a cap of 2 the next one waits for tomorrow.
	svc.Cfg.DailyLimit = 2
	capped := newInvoice("M-4", "manual", "UNPAID", userID, 1)
	svc.EnqueueManual(ctx, tenantID, capped, nil)
	openSlot()
	svc.sendTick(ctx)
	if len(fake.sent) != 2 || statusOf(capped) != "pending" {
		t.Fatalf("daily cap: sent=%d status=%q", len(fake.sent), statusOf(capped))
	}
	// Hourly cap behaves the same way.
	svc.Cfg.DailyLimit, svc.Cfg.HourlyLimit = 400, 2
	svc.sendTick(ctx)
	if len(fake.sent) != 2 {
		t.Fatalf("hourly cap not enforced")
	}
	svc.Cfg.HourlyLimit = 60
	svc.sendTick(ctx)
	if len(fake.sent) != 3 || statusOf(capped) != "sent" {
		t.Fatalf("after caps lifted: sent=%d status=%q", len(fake.sent), statusOf(capped))
	}

	// Auto-send toggle off: queued auto messages wait, manual ones still go.
	mustExec(`UPDATE tenant_whatsapp SET enabled=false WHERE tenant_id=$1`, tenantID)
	autoHeld := newInvoice("A-HELD", "auto", "UNPAID", userID, 4)
	mustExec(`INSERT INTO wa_outbox (tenant_id, invoice_id, source) VALUES ($1, $2, 'auto')`, tenantID, autoHeld)
	openSlot()
	svc.sendTick(ctx)
	if len(fake.sent) != 3 || statusOf(autoHeld) != "pending" {
		t.Fatalf("auto sent while disabled: sent=%d status=%q", len(fake.sent), statusOf(autoHeld))
	}
	manualOff := newInvoice("M-OFF", "manual", "UNPAID", userID, 6)
	svc.EnqueueManual(ctx, tenantID, manualOff, nil)
	openSlot()
	svc.sendTick(ctx)
	if len(fake.sent) != 4 || statusOf(manualOff) != "sent" || statusOf(autoHeld) != "pending" {
		t.Fatalf("manual while disabled: sent=%d manual=%q auto=%q", len(fake.sent), statusOf(manualOff), statusOf(autoHeld))
	}
	// Status polling covers disabled tenants too.
	mustExec(`UPDATE tenant_whatsapp SET status='disconnected', phone=NULL WHERE tenant_id=$1`, tenantID)
	svc.refreshAll(ctx)
	if st, _ := svc.State(ctx, tenantID); st.Status != StatusConnected {
		t.Fatalf("disabled tenant not polled: %q", st.Status)
	}
	mustExec(`UPDATE wa_outbox SET status='skipped' WHERE invoice_id=$1`, autoHeld)
	mustExec(`UPDATE tenant_whatsapp SET enabled=true WHERE tenant_id=$1`, tenantID)

	// Outside the send window nothing goes out.
	svc.Cfg.SendStartHour, svc.Cfg.SendEndHour = 0, 0
	late := newInvoice("M-5", "manual", "UNPAID", userID, 1)
	svc.EnqueueManual(ctx, tenantID, late, nil)
	openSlot()
	svc.sendTick(ctx)
	if len(fake.sent) != 4 {
		t.Fatalf("sent outside window")
	}
	// Per-tenant override: window off for this tenant while the env default is on.
	mustExec(`UPDATE tenant_whatsapp SET send_window_enabled=false WHERE tenant_id=$1`, tenantID)
	svc.sendTick(ctx)
	if len(fake.sent) != 5 || statusOf(late) != "sent" {
		t.Fatalf("tenant window off: sent=%d status=%q", len(fake.sent), statusOf(late))
	}
	// And the reverse: env says anytime, tenant forces the window back on.
	svc.Cfg.SendWindow = false
	mustExec(`UPDATE tenant_whatsapp SET send_window_enabled=true WHERE tenant_id=$1`, tenantID)
	late2 := newInvoice("M-6", "manual", "UNPAID", userID, 1)
	svc.EnqueueManual(ctx, tenantID, late2, nil)
	openSlot()
	svc.sendTick(ctx)
	if len(fake.sent) != 5 || statusOf(late2) != "pending" {
		t.Fatalf("tenant window on: sent=%d status=%q", len(fake.sent), statusOf(late2))
	}
	// NULL = follow env (anytime).
	mustExec(`UPDATE tenant_whatsapp SET send_window_enabled=NULL WHERE tenant_id=$1`, tenantID)
	svc.sendTick(ctx)
	if len(fake.sent) != 6 || statusOf(late2) != "sent" {
		t.Fatalf("env default: sent=%d status=%q", len(fake.sent), statusOf(late2))
	}

	st, err := svc.State(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if st.Limits.SendWindow || st.SentToday != 6 || st.PendingCount != 0 || st.FailedWeek != 1 || st.Phone == nil || *st.Phone != "628111" {
		t.Fatalf("state = %+v", st)
	}
	items, err := svc.Outbox(ctx, tenantID, 50)
	if err != nil || len(items) != 9 {
		t.Fatalf("outbox = %d items, %v", len(items), err)
	}
}
