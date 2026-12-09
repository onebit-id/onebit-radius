package config

import (
	"fmt"
	"os"
)

type Config struct {
	PGHost     string
	PGPort     string
	PGUser     string
	PGPassword string
	PGDatabase string
	AuthAddr   string
	AcctAddr   string
}

func Load() Config {
	return Config{
		PGHost:     getEnv("PG_HOST", "localhost"),
		PGPort:     getEnv("PG_PORT", "5432"),
		PGUser:     getEnv("PG_USER", "radius"),
		PGPassword: getEnv("PG_PASSWORD", "radius"),
		PGDatabase: getEnv("PG_DB", "radius"),
		AuthAddr:   getEnv("RADIUS_AUTH_ADDR", ":1812"),
		AcctAddr:   getEnv("RADIUS_ACCT_ADDR", ":1813"),
	}
}

func (c Config) DSN() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
		c.PGUser, c.PGPassword, c.PGHost, c.PGPort, c.PGDatabase)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
