// Command pulsewatch-seed populates the database with a demo account, four
// monitors, a status page, and seven days of synthetic check history so the
// dashboard and public status pages render real-looking data on first run.
//
// History is written chronologically through prober.Store.RecordResult with the
// incident state machine wired in, so incidents open and resolve exactly the
// way they would during live probing. Snapshots are materialized once at the
// end. The seed is idempotent: it exits without touching anything if the demo
// account already exists.
package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"time"

	"github.com/google/uuid"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/auth"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/config"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/db"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/incidents"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/monitors"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/prober"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/snapshots"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/statuspages"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/users"
)

const (
	demoEmail    = "demo@pulsewatch.dev"
	demoPassword = "pulsewatch-demo"
	demoPageName = "Acme Engineering"

	// history is how far back synthetic checks are backfilled.
	history = 7 * 24 * time.Hour
	// coarseStep samples history older than 24h; fineStep samples the last day
	// so the 24h chart has enough points in its 15-minute buckets.
	coarseStep = 15 * time.Minute
	fineStep   = 5 * time.Minute
)

// outage is a window during which checks fail.
type outage struct {
	start, end time.Time
	statusCode int  // 0 means a timeout-style failure with no status code
	timeout    bool // failure caused by the probe timing out
}

// monitorSpec describes one seeded monitor and its synthetic history.
type monitorSpec struct {
	name            string
	url             string
	intervalSeconds int
	baseMs          int
	outages         []outage
	// spikes are windows of successful but very slow checks (latency chart
	// bumps without downtime).
	spikes [][2]time.Time
	// glitches are short failure windows that stay below the incident
	// threshold, demonstrating that isolated failures do not open incidents.
	glitches [][2]time.Time
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	userStore := users.NewStore(pool)
	if _, err := userStore.GetByEmail(ctx, demoEmail); err == nil {
		fmt.Println("Demo account already exists — nothing to do.")
		fmt.Printf("  login: %s / %s\n", demoEmail, demoPassword)
		fmt.Println("  To reseed, reset the database first: make db-down && make db-up")
		return nil
	} else if !errors.Is(err, users.ErrNotFound) {
		return fmt.Errorf("look up demo user: %w", err)
	}

	hash, err := auth.HashPassword(demoPassword)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	user, err := userStore.Create(ctx, demoEmail, hash)
	if err != nil {
		return fmt.Errorf("create demo user: %w", err)
	}

	// Wire the real incident state machine so seeded history produces the same
	// incident rows live probing would.
	store := prober.NewStore(pool)
	store.AfterCheck = incidents.NewProcessor(cfg.FailureThreshold, cfg.SuccessThreshold).AfterCheck

	now := time.Now().UTC().Truncate(time.Second)
	rng := rand.New(rand.NewSource(1)) // deterministic history across runs
	specs := monitorSpecs(now)

	monitorStore := monitors.NewStore(pool)
	ids := make([]uuid.UUID, 0, len(specs))
	slugs := make([]string, 0, len(specs))

	fmt.Printf("Seeding %d monitors with %s of history:\n", len(specs), history)
	for _, spec := range specs {
		m, err := monitorStore.Create(ctx, user.ID, monitors.CreateParams{
			Name:            spec.name,
			URL:             spec.url,
			IntervalSeconds: spec.intervalSeconds,
			TimeoutMs:       monitors.DefaultTimeoutMs,
			IsActive:        true,
		})
		if err != nil {
			return fmt.Errorf("create monitor %q: %w", spec.name, err)
		}
		if err := seedHistory(ctx, store, m.ID, spec, now, rng); err != nil {
			return fmt.Errorf("seed monitor %q: %w", spec.name, err)
		}
		ids = append(ids, m.ID)
		slugs = append(slugs, m.Slug)
	}

	pageStore := statuspages.NewStore(pool)
	page, err := pageStore.Create(ctx, user.ID, demoPageName, ids)
	if err != nil {
		return fmt.Errorf("create status page: %w", err)
	}

	// Materialize public snapshots (RefreshMonitor also rebuilds the page).
	snapshotStore := snapshots.NewStore(pool)
	for _, id := range ids {
		if err := snapshotStore.RefreshMonitor(ctx, pool, id, now); err != nil {
			return fmt.Errorf("refresh snapshot: %w", err)
		}
	}

	fmt.Println()
	fmt.Println("Demo data ready.")
	fmt.Printf("  login:      %s / %s\n", demoEmail, demoPassword)
	for i, spec := range specs {
		fmt.Printf("  monitor:    %-18s /m/%s\n", spec.name, slugs[i])
	}
	fmt.Printf("  status page: %-17s /status/%s\n", page.Name, page.Slug)
	return nil
}

