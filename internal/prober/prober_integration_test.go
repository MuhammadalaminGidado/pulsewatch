package prober

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/testutil"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func seedUserAndMonitor(t *testing.T, pool *pgxpool.Pool, url string, intervalSeconds, timeoutMs int, due time.Time) uuid.UUID {
	t.Helper()
	ctx := context.Background()

	var userID uuid.UUID
	err := pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash) VALUES ($1, 'x') RETURNING id
	`, "prober-"+uuid.NewString()+"@example.com").Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}

	var monitorID uuid.UUID
	err = pool.QueryRow(ctx, `
		INSERT INTO monitors (user_id, name, slug, url, interval_seconds, timeout_ms, is_active, next_check_at)
		VALUES ($1, 'Probe target', $2, $3, $4, $5, true, $6)
		RETURNING id
	`, userID, "probe-"+uuid.NewString(), url, intervalSeconds, timeoutMs, due).Scan(&monitorID)
	if err != nil {
		t.Fatal(err)
	}
	return monitorID
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func TestSchedulerDispatchesDueMonitorOnce(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	monitorID := seedUserAndMonitor(t, pool, srv.URL, 60, 1000, time.Now().Add(-time.Second))

	store := NewStore(pool)
	var sched *Scheduler
	workers := NewPool(2, NewChecker(), store, quietLogger(), func(id uuid.UUID) { sched.Release(id) })
	sched = NewScheduler(store, workers, quietLogger())
	workers.Start(ctx)
	defer func() {
		cancel()
		workers.Wait()
	}()

	sched.RunOnce(ctx)

	waitFor(t, 3*time.Second, func() bool {
		var n int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM check_logs WHERE monitor_id = $1`, monitorID).Scan(&n); err != nil {
			return false
		}
		return n == 1
	})
	waitFor(t, time.Second, func() bool { return sched.InFlight() == 0 })

	var isUp bool
	var status int
	var lastChecked *time.Time
	var nextCheck time.Time
	if err := pool.QueryRow(context.Background(), `
		SELECT cl.is_up, cl.status_code, m.last_checked_at, m.next_check_at
		FROM check_logs cl JOIN monitors m ON m.id = cl.monitor_id
		WHERE cl.monitor_id = $1
	`, monitorID).Scan(&isUp, &status, &lastChecked, &nextCheck); err != nil {
		t.Fatal(err)
	}
	if !isUp || status != 200 {
		t.Fatalf("expected successful check, is_up=%v status=%d", isUp, status)
	}
	if lastChecked == nil {
		t.Fatal("expected last_checked_at to be set")
	}
	if time.Until(nextCheck) < 30*time.Second {
		t.Fatalf("expected next_check_at ~60s in the future, got %v", time.Until(nextCheck))
	}

	// Not due anymore: a second pass must not probe again.
	sched.RunOnce(ctx)
	time.Sleep(150 * time.Millisecond)
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected exactly 1 probe, got %d", got)
	}

	// Make it due again and confirm it is probed once more.
	if _, err := pool.Exec(context.Background(), `UPDATE monitors SET next_check_at = now() - interval '1 second' WHERE id = $1`, monitorID); err != nil {
		t.Fatal(err)
	}
	sched.RunOnce(ctx)
	waitFor(t, 3*time.Second, func() bool {
		var n int
		_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM check_logs WHERE monitor_id = $1`, monitorID).Scan(&n)
		return n == 2
	})
}

func TestSchedulerTriggerRunsManualCheck(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// Not due for an hour: only the manual trigger can run it now.
	monitorID := seedUserAndMonitor(t, pool, srv.URL, 60, 1000, time.Now().Add(time.Hour))

	store := NewStore(pool)
	var sawManual atomic.Bool
	store.AfterCheck = func(_ context.Context, _ pgx.Tx, res CheckResult) error {
		if res.Manual {
			sawManual.Store(true)
		}
		return nil
	}

	var sched *Scheduler
	workers := NewPool(2, NewChecker(), store, quietLogger(), func(id uuid.UUID) { sched.Release(id) })
	sched = NewScheduler(store, workers, quietLogger())
	workers.Start(ctx)
	defer func() {
		cancel()
		workers.Wait()
	}()

	if err := sched.Trigger(ctx, monitorID); err != nil {
		t.Fatalf("trigger: %v", err)
	}
	waitFor(t, 3*time.Second, func() bool {
		var n int
		_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM check_logs WHERE monitor_id = $1`, monitorID).Scan(&n)
		return n == 1
	})
	waitFor(t, time.Second, func() bool { return sched.InFlight() == 0 })

	if got := hits.Load(); got != 1 {
		t.Fatalf("expected 1 manual probe, got %d", got)
	}
	if !sawManual.Load() {
		t.Fatal("expected manual flag to reach AfterCheck")
	}

	// Paused or unknown monitors cannot be triggered.
	if _, err := pool.Exec(context.Background(), `UPDATE monitors SET is_active = false WHERE id = $1`, monitorID); err != nil {
		t.Fatal(err)
	}
	if err := sched.Trigger(ctx, monitorID); !errors.Is(err, ErrMonitorNotFound) {
		t.Fatalf("paused monitor trigger: expected ErrMonitorNotFound, got %v", err)
	}
	if err := sched.Trigger(ctx, uuid.New()); !errors.Is(err, ErrMonitorNotFound) {
		t.Fatalf("unknown monitor trigger: expected ErrMonitorNotFound, got %v", err)
	}
}

