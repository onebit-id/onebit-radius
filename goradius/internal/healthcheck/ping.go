// Package healthcheck periodically probes registered NAS devices and
// records their real reachability, separately from the admin-controlled
// enabled flag that gates authentication.
package healthcheck

import (
	"context"
	"log"
	"os/exec"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"radius/goradius/internal/db"
)

const (
	interval    = 30 * time.Second
	pingTimeout = 2 * time.Second
)

// RunNASPinger pings every NAS's ip_address on a fixed interval and updates
// its status column to "Online" or "Offline" accordingly. It blocks until
// ctx is cancelled.
func RunNASPinger(ctx context.Context, pool *pgxpool.Pool) {
	pingAll(ctx, pool)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pingAll(ctx, pool)
		}
	}
}

func pingAll(ctx context.Context, pool *pgxpool.Pool) {
	targets, err := db.ListNASTargets(ctx, pool)
	if err != nil {
		log.Printf("nas healthcheck: failed to list nas: %v", err)
		return
	}

	for _, t := range targets {
		status := "Offline"
		if ping(ctx, t.IPAddress) {
			status = "Online"
		}
		if err := db.UpdateNASStatus(ctx, pool, t.ID, status); err != nil {
			log.Printf("nas healthcheck: failed to update nas %d: %v", t.ID, err)
		}
	}
}

// ping shells out to the system ping binary (present on both Alpine/busybox
// and macOS) rather than using raw ICMP sockets, so it works the same
// whether goradius runs as root in the container or unprivileged locally.
func ping(ctx context.Context, ip string) bool {
	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ping", "-c", "1", ip)
	return cmd.Run() == nil
}
