package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/billing"
	"radius/backend/internal/config"
	"radius/backend/internal/db"
	"radius/backend/internal/httpapi"
	"radius/backend/internal/olt"
	"radius/backend/internal/olt/cdata"
	"radius/backend/internal/olt/raisecom"
	"radius/backend/internal/oltworker"
	"radius/backend/internal/poller"
	"radius/backend/internal/secret"
	"radius/backend/internal/snmpmon"
	"radius/backend/internal/store"
	"radius/backend/internal/whatsapp"
)

func main() {
	cfg := config.Load()
	isWorker := len(os.Args) > 1 && os.Args[1] == "worker"
	if err := cfg.ValidateSecrets(!isWorker); err != nil {
		log.Fatalf("refusing to start: %v", err)
	}
	key, err := secret.ParseKey(cfg.EncryptionKey)
	if err != nil {
		log.Fatalf("invalid encryption key: %v", err)
	}
	box, err := secret.New(key)
	if err != nil {
		log.Fatalf("failed to init secret box: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DSN())
	if err != nil {
		log.Fatalf("failed to connect to postgres: %v", err)
	}
	defer pool.Close()

	if len(os.Args) > 1 && os.Args[1] == "worker" {
		runWorker(ctx, cfg, pool, box)
		return
	}

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("failed to migrate schema: %v", err)
	}
	log.Println("schema migrated successfully")

	var waSvc *whatsapp.Service
	if cfg.WhatsApp.Enabled() {
		if cfg.WhatsApp.WebhookSecret == "" {
			log.Println("[whatsapp] WA_WEBHOOK_SECRET kosong: webhook GoWA akan ditolak (status tetap dipantau via polling)")
		}
		waSvc = whatsapp.NewService(pool, cfg.WhatsApp)
		go waSvc.Run(ctx)
	} else {
		log.Println("[whatsapp] WA_GOWA_URL tidak diset, integrasi WhatsApp nonaktif")
	}

	router := httpapi.NewRouter(pool, []byte(cfg.JWTSecret), waSvc, cfg.WhatsApp.WebhookSecret, box, cfg.ACS.GenieACSURL)

	// Start background billing scheduler (every 1 hour)
	go func() {
		billingSvc := billing.NewService(pool)
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()

		time.Sleep(5 * time.Second)
		if count, err := billingSvc.GenerateAnniversaryInvoices(context.Background()); err == nil && count > 0 {
			log.Printf("[scheduler] generated %d new anniversary invoices", count)
		}
		if count, err := billingSvc.CheckOverdueAndAutoIsolate(context.Background()); err == nil && count > 0 {
			log.Printf("[scheduler] auto-isolated %d overdue customers", count)
		}

		for range ticker.C {
			if count, err := billingSvc.GenerateAnniversaryInvoices(context.Background()); err == nil && count > 0 {
				log.Printf("[scheduler] generated %d new anniversary invoices", count)
			}
			if count, err := billingSvc.CheckOverdueAndAutoIsolate(context.Background()); err == nil && count > 0 {
				log.Printf("[scheduler] auto-isolated %d overdue customers", count)
			}
		}
	}()

	log.Printf("backend listening on %s", cfg.HTTPAddr)
	if err := http.ListenAndServe(cfg.HTTPAddr, router); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func runWorker(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, box *secret.Box) {
	st := store.New(pool)
	for {
		n, err := st.PendingMigrations(ctx)
		if err == nil && n == 0 {
			break
		}
		log.Println("[worker] waiting for database schema migration...")
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}

	loc, err := time.LoadLocation(cfg.OLT.Timezone)
	if err != nil {
		loc = time.UTC
	}
	drivers := map[string]olt.Driver{
		"raisecom": raisecom.Driver{},
		"cdata":    cdata.Driver{},
	}
	poll := poller.New(st, box, drivers, cfg.OLT.PollMinInterval, cfg.OLT.PollMaxInterval, loc)
	poll.SetConcurrency(cfg.OLT.PollConcurrency)
	poll.SetDetailSchedule(cfg.OLT.DetailInterval, cfg.OLT.DetailConcurrency)

	w := oltworker.New(st, box, poll)
	snmp := snmpmon.New(st, box, snmpmon.GoSNMP{}, cfg.OLT.SNMPInterval)

	var wg sync.WaitGroup
	start := func(fn func(context.Context)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn(ctx)
		}()
	}

	start(poll.Run)
	start(snmp.Run)
	start(w.RunActivationQueue)
	start(w.RunProfileSyncQueue)
	start(w.RunCleanupQueue)
	start(func(c context.Context) {
		st.Listen(c, []string{store.ChannelPoll, store.ChannelCleanup, store.ChannelActivate, store.ChannelProfiles}, func(ch string) {
			switch ch {
			case store.ChannelPoll:
				poll.Wake()
			case store.ChannelCleanup:
				w.WakeCleanup()
			case store.ChannelActivate:
				w.WakeActivation()
			case store.ChannelProfiles:
				w.WakeProfileSync()
			}
		})
	})

	log.Println("[worker] OLT poller, SNMP monitor, and queue workers started")
	<-ctx.Done()
	wg.Wait()
	log.Println("[worker] stopped cleanly")
}
