// Package testutil provides helpers shared by integration tests.
package testutil

import (
	"context"
	"net"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/db"
)

const defaultTestDatabaseURL = "postgres://pulsewatch:pulsewatch@localhost:5433/pulsewatch_test?sslmode=disable"

// OpenDB creates an isolated schema in the test database, applies migrations
// inside it, and returns a pool scoped to that schema. The schema is dropped
// when the test ends. The test is skipped when no test database is reachable.
func OpenDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = defaultTestDatabaseURL
	}

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	conn, err := net.DialTimeout("tcp", u.Host, 500*time.Millisecond)
	if err != nil {
		t.Skipf("test database unavailable at %s: %v", u.Host, err)
	}
	_ = conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Skipf("test database unavailable: %v", err)
	}

	schema := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	ident := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+ident); err != nil {
		admin.Close()
		t.Fatalf("create test schema: %v", err)
	}

	scoped := *u
	q := scoped.Query()
	q.Set("search_path", schema)
	scoped.RawQuery = q.Encode()

	pool, err := db.Connect(ctx, scoped.String())
	if err != nil {
		_, _ = admin.Exec(ctx, "DROP SCHEMA "+ident+" CASCADE")
		admin.Close()
		t.Fatalf("connect to test schema: %v", err)
	}
	admin.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		pool.Close()
		t.Fatalf("migrate test schema: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if admin, err := db.Connect(cleanupCtx, dsn); err == nil {
			_, _ = admin.Exec(cleanupCtx, "DROP SCHEMA "+ident+" CASCADE")
			admin.Close()
		}
	})
	return pool
}

// SeedUser inserts a user with a unique email and returns its ID.
func SeedUser(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO users (email, password_hash) VALUES ($1, 'x') RETURNING id
	`, "user-"+uuid.NewString()+"@example.com").Scan(&id); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return id
}

// SeedMonitor inserts an active monitor that is not due for a probe yet.
func SeedMonitor(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID, name, targetURL string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO monitors (user_id, name, slug, url, interval_seconds, timeout_ms, is_active, next_check_at)
		VALUES ($1, $2, $3, $4, 60, 10000, true, now() + interval '1 hour')
		RETURNING id
	`, userID, name, "mon-"+uuid.NewString(), targetURL).Scan(&id); err != nil {
		t.Fatalf("seed monitor: %v", err)
	}
	return id
}
