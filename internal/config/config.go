package config

import (
	"os"
)

// Config holds runtime configuration loaded from the environment.
type Config struct {
	// DatabaseURL is the PostgreSQL connection string.
	DatabaseURL string
	// Port is the TCP port the HTTP API listens on.
	Port string
	// Env is the deployment environment: development or production.
	Env string
}

// Load reads configuration from environment variables, applying development
// defaults where appropriate.
func Load() Config {
	return Config{
		DatabaseURL: getenv("DATABASE_URL", "postgres://pulsewatch:pulsewatch@localhost:5433/pulsewatch?sslmode=disable"),
		Port:        getenv("PORT", "8080"),
		Env:         getenv("APP_ENV", "development"),
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
