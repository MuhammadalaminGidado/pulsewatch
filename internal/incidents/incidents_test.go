package incidents_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/incidents"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/prober"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/testutil"
)

func record(t *testing.T, store *prober.Store, monitorID uuid.UUID, up bool, at time.Time) {
	t.Helper()
	recordWithManual(t, store, monitorID, up, at, false)
}

func recordWithManual(t *testing.T, store *prober.Store, monitorID uuid.UUID, up bool, at time.Time, manual bool) {
	t.Helper()
	res := prober.CheckResult{
		MonitorID:      monitorID,
		ResponseTimeMs: 100,
		IsUp:           up,
		CheckedAt:      at,
		Manual:         manual,
	}
	code := 200
	if !up {
		code = 500
		res.Error = "unexpected status 500"
	}
	res.StatusCode = &code
	if err := store.RecordResult(context.Background(), res); err != nil {
		t.Fatalf("record result: %v", err)
	}
}

func TestIncidentStateMachine(t *testing.T) {
	pool := testutil.OpenDB(t)

	userID := testutil.SeedUser(t, pool)
	monitorID := testutil.SeedMonitor(t, pool, userID, "Payments API", "https://payments.example.com/health")

	store := prober.NewStore(pool)
	store.AfterCheck = incidents.NewProcessor(3, 2).AfterCheck

	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	step := func(i int) time.Time { return base.Add(time.Duration(i) * time.Minute) }

	// Two failures are below the threshold of three.
	record(t, store, monitorID, false, step(0))
	record(t, store, monitorID, false, step(1))
	if got := countIncidents(t, pool, monitorID); got != 0 {
		t.Fatalf("after 2 failures expected 0 incidents, got %d", got)
	}

	// Third consecutive failure opens an incident dated at the first failure.
	record(t, store, monitorID, false, step(2))
	list := listIncidents(t, pool, monitorID)
	if len(list) != 1 {
		t.Fatalf("after 3 failures expected 1 incident, got %d", len(list))
	}
	open := list[0]
	if open.ResolvedAt != nil {
		t.Fatal("new incident should be open")
	}
	if !open.StartedAt.Equal(step(0)) {
		t.Fatalf("incident should start at first failure %v, got %v", step(0), open.StartedAt)
	}
	if !strings.Contains(open.Summary, "Payments API") || !strings.Contains(open.Summary, "500") {
		t.Fatalf("unexpected summary %q", open.Summary)
	}

	// More failures do not open a second incident.
	record(t, store, monitorID, false, step(3))
	if got := countIncidents(t, pool, monitorID); got != 1 {
		t.Fatalf("expected still 1 incident, got %d", got)
	}

	// One success is not enough to resolve (threshold 2).
	record(t, store, monitorID, true, step(4))
	list = listIncidents(t, pool, monitorID)
	if len(list) != 1 || list[0].ResolvedAt != nil {
		t.Fatal("incident should remain open after a single success")
	}

	// Second consecutive success resolves it at that check's timestamp.
	record(t, store, monitorID, true, step(5))
	list = listIncidents(t, pool, monitorID)
	if len(list) != 1 || list[0].ResolvedAt == nil {
		t.Fatal("incident should be resolved after 2 successes")
	}
	if !list[0].ResolvedAt.Equal(step(5)) {
		t.Fatalf("expected resolved_at %v, got %v", step(5), *list[0].ResolvedAt)
	}

	// A success breaks the failure streak: F, S, F, F is not three in a row.
	record(t, store, monitorID, false, step(6))
	record(t, store, monitorID, true, step(7))
	record(t, store, monitorID, false, step(8))
	record(t, store, monitorID, false, step(9))
	if got := countIncidents(t, pool, monitorID); got != 1 {
		t.Fatalf("streak was broken; expected 1 incident, got %d", got)
	}

	// One more failure completes a new streak of three (steps 8, 9, 10).
	record(t, store, monitorID, false, step(10))
	list = listIncidents(t, pool, monitorID)
	if len(list) != 2 {
		t.Fatalf("expected 2 incidents, got %d", len(list))
	}
	if list[0].ResolvedAt != nil {
		t.Fatal("newest incident should be open")
	}
	if !list[0].StartedAt.Equal(step(8)) {
		t.Fatalf("new incident should start at %v, got %v", step(8), list[0].StartedAt)
	}
	if list[1].ResolvedAt == nil {
		t.Fatal("older incident should stay resolved")
	}

	// Another failure does not duplicate the open incident.
	record(t, store, monitorID, false, step(11))
	if got := countIncidents(t, pool, monitorID); got != 2 {
		t.Fatalf("expected still 2 incidents, got %d", got)
	}
}

func TestIncidentCustomThresholds(t *testing.T) {
	pool := testutil.OpenDB(t)

	userID := testutil.SeedUser(t, pool)
	monitorID := testutil.SeedMonitor(t, pool, userID, "Docs", "https://docs.example.com")

	store := prober.NewStore(pool)
	store.AfterCheck = incidents.NewProcessor(1, 1).AfterCheck

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	record(t, store, monitorID, false, base)
	list := listIncidents(t, pool, monitorID)
	if len(list) != 1 || list[0].ResolvedAt != nil {
		t.Fatalf("failure threshold 1 should open immediately: %+v", list)
	}
	record(t, store, monitorID, true, base.Add(time.Minute))
	list = listIncidents(t, pool, monitorID)
	if len(list) != 1 || list[0].ResolvedAt == nil {
		t.Fatalf("success threshold 1 should resolve immediately: %+v", list)
	}

	// A resolved incident may be followed by a new one.
	record(t, store, monitorID, false, base.Add(2*time.Minute))
	if got := countIncidents(t, pool, monitorID); got != 2 {
		t.Fatalf("expected 2 incidents, got %d", got)
	}
}

