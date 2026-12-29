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
	"github.com/MuhammadalaminGidado/pulsewatch/internal/statuspages"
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

func TestSnapshotReusesSummaryWithinRefreshInterval(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx := context.Background()

	userID := testutil.SeedUser(t, pool)
	monitorID := testutil.SeedMonitor(t, pool, userID, "Billing", "https://billing.example.com")

	proberStore, snapshotStore := wire(pool, 2, 2)
	base := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)

	recordStatus(t, proberStore, monitorID, true, base)
	snap, err := snapshotStore.Get(ctx, monitorID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Summary.Windows["24h"].Checks != 1 || !snap.SummaryRefreshedAt.Equal(base) {
		t.Fatalf("expected fresh summary with 1 check, got %+v at %v", snap.Summary.Windows["24h"], snap.SummaryRefreshedAt)
	}

	// Ten seconds later: last check and recent checks refresh, but the summary
	// is reused (still 1 check) to avoid rescanning the 90d window.
	second := base.Add(10 * time.Second)
	recordStatus(t, proberStore, monitorID, true, second)
	snap, err = snapshotStore.Get(ctx, monitorID)
	if err != nil {
		t.Fatal(err)
	}
	if !snap.RefreshedAt.Equal(second) || snap.LastCheck == nil || !snap.LastCheck.CheckedAt.Equal(second) {
		t.Fatalf("expected live fields refreshed at %v, got refreshed=%v last=%+v", second, snap.RefreshedAt, snap.LastCheck)
	}
	if len(snap.Checks) != 2 {
		t.Fatalf("expected 2 recent checks, got %d", len(snap.Checks))
	}
	if snap.Summary.Windows["24h"].Checks != 1 || !snap.SummaryRefreshedAt.Equal(base) {
		t.Fatalf("expected reused summary (1 check at %v), got %+v at %v", base, snap.Summary.Windows["24h"], snap.SummaryRefreshedAt)
	}

	// Once the interval has elapsed the summary is recomputed with all checks.
	third := base.Add(61 * time.Second)
	recordStatus(t, proberStore, monitorID, true, third)
	snap, err = snapshotStore.Get(ctx, monitorID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Summary.Windows["24h"].Checks != 3 || !snap.SummaryRefreshedAt.Equal(third) {
		t.Fatalf("expected recomputed summary with 3 checks at %v, got %+v at %v", third, snap.Summary.Windows["24h"], snap.SummaryRefreshedAt)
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

func TestOverallStatus(t *testing.T) {
	mk := func(statuses ...string) []snapshots.MonitorSnapshot {
		out := make([]snapshots.MonitorSnapshot, len(statuses))
		for i, s := range statuses {
			out[i] = snapshots.MonitorSnapshot{Status: s}
		}
		return out
	}
	cases := []struct {
		name     string
		statuses []string
		want     string
	}{
		{"empty", nil, snapshots.StatusPending},
		{"all up", []string{snapshots.StatusUp, snapshots.StatusUp}, snapshots.StatusUp},
		{"up and paused", []string{snapshots.StatusUp, snapshots.StatusPaused}, snapshots.StatusUp},
		{"all paused", []string{snapshots.StatusPaused, snapshots.StatusPaused}, snapshots.StatusPaused},
		{"pending beats up", []string{snapshots.StatusUp, snapshots.StatusPending}, snapshots.StatusPending},
		{"degraded beats pending", []string{snapshots.StatusPending, snapshots.StatusDegraded}, snapshots.StatusDegraded},
		{"down beats everything", []string{snapshots.StatusUp, snapshots.StatusDegraded, snapshots.StatusDown, snapshots.StatusPending}, snapshots.StatusDown},
	}
	for _, tc := range cases {
		if got := snapshots.OverallStatus(mk(tc.statuses...)); got != tc.want {
			t.Errorf("%s: OverallStatus = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func recordStatus(t *testing.T, store *prober.Store, monitorID uuid.UUID, up bool, at time.Time) {
	t.Helper()
	code := 200
	res := prober.CheckResult{MonitorID: monitorID, StatusCode: &code, ResponseTimeMs: 100, IsUp: up, CheckedAt: at}
	if !up {
		code = 500
		res.StatusCode = &code
		res.Error = "unexpected status 500"
	}
	if err := store.RecordResult(context.Background(), res); err != nil {
		t.Fatalf("record result: %v", err)
	}
}

func TestStatusPageSnapshotAggregationAndRefresh(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx := context.Background()

	userID := testutil.SeedUser(t, pool)
	m1 := testutil.SeedMonitor(t, pool, userID, "API", "https://api.example.com")
	m2 := testutil.SeedMonitor(t, pool, userID, "Web", "https://web.example.com")

	pageStore := statuspages.NewStore(pool)
	page, err := pageStore.Create(ctx, userID, "Acme Status", []uuid.UUID{m1, m2})
	if err != nil {
		t.Fatal(err)
	}

	// Failure threshold 2, success threshold 1 for this test.
	proberStore, snapshotStore := wire(pool, 2, 1)
	now := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)

	// No checks yet: RefreshStatusPage falls back to pending snapshots.
	if err := snapshotStore.RefreshStatusPage(ctx, pool, page.ID, now); err != nil {
		t.Fatal(err)
	}
	pageSnap, err := snapshotStore.GetStatusPageBySlug(ctx, page.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if pageSnap.OverallStatus != snapshots.StatusPending || len(pageSnap.Monitors) != 2 {
		t.Fatalf("expected pending page with 2 monitors, got %q with %d", pageSnap.OverallStatus, len(pageSnap.Monitors))
	}
	for _, m := range pageSnap.Monitors {
		if m.Status != snapshots.StatusPending {
			t.Errorf("expected member pending, got %q", m.Status)
		}
	}

	// m1 up → page still pending because m2 has never been checked.
	recordStatus(t, proberStore, m1, true, now.Add(time.Minute))
	pageSnap, err = snapshotStore.GetStatusPageBySlug(ctx, page.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if pageSnap.OverallStatus != snapshots.StatusPending {
		t.Fatalf("expected pending while m2 unchecked, got %q", pageSnap.OverallStatus)
	}
	if pageSnap.Monitors[0].Status != snapshots.StatusUp {
		t.Fatalf("expected m1 up, got %q", pageSnap.Monitors[0].Status)
	}

	// m2 up → overall up.
	recordStatus(t, proberStore, m2, true, now.Add(time.Minute))
	pageSnap, _ = snapshotStore.GetStatusPageBySlug(ctx, page.Slug)
	if pageSnap.OverallStatus != snapshots.StatusUp {
		t.Fatalf("expected overall up, got %q", pageSnap.OverallStatus)
	}

	// One m1 failure (below threshold 2) → degraded → overall degraded.
	recordStatus(t, proberStore, m1, false, now.Add(2*time.Minute))
	pageSnap, _ = snapshotStore.GetStatusPageBySlug(ctx, page.Slug)
	if pageSnap.Monitors[0].Status != snapshots.StatusDegraded || pageSnap.OverallStatus != snapshots.StatusDegraded {
		t.Fatalf("expected degraded, got member %q page %q", pageSnap.Monitors[0].Status, pageSnap.OverallStatus)
	}

	// Second consecutive failure opens an incident → down → overall down.
	recordStatus(t, proberStore, m1, false, now.Add(3*time.Minute))
	pageSnap, _ = snapshotStore.GetStatusPageBySlug(ctx, page.Slug)
	if pageSnap.Monitors[0].Status != snapshots.StatusDown || pageSnap.OverallStatus != snapshots.StatusDown {
		t.Fatalf("expected down, got member %q page %q", pageSnap.Monitors[0].Status, pageSnap.OverallStatus)
	}
	if len(pageSnap.Monitors[0].Incidents) != 1 || pageSnap.Monitors[0].Incidents[0].ResolvedAt != nil {
		t.Fatalf("expected open incident on page member snapshot: %+v", pageSnap.Monitors[0].Incidents)
	}

	// Recovery resolves the incident → overall up.
	recordStatus(t, proberStore, m1, true, now.Add(4*time.Minute))
	pageSnap, _ = snapshotStore.GetStatusPageBySlug(ctx, page.Slug)
	if pageSnap.OverallStatus != snapshots.StatusUp {
		t.Fatalf("expected overall up after recovery, got %q", pageSnap.OverallStatus)
	}
	if pageSnap.Monitors[0].Incidents[0].ResolvedAt == nil {
		t.Fatal("expected incident resolved in page snapshot")
	}

	// Membership changes are reflected after an explicit refresh.
	if removed, err := pageStore.RemoveMonitor(ctx, page.ID, m2); err != nil || !removed {
		t.Fatalf("remove monitor: removed=%v err=%v", removed, err)
	}
	if err := snapshotStore.RefreshStatusPage(ctx, pool, page.ID, now.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	pageSnap, err = snapshotStore.GetStatusPage(ctx, page.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pageSnap.Monitors) != 1 || pageSnap.Monitors[0].MonitorID != m1 {
		t.Fatalf("expected only m1 after removal, got %+v", pageSnap.Monitors)
	}

	// Refreshing an unknown page reports ErrNotFound.
	if err := snapshotStore.RefreshStatusPage(ctx, pool, uuid.New(), now); !errors.Is(err, snapshots.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unknown page, got %v", err)
	}
}
