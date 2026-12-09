package radiusserver

import (
	"context"
	"errors"
	"log"
	"net"

	"github.com/jackc/pgx/v5/pgxpool"
	"layeh.com/radius"

	"radius/goradius/internal/db"
)

// nasSecretSource resolves the RADIUS shared secret for an incoming packet by
// matching the UDP source IP against the nas table.
type nasSecretSource struct {
	pool *pgxpool.Pool
}

func (s *nasSecretSource) RADIUSSecret(ctx context.Context, remoteAddr net.Addr) ([]byte, error) {
	host, _, err := net.SplitHostPort(remoteAddr.String())
	if err != nil {
		return nil, err
	}

	nas, err := db.LookupNASByIP(ctx, s.pool, host)
	if err != nil {
		log.Printf("unknown NAS %s: %v", host, err)
		return nil, errors.New("unknown NAS")
	}

	return []byte(nas.Secret), nil
}

func NewAuthServer(addr string, pool *pgxpool.Pool) *radius.PacketServer {
	return &radius.PacketServer{
		Addr:         addr,
		Network:      "udp",
		SecretSource: &nasSecretSource{pool: pool},
		Handler:      radius.HandlerFunc(func(w radius.ResponseWriter, r *radius.Request) { handleAccessRequest(w, r, pool) }),
	}
}

func NewAcctServer(addr string, pool *pgxpool.Pool) *radius.PacketServer {
	return &radius.PacketServer{
		Addr:         addr,
		Network:      "udp",
		SecretSource: &nasSecretSource{pool: pool},
		Handler:      radius.HandlerFunc(func(w radius.ResponseWriter, r *radius.Request) { handleAccountingRequest(w, r, pool) }),
	}
}
