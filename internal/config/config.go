package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime configuration loaded from the environment.
type Config struct {
	// DatabaseURL is the PostgreSQL connection string.
	DatabaseURL string
	// Port is the TCP port the HTTP API listens on.
	Port string
	// Env is the deployment environment: development or production.
	Env string
	// SessionSecret signs session cookies.
	SessionSecret string
	// SessionTTL is how long a session cookie stays valid.
	SessionTTL time.Duration
	// AllowedOrigins are cross-origin browser origins allowed to make
	// mutating requests (the Next.js dev server by default).
	AllowedOrigins []string
	// WorkerCount is the maximum number of concurrent HTTP probes.
	WorkerCount int
	// FailureThreshold is the number of consecutive failed checks required to
	// open an incident.
	FailureThreshold int
	// SuccessThreshold is the number of consecutive successful checks required
	// to resolve an open incident.
	SuccessThreshold int
	// PublicCacheTTL is how long public status snapshots are cached in memory.
	PublicCacheTTL time.Duration
}

// Load reads configuration from environment variables, applying development
// defaults where appropriate.
func Load() Config {
	return Config{
		DatabaseURL:      getenv("DATABASE_URL", "postgres://pulsewatch:pulsewatch@localhost:5433/pulsewatch?sslmode=disable"),
		Port:             getenv("PORT", "8080"),
		Env:              getenv("APP_ENV", "development"),
		SessionSecret:    getenv("SESSION_SECRET", "dev-secret-change-me"),
		SessionTTL:       parseDuration("SESSION_TTL", 7*24*time.Hour),
		AllowedOrigins:   splitList(getenv("ALLOWED_ORIGINS", "http://localhost:3001")),
		WorkerCount:      parseIntInRange("WORKER_CONCURRENCY", 10, 1, 100),
		FailureThreshold: parseIntInRange("FAILURE_THRESHOLD", 3, 1, 20),
		SuccessThreshold: parseIntInRange("SUCCESS_THRESHOLD", 2, 1, 20),
		PublicCacheTTL:   parseDuration("PUBLIC_CACHE_TTL", 30*time.Second),
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func parseDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}

func parseIntInRange(key string, fallback, min, max int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < min || n > max {
		return fallback
	}
	return n
}

func splitList(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