func TestSchedulerTriggerRejectsInFlightMonitor(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { close(entered) })
		<-release
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	monitorID := seedUserAndMonitor(t, pool, srv.URL, 60, 3000, time.Now().Add(time.Hour))

	store := NewStore(pool)
	var sched *Scheduler
	workers := NewPool(1, NewChecker(), store, quietLogger(), func(id uuid.UUID) { sched.Release(id) })
	sched = NewScheduler(store, workers, quietLogger())
	workers.Start(ctx)
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer func() {
		unblock()
		cancel()
		workers.Wait()
	}()

	if err := sched.Trigger(ctx, monitorID); err != nil {
		t.Fatalf("first trigger: %v", err)
	}
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("probe did not start")
	}
	if err := sched.Trigger(ctx, monitorID); !errors.Is(err, ErrCheckInFlight) {
		t.Fatalf("second trigger: expected ErrCheckInFlight, got %v", err)
	}

	unblock()
	waitFor(t, 3*time.Second, func() bool { return sched.InFlight() == 0 })
}

func TestSchedulerSkipsInactiveMonitors(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	monitorID := seedUserAndMonitor(t, pool, srv.URL, 60, 1000, time.Now().Add(-time.Second))
	if _, err := pool.Exec(context.Background(), `UPDATE monitors SET is_active = false WHERE id = $1`, monitorID); err != nil {
		t.Fatal(err)
	}

	store := NewStore(pool)
	workers := NewPool(2, NewChecker(), store, quietLogger(), nil)
	workers.Start(ctx)
	defer func() {
		cancel()
		workers.Wait()
	}()
	sched := NewScheduler(store, workers, quietLogger())

	sched.RunOnce(ctx)
	time.Sleep(150 * time.Millisecond)

	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM check_logs WHERE monitor_id = $1`, monitorID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("inactive monitor should not be probed, got %d checks", n)
	}
}

func TestPoolBoundsConcurrency(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var current, maxSeen atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := current.Add(1)
		for {
			prev := maxSeen.Load()
			if cur <= prev || maxSeen.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(120 * time.Millisecond)
		current.Add(-1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	const jobs = 6
	const workers = 2
	ids := make([]uuid.UUID, 0, jobs)
	for i := 0; i < jobs; i++ {
		ids = append(ids, seedUserAndMonitor(t, pool, srv.URL, 60, 2000, time.Now().Add(-time.Second)))
	}

	store := NewStore(pool)
	var done atomic.Int32
	wp := NewPool(workers, NewChecker(), store, quietLogger(), func(uuid.UUID) { done.Add(1) })
	wp.Start(ctx)

	for _, id := range ids {
		for !wp.Enqueue(Job{Target: Target{ID: id, URL: srv.URL, TimeoutMs: 2000}}) {
			time.Sleep(5 * time.Millisecond)
		}
	}

	waitFor(t, 5*time.Second, func() bool { return done.Load() == jobs })

	if got := maxSeen.Load(); got > workers {
		t.Fatalf("concurrency exceeded pool size: max %d > %d workers", got, workers)
	}
	if current.Load() != 0 {
		t.Fatalf("expected no remaining in-flight handlers, got %d", current.Load())
	}

	for _, id := range ids {
		var recorded int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM check_logs WHERE monitor_id = $1`, id).Scan(&recorded); err != nil {
			t.Fatal(err)
		}
		if recorded != 1 {
			t.Fatalf("expected 1 recorded result for %s, got %d", id, recorded)
		}
	}
}

