package main

import (
	"context"
	"log"
	"sync"
	"time"

	"radius/goradius/internal/config"
	"radius/goradius/internal/db"
	"radius/goradius/internal/healthcheck"
	"radius/goradius/internal/radiusserver"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DSN())
	if err != nil {
		log.Fatalf("failed to connect to postgres: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("failed to migrate schema: %v", err)
	}
	log.Println("schema migrated successfully")

	authServer := radiusserver.NewAuthServer(cfg.AuthAddr, pool)
	acctServer := radiusserver.NewAcctServer(cfg.AcctAddr, pool)

	go healthcheck.RunNASPinger(ctx, pool)

	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := db.CleanupStaleSessions(ctx, pool, 10); err != nil {
					log.Printf("failed to cleanup stale sessions: %v", err)
				}
			}
		}
	}()

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		log.Printf("radius auth server listening on %s (udp)", cfg.AuthAddr)
		if err := authServer.ListenAndServe(); err != nil {
			log.Fatalf("auth server error: %v", err)
		}
	}()

	go func() {
		defer wg.Done()
		log.Printf("radius accounting server listening on %s (udp)", cfg.AcctAddr)
		if err := acctServer.ListenAndServe(); err != nil {
			log.Fatalf("acct server error: %v", err)
		}
	}()

	wg.Wait()
}
