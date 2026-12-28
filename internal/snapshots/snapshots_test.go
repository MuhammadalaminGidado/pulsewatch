package snapshots_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/incidents"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/prober"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/snapshots"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/testutil"
)

// wire builds the same AfterCheck hook chain main uses: incident state machine
// followed by snapshot refresh, both inside the result transaction.
func wire(pool *pgxpool.Pool, failureThreshold, successThreshold int) (*prober.Store, *snapshots.Store) {
	snapshotStore := snapshots.NewStore(pool)
	processor := incidents.NewProcessor(failureThreshold, successThreshold)
	proberStore := prober.NewStore(pool)
	proberStore.AfterCheck = func(ctx context.Context, tx pgx.Tx, res prober.CheckResult) error {
		if err := processor.AfterCheck(ctx, tx, res); err != nil {
			return err
		}
		return snapshotStore.RefreshMonitor(ctx, tx, res.MonitorID, res.CheckedAt)
	}
	return proberStore, snapshotStore
}

func TestRefreshProducesSnapshotThroughCheckLifecycle(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx := context.Background()

	userID := testutil.SeedUser(t, pool)
	monitorID := testutil.SeedMonitor(t, pool, userID, "Checkout API", "https://checkout.example.com/health")

	proberStore, snapshotStore := wire(pool, 1, 1)

	base := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)
	okCode := 200
	up := prober.CheckResult{MonitorID: monitorID, StatusCode: &okCode, ResponseTimeMs: 123, IsUp: true, CheckedAt: base}
	if err := proberStore.RecordResult(ctx, up); err != nil {
		t.Fatalf("record up: %v", err)
	}

	snap, err := snapshotStore.Get(ctx, monitorID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Status != snapshots.StatusUp {
		t.Fatalf("expected status up, got %q", snap.Status)
	}
	if snap.Name != "Checkout API" || snap.Slug == "" || snap.URL != "https://checkout.example.com/health" {
		t.Fatalf("unexpected monitor fields in snapshot: %+v", snap)
	}
	if snap.LastCheck == nil || !snap.LastCheck.IsUp || snap.LastCheck.StatusCode == nil || *snap.LastCheck.StatusCode != 200 {
		t.Fatalf("unexpected last check: %+v", snap.LastCheck)
	}
	if snap.LastCheck.ResponseTimeMs != 123 || !snap.LastCheck.CheckedAt.Equal(base) {
		t.Fatalf("unexpected last check timing: %+v", snap.LastCheck)
	}
	if len(snap.Checks) != 1 {
		t.Fatalf("expected 1 recent check, got %d", len(snap.Checks))
	}
	if len(snap.Incidents) != 0 {
		t.Fatalf("expected no incidents, got %d", len(snap.Incidents))
	}
	if !snap.RefreshedAt.Equal(base) {
		t.Fatalf("refreshed_at = %v, want %v", snap.RefreshedAt, base)
	}
	if snap.Summary.Windows["24h"].Checks != 1 || snap.Summary.Windows["24h"].UptimePct != 100 {
		t.Fatalf("unexpected summary: %+v", snap.Summary.Windows["24h"])
	}
	for _, key := range []string{"24h", "7d", "30d", "90d"} {
		if _, ok := snap.Summary.Windows[key]; !ok {
			t.Errorf("snapshot summary missing window %s", key)
		}
	}

	// A failing check opens an incident (threshold 1) and marks the snapshot down.
	failCode := 503
	down := prober.CheckResult{MonitorID: monitorID, StatusCode: &failCode, ResponseTimeMs: 500, IsUp: false, Error: "unexpected status 503", CheckedAt: base.Add(time.Minute)}
	if err := proberStore.RecordResult(ctx, down); err != nil {
		t.Fatalf("record down: %v", err)
	}
	snap, err = snapshotStore.Get(ctx, monitorID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Status != snapshots.StatusDown {
		t.Fatalf("expected status down, got %q", snap.Status)
	}
	if len(snap.Incidents) != 1 || snap.Incidents[0].ResolvedAt != nil {
		t.Fatalf("expected one open incident, got %+v", snap.Incidents)
	}
	if snap.LastCheck.IsUp || snap.LastCheck.Error == "" {
		t.Fatalf("unexpected failing last check: %+v", snap.LastCheck)
	}

	// Recovery resolves the incident and returns the snapshot to up.
	recoverCode := 200
	recoveredAt := base.Add(2 * time.Minute)
	up2 := prober.CheckResult{MonitorID: monitorID, StatusCode: &recoverCode, ResponseTimeMs: 111, IsUp: true, CheckedAt: recoveredAt}
	if err := proberStore.RecordResult(ctx, up2); err != nil {
		t.Fatalf("record recovery: %v", err)
	}
	snap, err = snapshotStore.Get(ctx, monitorID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Status != snapshots.StatusUp {
		t.Fatalf("expected status up after recovery, got %q", snap.Status)
	}
	if len(snap.Incidents) != 1 || snap.Incidents[0].ResolvedAt == nil {
		t.Fatalf("expected resolved incident, got %+v", snap.Incidents)
	}
	if len(snap.Checks) != 3 {
		t.Fatalf("expected 3 recent checks, got %d", len(snap.Checks))
	}
}

func TestSnapshotStatusDegradedWhenFailingBelowThreshold(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx := context.Background()

	userID := testutil.SeedUser(t, pool)
	monitorID := testutil.SeedMonitor(t, pool, userID, "Docs", "https://docs.example.com")

	proberStore, snapshotStore := wire(pool, 3, 2)

	code := 500
	res := prober.CheckResult{MonitorID: monitorID, StatusCode: &code, ResponseTimeMs: 50, IsUp: false, Error: "unexpected status 500", CheckedAt: time.Now().UTC()}
	if err := proberStore.RecordResult(ctx, res); err != nil {
		t.Fatal(err)
	}

	snap, err := snapshotStore.Get(ctx, monitorID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Status != snapshots.StatusDegraded {
		t.Fatalf("expected degraded (no incident yet), got %q", snap.Status)
	}
	if len(snap.Incidents) != 0 {
		t.Fatalf("expected no incident below threshold, got %d", len(snap.Incidents))
	}
}

func TestRefreshMonitorUnknownMonitor(t *testing.T) {
	pool := testutil.OpenDB(t)
	store := snapshots.NewStore(pool)
	err := store.RefreshMonitor(context.Background(), pool, uuid.New(), time.Now())
	if !errors.Is(err, snapshots.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if _, err := store.Get(context.Background(), uuid.New()); !errors.Is(err, snapshots.ErrNotFound) {
		t.Fatalf("expected ErrNotFound from Get, got %v", err)
	}
}
