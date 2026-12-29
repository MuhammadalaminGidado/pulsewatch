package rollups_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/rollups"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/testutil"
)

func insertCheck(t *testing.T, pool *pgxpool.Pool, monitorID uuid.UUID, up bool, status, responseMs int, at time.Time, errText string) {
	t.Helper()
	var errPtr *string
	if errText != "" {
		errPtr = &errText
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO check_logs (monitor_id, status_code, response_time_ms, is_up, error, checked_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, monitorID, status, responseMs, up, errPtr, at); err != nil {
		t.Fatalf("insert check: %v", err)
	}
}

func approx(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestComputeSummaryWindows(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx := context.Background()
	userID := testutil.SeedUser(t, pool)
	monitorID := testutil.SeedMonitor(t, pool, userID, "API", "https://api.example.com")

	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	insertCheck(t, pool, monitorID, true, 200, 100, now.Add(-1*time.Hour), "")
	insertCheck(t, pool, monitorID, true, 200, 200, now.Add(-2*time.Hour), "")
	insertCheck(t, pool, monitorID, true, 200, 300, now.Add(-3*time.Hour), "")
	insertCheck(t, pool, monitorID, false, 500, 5000, now.Add(-4*time.Hour), "unexpected status 500")
	insertCheck(t, pool, monitorID, true, 200, 1000, now.Add(-10*24*time.Hour), "")
	insertCheck(t, pool, monitorID, true, 200, 4000, now.Add(-40*24*time.Hour), "")

	summary, err := rollups.ComputeSummary(ctx, pool, monitorID, now)
	if err != nil {
		t.Fatal(err)
	}
	if summary.MonitorID != monitorID {
		t.Fatalf("unexpected monitor id %s", summary.MonitorID)
	}
	for _, key := range []string{"24h", "7d", "30d", "90d"} {
		if _, ok := summary.Windows[key]; !ok {
			t.Fatalf("missing window %s", key)
		}
	}

	w24 := summary.Windows["24h"]
	if w24.Checks != 4 {
		t.Errorf("24h checks = %d, want 4", w24.Checks)
	}
	approx(t, "24h uptime", w24.UptimePct, 75)
	approx(t, "24h avg", w24.AvgResponseMs, 200)
	approx(t, "24h p50", w24.P50ResponseMs, 200)
	approx(t, "24h p95", w24.P95ResponseMs, 290)

	if summary.Windows["7d"].Checks != 4 {
		t.Errorf("7d checks = %d, want 4", summary.Windows["7d"].Checks)
	}

	w30 := summary.Windows["30d"]
	if w30.Checks != 5 {
		t.Errorf("30d checks = %d, want 5", w30.Checks)
	}
	approx(t, "30d uptime", w30.UptimePct, 80)
	approx(t, "30d avg", w30.AvgResponseMs, 400)
	approx(t, "30d p50", w30.P50ResponseMs, 250)
	approx(t, "30d p95", w30.P95ResponseMs, 895)

	w90 := summary.Windows["90d"]
	if w90.Checks != 6 {
		t.Errorf("90d checks = %d, want 6", w90.Checks)
	}
	approx(t, "90d uptime", w90.UptimePct, 5.0/6.0*100)
	approx(t, "90d avg", w90.AvgResponseMs, 1120)
	approx(t, "90d p50", w90.P50ResponseMs, 300)
	approx(t, "90d p95", w90.P95ResponseMs, 3400)
}

func TestComputeSummaryEmpty(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx := context.Background()
	userID := testutil.SeedUser(t, pool)
	monitorID := testutil.SeedMonitor(t, pool, userID, "Empty", "https://empty.example.com")

	summary, err := rollups.ComputeSummary(ctx, pool, monitorID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for key, w := range summary.Windows {
		if w.Checks != 0 || w.UptimePct != 0 || w.P95ResponseMs != 0 {
			t.Errorf("window %s should be zero-valued, got %+v", key, w)
		}
	}
}

func TestRecentChecks(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx := context.Background()
	userID := testutil.SeedUser(t, pool)
	monitorID := testutil.SeedMonitor(t, pool, userID, "API", "https://api.example.com")

	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	insertCheck(t, pool, monitorID, true, 200, 120, now.Add(-2*time.Minute), "")
	insertCheck(t, pool, monitorID, false, 503, 900, now.Add(-1*time.Minute), "unexpected status 503")
	insertCheck(t, pool, monitorID, true, 204, 80, now, "")

	checks, err := rollups.RecentChecks(ctx, pool, monitorID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) != 2 {
		t.Fatalf("expected 2 checks, got %d", len(checks))
	}
	if !checks[0].CheckedAt.Equal(now) || !checks[0].IsUp || *checks[0].StatusCode != 204 {
		t.Errorf("unexpected newest check: %+v", checks[0])
	}
	if checks[1].IsUp || checks[1].Error != "unexpected status 503" {
		t.Errorf("unexpected second check: %+v", checks[1])
	}
	if checks[1].StatusCode == nil || *checks[1].StatusCode != 503 {
		t.Errorf("expected status 503, got %v", checks[1].StatusCode)
	}
}

func TestSeriesBuckets(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx := context.Background()
	userID := testutil.SeedUser(t, pool)
	monitorID := testutil.SeedMonitor(t, pool, userID, "API", "https://api.example.com")

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	insertCheck(t, pool, monitorID, true, 200, 100, base.Add(5*time.Minute), "")
	insertCheck(t, pool, monitorID, false, 500, 1000, base.Add(20*time.Minute), "unexpected status 500")
	insertCheck(t, pool, monitorID, true, 200, 300, base.Add(65*time.Minute), "")
	// Outside the query range.
	insertCheck(t, pool, monitorID, true, 200, 999, base.Add(3*time.Hour), "")

	buckets, err := rollups.Series(ctx, pool, monitorID, base, base.Add(2*time.Hour), 3600)
	if err != nil {
		t.Fatal(err)
	}
	if len(buckets) != 2 {
		t.Fatalf("expected 2 buckets, got %d: %+v", len(buckets), buckets)
	}

	b0 := buckets[0]
	if !b0.BucketStart.Equal(base) {
		t.Errorf("bucket 0 start = %v, want %v", b0.BucketStart, base)
	}
	if b0.Checks != 2 {
		t.Errorf("bucket 0 checks = %d, want 2", b0.Checks)
	}
	approx(t, "bucket 0 uptime", b0.UptimePct, 50)
	approx(t, "bucket 0 avg", b0.AvgResponseMs, 100)
	approx(t, "bucket 0 p95", b0.P95ResponseMs, 100)

	b1 := buckets[1]
	if !b1.BucketStart.Equal(base.Add(time.Hour)) {
		t.Errorf("bucket 1 start = %v, want %v", b1.BucketStart, base.Add(time.Hour))
	}
	if b1.Checks != 1 {
		t.Errorf("bucket 1 checks = %d, want 1", b1.Checks)
	}
	approx(t, "bucket 1 uptime", b1.UptimePct, 100)
	approx(t, "bucket 1 avg", b1.AvgResponseMs, 300)
	approx(t, "bucket 1 p95", b1.P95ResponseMs, 300)

	empty, err := rollups.Series(ctx, pool, monitorID, base.Add(5*time.Hour), base.Add(6*time.Hour), 3600)
	if err != nil {
		t.Fatal(err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("expected empty non-nil slice, got %#v", empty)
	}
}