func TestIncidentResolvesOnManualSuccess(t *testing.T) {
	pool := testutil.OpenDB(t)

	userID := testutil.SeedUser(t, pool)
	monitorID := testutil.SeedMonitor(t, pool, userID, "API", "https://api.example.com")

	store := prober.NewStore(pool)
	store.AfterCheck = incidents.NewProcessor(1, 2).AfterCheck

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	record(t, store, monitorID, false, base)
	if got := countIncidents(t, pool, monitorID); got != 1 {
		t.Fatalf("expected open incident, got %d", got)
	}

	// A single successful manual check bypasses the 2-success threshold.
	recordWithManual(t, store, monitorID, true, base.Add(time.Minute), true)
	list := listIncidents(t, pool, monitorID)
	if len(list) != 1 || list[0].ResolvedAt == nil {
		t.Fatalf("manual success should resolve the incident: %+v", list)
	}
	if !list[0].ResolvedAt.Equal(base.Add(time.Minute)) {
		t.Fatalf("resolved_at = %v, want %v", list[0].ResolvedAt, base.Add(time.Minute))
	}
}

func TestIncidentResolvesOnFirstSuccessAfterURLChange(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx := context.Background()

	userID := testutil.SeedUser(t, pool)
	monitorID := testutil.SeedMonitor(t, pool, userID, "API", "https://old.example.com")

	store := prober.NewStore(pool)
	store.AfterCheck = incidents.NewProcessor(1, 2).AfterCheck

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	record(t, store, monitorID, false, base)

	// The URL was changed after the failure, before the next check.
	changedAt := base.Add(30 * time.Second)
	if _, err := pool.Exec(ctx, `UPDATE monitors SET url_changed_at = $2 WHERE id = $1`, monitorID, changedAt); err != nil {
		t.Fatal(err)
	}
	record(t, store, monitorID, true, base.Add(time.Minute))

	list := listIncidents(t, pool, monitorID)
	if len(list) != 1 || list[0].ResolvedAt == nil {
		t.Fatalf("first success after URL change should resolve the incident: %+v", list)
	}
	if !list[0].ResolvedAt.Equal(base.Add(time.Minute)) {
		t.Fatalf("resolved_at = %v, want %v", list[0].ResolvedAt, base.Add(time.Minute))
	}

	// A success recorded before the URL change does not get that shortcut.
	record(t, store, monitorID, false, base.Add(2*time.Minute))
	if _, err := pool.Exec(ctx, `UPDATE monitors SET url_changed_at = $2 WHERE id = $1`, monitorID, base.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	record(t, store, monitorID, true, base.Add(3*time.Minute))
	list = listIncidents(t, pool, monitorID)
	if len(list) != 2 || list[0].ResolvedAt != nil {
		t.Fatalf("success before URL change must not resolve immediately: %+v", list)
	}
}

func TestOnlyOneOpenIncidentAllowedByDatabase(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx := context.Background()
	userID := testutil.SeedUser(t, pool)
	monitorID := testutil.SeedMonitor(t, pool, userID, "API", "https://api.example.com")

	insert := `INSERT INTO incidents (monitor_id, started_at, summary) VALUES ($1, now(), 'down')`
	if _, err := pool.Exec(ctx, insert, monitorID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, insert, monitorID); err == nil {
		t.Fatal("expected unique partial index to reject a second open incident")
	}
	// Once resolved, another incident is allowed.
	if _, err := pool.Exec(ctx, `UPDATE incidents SET resolved_at = now() WHERE monitor_id = $1`, monitorID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, insert, monitorID); err != nil {
		t.Fatalf("expected new incident after resolution: %v", err)
	}
}

func TestListByMonitorOrderingAndLimit(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx := context.Background()
	userID := testutil.SeedUser(t, pool)
	monitorID := testutil.SeedMonitor(t, pool, userID, "API", "https://api.example.com")

	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		start := base.Add(time.Duration(i) * time.Hour)
		if _, err := pool.Exec(ctx, `
			INSERT INTO incidents (monitor_id, started_at, resolved_at, summary)
			VALUES ($1, $2::timestamptz, $2::timestamptz + interval '10 minutes', $3)
		`, monitorID, start, "incident"); err != nil {
			t.Fatal(err)
		}
	}
	list, err := incidents.ListByMonitor(ctx, pool, monitorID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 incidents, got %d", len(list))
	}
	if !list[0].StartedAt.Equal(base.Add(2*time.Hour)) || !list[1].StartedAt.Equal(base.Add(time.Hour)) {
		t.Fatalf("expected newest first, got %v then %v", list[0].StartedAt, list[1].StartedAt)
	}
}

func countIncidents(t *testing.T, pool *pgxpool.Pool, monitorID uuid.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM incidents WHERE monitor_id = $1`, monitorID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func listIncidents(t *testing.T, pool *pgxpool.Pool, monitorID uuid.UUID) []incidents.Incident {
	t.Helper()
	list, err := incidents.ListByMonitor(context.Background(), pool, monitorID, 50)
	if err != nil {
		t.Fatal(err)
	}
	return list
}
