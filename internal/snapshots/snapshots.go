package snapshots

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/incidents"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/rollups"
)

// ErrNotFound is returned when no snapshot exists for a monitor.
var ErrNotFound = errors.New("snapshot not found")

// Querier is implemented by both *pgxpool.Pool and pgx.Tx.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// Status values exposed on public status pages.
const (
	StatusUp       = "up"
	StatusDegraded = "degraded"
	StatusDown     = "down"
	StatusPending  = "pending"
	StatusPaused   = "paused"
)

// LastCheck is the most recent probe result in a snapshot.
type LastCheck struct {
	IsUp           bool      `json:"is_up"`
	StatusCode     *int      `json:"status_code"`
	ResponseTimeMs int       `json:"response_time_ms"`
	Error          string    `json:"error,omitempty"`
	CheckedAt      time.Time `json:"checked_at"`
}

// MonitorSnapshot is the precomputed payload served to public status pages.
type MonitorSnapshot struct {
	MonitorID       uuid.UUID            `json:"monitor_id"`
	Name            string               `json:"name"`
	Slug            string               `json:"slug"`
	URL             string               `json:"url"`
	IntervalSeconds int                  `json:"interval_seconds"`
	IsActive        bool                 `json:"is_active"`
	Status          string               `json:"status"`
	LastCheck       *LastCheck           `json:"last_check"`
	Summary         rollups.Summary      `json:"summary"`
	Checks          []rollups.Check      `json:"checks"`
	Incidents       []incidents.Incident `json:"incidents"`
	RefreshedAt     time.Time            `json:"refreshed_at"`
}

// Store writes and reads monitor snapshots.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore returns a snapshot store backed by pool.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const recentChecksInSnapshot = 60
const recentIncidentsInSnapshot = 10

// RefreshMonitor recomputes the snapshot for monitorID and upserts it. It can
// run inside the prober's result transaction (pass the pgx.Tx) or against the
// pool.
func (s *Store) RefreshMonitor(ctx context.Context, q Querier, monitorID uuid.UUID, now time.Time) error {
	snap := MonitorSnapshot{
		MonitorID:   monitorID,
		RefreshedAt: now,
	}

	err := q.QueryRow(ctx, `
		SELECT name, slug, url, interval_seconds, is_active
		FROM monitors WHERE id = $1
	`, monitorID).Scan(&snap.Name, &snap.Slug, &snap.URL, &snap.IntervalSeconds, &snap.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load monitor for snapshot: %w", err)
	}

	summary, err := rollups.ComputeSummary(ctx, q, monitorID, now)
	if err != nil {
		return fmt.Errorf("snapshot summary: %w", err)
	}
	snap.Summary = summary

	checks, err := rollups.RecentChecks(ctx, q, monitorID, recentChecksInSnapshot)
	if err != nil {
		return fmt.Errorf("snapshot checks: %w", err)
	}
	snap.Checks = checks
	if len(checks) > 0 {
		c := checks[0]
		snap.LastCheck = &LastCheck{
			IsUp:           c.IsUp,
			StatusCode:     c.StatusCode,
			ResponseTimeMs: c.ResponseTimeMs,
			Error:          c.Error,
			CheckedAt:      c.CheckedAt,
		}
	}

	incList, err := incidents.ListByMonitor(ctx, q, monitorID, recentIncidentsInSnapshot)
	if err != nil {
		return fmt.Errorf("snapshot incidents: %w", err)
	}
	snap.Incidents = incList

	hasOpenIncident := false
	for _, inc := range incList {
		if inc.ResolvedAt == nil {
			hasOpenIncident = true
			break
		}
	}

	switch {
	case !snap.IsActive:
		snap.Status = StatusPaused
	case snap.LastCheck == nil:
		snap.Status = StatusPending
	case hasOpenIncident:
		snap.Status = StatusDown
	case !snap.LastCheck.IsUp:
		snap.Status = StatusDegraded
	default:
		snap.Status = StatusUp
	}

	payload, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf("marshal snapshot: %w", err)
	}

	if _, err := q.Exec(ctx, `
		INSERT INTO monitor_snapshots (monitor_id, payload, refreshed_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (monitor_id) DO UPDATE
		SET payload = EXCLUDED.payload, refreshed_at = EXCLUDED.refreshed_at
	`, monitorID, payload, now); err != nil {
		return fmt.Errorf("upsert snapshot: %w", err)
	}
	return nil
}

// Get returns the stored snapshot for a monitor.
func (s *Store) Get(ctx context.Context, monitorID uuid.UUID) (MonitorSnapshot, error) {
	var payload []byte
	err := s.pool.QueryRow(ctx, `
		SELECT payload FROM monitor_snapshots WHERE monitor_id = $1
	`, monitorID).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return MonitorSnapshot{}, ErrNotFound
	}
	if err != nil {
		return MonitorSnapshot{}, fmt.Errorf("load snapshot: %w", err)
	}
	var snap MonitorSnapshot
	if err := json.Unmarshal(payload, &snap); err != nil {
		return MonitorSnapshot{}, fmt.Errorf("decode snapshot: %w", err)
	}
	return snap, nil
}
