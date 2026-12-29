package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	for _, key := range []string{"DATABASE_URL", "PORT", "APP_ENV", "SESSION_SECRET", "SESSION_TTL", "ALLOWED_ORIGINS", "WORKER_CONCURRENCY", "FAILURE_THRESHOLD", "SUCCESS_THRESHOLD", "PUBLIC_CACHE_TTL"} {
		t.Setenv(key, "")
	}

	cfg := Load()

	if cfg.Port != "8080" {
		t.Fatalf("expected default port 8080, got %q", cfg.Port)
	}
	if cfg.Env != "development" {
		t.Fatalf("expected default env development, got %q", cfg.Env)
	}
	if cfg.DatabaseURL == "" {
		t.Fatal("expected a default database URL")
	}
	if cfg.SessionSecret == "" {
		t.Fatal("expected a default session secret")
	}
	if cfg.SessionTTL != 7*24*time.Hour {
		t.Fatalf("expected 7 day session TTL, got %v", cfg.SessionTTL)
	}
	if len(cfg.AllowedOrigins) != 1 || cfg.AllowedOrigins[0] != "http://localhost:3000" {
		t.Fatalf("unexpected allowed origins: %v", cfg.AllowedOrigins)
	}
	if cfg.WorkerCount != 10 {
		t.Fatalf("expected default worker count 10, got %d", cfg.WorkerCount)
	}
	if cfg.FailureThreshold != 3 {
		t.Fatalf("expected default failure threshold 3, got %d", cfg.FailureThreshold)
	}
	if cfg.SuccessThreshold != 2 {
		t.Fatalf("expected default success threshold 2, got %d", cfg.SuccessThreshold)
	}
	if cfg.PublicCacheTTL != 30*time.Second {
		t.Fatalf("expected default public cache TTL 30s, got %v", cfg.PublicCacheTTL)
	}
}

func TestLoadFromEnv(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example/db")
	t.Setenv("PORT", "9090")
	t.Setenv("APP_ENV", "production")
	t.Setenv("SESSION_SECRET", "super-secret")
	t.Setenv("SESSION_TTL", "24h")
	t.Setenv("ALLOWED_ORIGINS", "https://app.example.com, https://admin.example.com")
	t.Setenv("WORKER_CONCURRENCY", "4")
	t.Setenv("FAILURE_THRESHOLD", "5")
	t.Setenv("SUCCESS_THRESHOLD", "3")
	t.Setenv("PUBLIC_CACHE_TTL", "15s")

	cfg := Load()

	if cfg.DatabaseURL != "postgres://example/db" {
		t.Fatalf("unexpected database URL %q", cfg.DatabaseURL)
	}
	if cfg.Port != "9090" {
		t.Fatalf("expected port 9090, got %q", cfg.Port)
	}
	if cfg.Env != "production" {
		t.Fatalf("expected env production, got %q", cfg.Env)
	}
	if cfg.SessionSecret != "super-secret" {
		t.Fatalf("unexpected session secret %q", cfg.SessionSecret)
	}
	if cfg.SessionTTL != 24*time.Hour {
		t.Fatalf("expected 24h TTL, got %v", cfg.SessionTTL)
	}
	if len(cfg.AllowedOrigins) != 2 || cfg.AllowedOrigins[0] != "https://app.example.com" {
		t.Fatalf("unexpected allowed origins: %v", cfg.AllowedOrigins)
	}
	if cfg.WorkerCount != 4 {
		t.Fatalf("expected worker count 4, got %d", cfg.WorkerCount)
	}
	if cfg.FailureThreshold != 5 || cfg.SuccessThreshold != 3 {
		t.Fatalf("unexpected thresholds %d/%d", cfg.FailureThreshold, cfg.SuccessThreshold)
	}
	if cfg.PublicCacheTTL != 15*time.Second {
		t.Fatalf("expected public cache TTL 15s, got %v", cfg.PublicCacheTTL)
	}
}

func TestWorkerConcurrencyOutOfRangeFallsBack(t *testing.T) {
	t.Setenv("WORKER_CONCURRENCY", "0")
	if cfg := Load(); cfg.WorkerCount != 10 {
		t.Fatalf("expected fallback worker count 10, got %d", cfg.WorkerCount)
	}
	t.Setenv("WORKER_CONCURRENCY", "1000")
	if cfg := Load(); cfg.WorkerCount != 10 {
		t.Fatalf("expected fallback worker count 10, got %d", cfg.WorkerCount)
	}
}

func TestInvalidSessionTTLFallsBack(t *testing.T) {
	t.Setenv("SESSION_TTL", "not-a-duration")
	cfg := Load()
	if cfg.SessionTTL != 7*24*time.Hour {
		t.Fatalf("expected fallback TTL, got %v", cfg.SessionTTL)
	}
}