// seedHistory backfills synthetic checks for one monitor, oldest first.
func seedHistory(ctx context.Context, store *prober.Store, monitorID uuid.UUID, spec monitorSpec, now time.Time, rng *rand.Rand) error {
	start := now.Add(-history)
	count := 0
	for t := start; !t.After(now); {
		res := spec.sample(t, rng)
		res.MonitorID = monitorID
		res.CheckedAt = t
		if err := store.RecordResult(ctx, res); err != nil {
			return fmt.Errorf("record check at %s: %w", t.Format(time.RFC3339), err)
		}
		count++
		if t.After(now.Add(-24 * time.Hour)) {
			t = t.Add(fineStep)
		} else {
			t = t.Add(coarseStep)
		}
	}
	fmt.Printf("  %-20s %4d checks\n", spec.name, count)
	return nil
}

// sample produces the check result for monitor spec at time t.
func (s monitorSpec) sample(t time.Time, rng *rand.Rand) prober.CheckResult {
	for _, o := range s.outages {
		if !t.Before(o.start) && t.Before(o.end) {
			if o.timeout {
				return prober.CheckResult{
					IsUp:           false,
					Error:          "context deadline exceeded",
					ResponseTimeMs: monitors.DefaultTimeoutMs,
				}
			}
			code := o.statusCode
			return prober.CheckResult{
				IsUp:           false,
				StatusCode:     &code,
				ResponseTimeMs: s.baseMs + rng.Intn(50),
			}
		}
	}
	for _, g := range s.glitches {
		if !t.Before(g[0]) && t.Before(g[1]) {
			code := 500
			return prober.CheckResult{
				IsUp:           false,
				StatusCode:     &code,
				ResponseTimeMs: s.baseMs + rng.Intn(50),
			}
		}
	}

	// Successful check: base latency with jitter, plus a diurnal factor so the
	// charts are not flat.
	ms := float64(s.baseMs) * (0.75 + rng.Float64()*0.5)
	ms *= 1 + 0.25*float64(t.Hour())/24
	for _, spike := range s.spikes {
		if !t.Before(spike[0]) && t.Before(spike[1]) {
			ms = 3000 + rng.Float64()*2000
		}
	}
	code := 200
	return prober.CheckResult{
		IsUp:           true,
		StatusCode:     &code,
		ResponseTimeMs: int(ms),
	}
}

// monitorSpecs builds the four demo monitors with scripted outages relative to
// now. Every outage ends before now so the seeded data finishes healthy.
func monitorSpecs(now time.Time) []monitorSpec {
	return []monitorSpec{
		{
			name:            "Company Website",
			url:             "https://example.com",
			intervalSeconds: 60,
			baseMs:          180,
			outages: []outage{
				// One-hour full outage two days ago (timeout style).
				{start: now.Add(-50 * time.Hour), end: now.Add(-49 * time.Hour), timeout: true},
			},
			spikes: [][2]time.Time{
				// Slow but up, inside the 7d chart.
				{now.Add(-26 * time.Hour), now.Add(-25 * time.Hour)},
			},
		},
		{
			name:            "Developer Docs",
			url:             "https://developer.mozilla.org",
			intervalSeconds: 120,
			baseMs:          340,
			spikes: [][2]time.Time{
				// Slow period visible on the 24h chart.
				{now.Add(-8 * time.Hour), now.Add(-7 * time.Hour)},
			},
		},
		{
			name:            "CDN Edge",
			url:             "https://www.cloudflare.com",
			intervalSeconds: 60,
			baseMs:          120,
			outages: []outage{
				// HTTP 503 outage six hours ago, since resolved.
				{start: now.Add(-7 * time.Hour), end: now.Add(-6 * time.Hour), statusCode: 503},
			},
		},
		{
			name:            "Package Registry",
			url:             "https://registry.npmjs.org",
			intervalSeconds: 300,
			baseMs:          260,
			glitches: [][2]time.Time{
				// Isolated 500s: too short to cross the failure threshold,
				// proving single blips do not open incidents.
				{now.Add(-90 * time.Hour), now.Add(-90*time.Hour + 16*time.Minute)},
				{now.Add(-33 * time.Hour), now.Add(-33*time.Hour + 16*time.Minute)},
			},
		},
	}
}
