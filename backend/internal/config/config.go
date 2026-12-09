package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	PGHost        string
	PGPort        string
	PGUser        string
	PGPassword    string
	PGDatabase    string
	HTTPAddr      string
	JWTSecret     string
	EncryptionKey string

	WhatsApp WhatsAppConfig
	OLT      OLTConfig
	ACS      ACSConfig
}

type OLTConfig struct {
	PollMinInterval   time.Duration
	PollMaxInterval   time.Duration
	PollConcurrency   int
	DetailInterval    time.Duration
	DetailConcurrency int
	SNMPInterval      time.Duration
	Timezone          string
}

type ACSConfig struct {
	GenieACSURL string
}

// WhatsAppConfig drives the GoWA integration. Rate limits are platform-wide
// (env only) on purpose: tenants cannot change them.
type WhatsAppConfig struct {
	GowaURL       string // e.g. http://gowa:3000; empty disables the feature
	GowaBasicAuth string // "user:pass", same value as GoWA's APP_BASIC_AUTH
	WebhookSecret string // same value as GoWA's WHATSAPP_WEBHOOK_SECRET
	PortalURL     string // public customer portal URL put in messages, optional

	MinInterval    time.Duration // minimum gap between two messages of one number
	IntervalJitter time.Duration // extra random gap added on top of MinInterval
	HourlyLimit    int
	DailyLimit     int
	SendWindow     bool // false = send at any hour (start/end hours ignored)
	SendStartHour  int  // WIB, inclusive
	SendEndHour    int  // WIB, exclusive
	LeadDays       int  // auto invoices are queued this many days before due date
}

func (w WhatsAppConfig) Enabled() bool { return w.GowaURL != "" }

func Load() Config {
	return Config{
		PGHost:     getEnv("PG_HOST", "localhost"),
		PGPort:     getEnv("PG_PORT", "5432"),
		PGUser:     getEnv("PG_USER", "radius"),
		PGPassword: getEnv("PG_PASSWORD", "radius"),
		PGDatabase:    getEnv("PG_DB", "radius"),
		HTTPAddr:      getEnv("HTTP_ADDR", ":8080"),
		JWTSecret:     getEnv("JWT_SECRET", devJWTSecret),
		EncryptionKey: getEnv("ENCRYPTION_KEY", getEnv("SECRET_KEY", devEncryptionKey)),
		OLT: OLTConfig{
			PollMinInterval:   getEnvDuration("POLL_MIN_INTERVAL", 10*time.Minute),
			PollMaxInterval:   getEnvDuration("POLL_MAX_INTERVAL", 20*time.Minute),
			PollConcurrency:   getEnvInt("POLL_CONCURRENCY", 5),
			DetailInterval:    getEnvDuration("DETAIL_INTERVAL", 30*time.Minute),
			DetailConcurrency: getEnvInt("DETAIL_CONCURRENCY", 10),
			SNMPInterval:      getEnvDuration("SNMP_INTERVAL", 1*time.Minute),
			Timezone:          getEnv("OLT_TIMEZONE", "Asia/Jakarta"),
		},
		ACS: ACSConfig{
			GenieACSURL: getEnv("GENIEACS_NBI_URL", "http://genieacs:7557"),
		},
		WhatsApp: WhatsAppConfig{
			GowaURL:        getEnv("WA_GOWA_URL", ""),
			GowaBasicAuth:  getEnv("WA_GOWA_BASIC_AUTH", ""),
			WebhookSecret:  getEnv("WA_WEBHOOK_SECRET", ""),
			PortalURL:      getEnv("WA_PORTAL_URL", ""),
			MinInterval:    time.Duration(getEnvInt("WA_MIN_INTERVAL_SEC", 60)) * time.Second,
			IntervalJitter: time.Duration(getEnvInt("WA_INTERVAL_JITTER_SEC", 10)) * time.Second,
			HourlyLimit:    getEnvInt("WA_HOURLY_LIMIT", 60),
			DailyLimit:     getEnvInt("WA_DAILY_LIMIT", 400),
			SendWindow:     getEnvBool("WA_SEND_WINDOW_ENABLED", true),
			SendStartHour:  getEnvInt("WA_SEND_START_HOUR", 8),
			SendEndHour:    getEnvInt("WA_SEND_END_HOUR", 20),
			LeadDays:       getEnvInt("WA_LEAD_DAYS", 7),
		},
	}
}

const (
	devJWTSecret     = "dev-insecure-secret-change-me"
	devEncryptionKey = "dev-insecure-encryption-key-change-me"
)

// ValidateSecrets refuses to run with missing, default or short secrets: the
// defaults are public in this repository, so anyone could forge a JWT or
// decrypt stored router/OLT credentials. Set ALLOW_INSECURE_DEV_SECRETS=true
// only on a local development machine. The worker does not issue or check
// JWTs, so it only needs the encryption key.
func (c Config) ValidateSecrets(needJWT bool) error {
	if getEnvBool("ALLOW_INSECURE_DEV_SECRETS", false) {
		return nil
	}
	if c.EncryptionKey == "" || c.EncryptionKey == devEncryptionKey {
		return fmt.Errorf("ENCRYPTION_KEY is not set (generate one with: openssl rand -base64 32)")
	}
	if needJWT {
		if c.JWTSecret == "" || c.JWTSecret == devJWTSecret {
			return fmt.Errorf("JWT_SECRET is not set (generate one with: openssl rand -base64 48)")
		}
		if len(c.JWTSecret) < 32 {
			return fmt.Errorf("JWT_SECRET is too short: use at least 32 characters")
		}
	}
	return nil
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

func getEnvBool(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	return fallback
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return fallback
}