func TestPoolTimeoutIsolatesSlowEndpoint(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	slowRelease := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-slowRelease:
		case <-r.Context().Done():
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer func() {
		close(slowRelease)
		slow.Close()
	}()
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer fast.Close()

	slowID := seedUserAndMonitor(t, pool, slow.URL, 60, 2000, time.Now().Add(-time.Second))
	fastID := seedUserAndMonitor(t, pool, fast.URL, 60, 2000, time.Now().Add(-time.Second))

	store := NewStore(pool)
	var mu sync.Mutex
	done := map[uuid.UUID]time.Time{}
	wp := NewPool(2, NewChecker(), store, quietLogger(), func(id uuid.UUID) {
		mu.Lock()
		done[id] = time.Now()
		mu.Unlock()
	})
	wp.Start(ctx)

	if !wp.Enqueue(Job{Target: Target{ID: slowID, URL: slow.URL, TimeoutMs: 80}}) {
		t.Fatal("enqueue slow failed")
	}
	if !wp.Enqueue(Job{Target: Target{ID: fastID, URL: fast.URL, TimeoutMs: 2000}}) {
		t.Fatal("enqueue fast failed")
	}

	waitFor(t, 3*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(done) == 2
	})

	mu.Lock()
	fastDone := done[fastID]
	slowDone := done[slowID]
	mu.Unlock()
	gap := slowDone.Sub(fastDone)
	if gap < 30*time.Millisecond {
		t.Fatalf("expected fast endpoint to finish well before slow timeout, gap=%v", gap)
	}
	if gap > 400*time.Millisecond {
		t.Fatalf("slow check took too long to time out, gap=%v", gap)
	}

	type outcome struct {
		up    bool
		error string
	}
	results := map[uuid.UUID]outcome{}
	for _, id := range []uuid.UUID{slowID, fastID} {
		var o outcome
		if err := pool.QueryRow(context.Background(), `
			SELECT is_up, coalesce(error, '') FROM check_logs WHERE monitor_id = $1
		`, id).Scan(&o.up, &o.error); err != nil {
			t.Fatalf("load result for %s: %v", id, err)
		}
		results[id] = o
	}
	if !results[fastID].up {
		t.Fatalf("fast endpoint should be up, got error %q", results[fastID].error)
	}
	if results[slowID].up {
		t.Fatal("slow endpoint should have timed out")
	}
	if results[slowID].error == "" {
		t.Fatal("slow endpoint should record an error")
	}
}

func TestPoolCancelsInFlightProbeOnShutdown(t *testing.T) {
	pool := testutil.OpenDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	monitorID := seedUserAndMonitor(t, pool, srv.URL, 60, 10000, time.Now().Add(-time.Second))
	store := NewStore(pool)
	wp := NewPool(1, NewChecker(), store, quietLogger(), func(uuid.UUID) {})
	wp.Start(ctx)
	if !wp.Enqueue(Job{Target: Target{ID: monitorID, URL: srv.URL, TimeoutMs: 10000}}) {
		t.Fatal("enqueue failed")
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("probe did not start")
	}

	// Cancelling the pool context must abort the in-flight probe right away
	// instead of waiting for its 10s per-check timeout.
	begin := time.Now()
	cancel()
	done := make(chan struct{})
	go func() {
		wp.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("pool did not cancel the in-flight probe on shutdown")
	}
	if elapsed := time.Since(begin); elapsed > 2*time.Second {
		t.Fatalf("shutdown waited %v for a slow endpoint", elapsed)
	}
}
