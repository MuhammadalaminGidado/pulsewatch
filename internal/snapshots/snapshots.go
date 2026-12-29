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

// ErrNotFound is returned when no snapshot exists for a monitor or status page.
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
	MonitorID          uuid.UUID            `json:"monitor_id"`
	Name               string               `json:"name"`
	Slug               string               `json:"slug"`
	URL                string               `json:"url"`
	IntervalSeconds    int                  `json:"interval_seconds"`
	IsActive           bool                 `json:"is_active"`
	Status             string               `json:"status"`
	LastCheck          *LastCheck           `json:"last_check"`
	Summary            rollups.Summary      `json:"summary"`
	SummaryRefreshedAt time.Time            `json:"summary_refreshed_at"`
	Checks             []rollups.Check      `json:"checks"`
	Incidents          []incidents.Incident `json:"incidents"`
	RefreshedAt        time.Time            `json:"refreshed_at"`
}

// StatusPageSnapshot is the precomputed payload for an aggregate status page.
type StatusPageSnapshot struct {
	PageID        uuid.UUID         `json:"page_id"`
	Name          string            `json:"name"`
	Slug          string            `json:"slug"`
	OverallStatus string            `json:"overall_status"`
	Monitors      []MonitorSnapshot `json:"monitors"`
	RefreshedAt   time.Time         `json:"refreshed_at"`
}

// Store writes and reads monitor and status page snapshots.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore returns a snapshot store backed by pool.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const recentChecksInSnapshot = 60
const recentIncidentsInSnapshot = 10

// summaryRefreshInterval bounds how stale the 4-window summary inside a
// monitor snapshot may be. Snapshot status, last check, recent checks, and
// incidents always refresh on every check; only the percentile rollups reuse
// the previous summary within this interval so probes do not re-scan the 90d
// window each time. Public snapshots are served through a short TTL cache anyway.
const summaryRefreshInterval = 60 * time.Second

// RefreshMonitor recomputes the snapshot for monitorID, upserts it, and
// refreshes every status page that includes the monitor. It can run inside the
// prober's result transaction (pass the pgx.Tx) or against the pool.
func (s *Store) RefreshMonitor(ctx context.Context, q Querier, monitorID uuid.UUID, now time.Time) error {
	snap, err := s.buildMonitorSnapshot(ctx, q, monitorID, now)
	if err != nil {
		return err
	}
	if err := upsertSnapshot(ctx, q, monitorID, snap); err != nil {
		return err
	}

	pageIDs, err := pageIDsForMonitor(ctx, q, monitorID)
	if err != nil {
		return err
	}
	for _, pageID := range pageIDs {
		if err := s.RefreshStatusPage(ctx, q, pageID, now); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}

func upsertSnapshot(ctx context.Context, q Querier, monitorID uuid.UUID, snap MonitorSnapshot) error {
	payload, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf("marshal snapshot: %w", err)
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO monitor_snapshots (monitor_id, payload, refreshed_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (monitor_id) DO UPDATE
		SET payload = EXCLUDED.payload, refreshed_at = EXCLUDED.refreshed_at
	`, monitorID, payload, snap.RefreshedAt); err != nil {
		return fmt.Errorf("upsert snapshot: %w", err)
	}
	return nil
}

// buildMonitorSnapshot computes the snapshot payload without writing it.
func (s *Store) buildMonitorSnapshot(ctx context.Context, q Querier, monitorID uuid.UUID, now time.Time) (MonitorSnapshot, error) {
	snap := MonitorSnapshot{
		MonitorID:   monitorID,
		RefreshedAt: now,
	}

	err := q.QueryRow(ctx, `
		SELECT name, slug, url, interval_seconds, is_active
		FROM monitors WHERE id = $1
	`, monitorID).Scan(&snap.Name, &snap.Slug, &snap.URL, &snap.IntervalSeconds, &snap.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return MonitorSnapshot{}, ErrNotFound
	}
	if err != nil {
		return MonitorSnapshot{}, fmt.Errorf("load monitor for snapshot: %w", err)
	}

	summary, summaryAt, err := s.summaryFor(ctx, q, monitorID, now)
	if err != nil {
		return MonitorSnapshot{}, err
	}
	snap.Summary = summary
	snap.SummaryRefreshedAt = summaryAt

	checks, err := rollups.RecentChecks(ctx, q, monitorID, recentChecksInSnapshot, time.Time{})
	if err != nil {
		return MonitorSnapshot{}, fmt.Errorf("snapshot checks: %w", err)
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
		return MonitorSnapshot{}, fmt.Errorf("snapshot incidents: %w", err)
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

	return snap, nil
}

// summaryFor returns the rollup summary for monitorID, reusing the previous
// snapshot's summary while it is younger than summaryRefreshInterval.
func (s *Store) summaryFor(ctx context.Context, q Querier, monitorID uuid.UUID, now time.Time) (rollups.Summary, time.Time, error) {
	var payload []byte
	err := q.QueryRow(ctx, `SELECT payload FROM monitor_snapshots WHERE monitor_id = $1`, monitorID).Scan(&payload)
	if err == nil {
		var prev struct {
			Summary            rollups.Summary `json:"summary"`
			SummaryRefreshedAt time.Time       `json:"summary_refreshed_at"`
		}
		if json.Unmarshal(payload, &prev) == nil && !prev.SummaryRefreshedAt.IsZero() && len(prev.Summary.Windows) > 0 {
			age := now.Sub(prev.SummaryRefreshedAt)
			if age >= 0 && age < summaryRefreshInterval {
				return prev.Summary, prev.SummaryRefreshedAt, nil
			}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return rollups.Summary{}, time.Time{}, fmt.Errorf("load summary for reuse: %w", err)
	}

	summary, err := rollups.ComputeSummary(ctx, q, monitorID, now)
	if err != nil {
		return rollups.Summary{}, time.Time{}, fmt.Errorf("snapshot summary: %w", err)
	}
	return summary, now, nil
}

// OverallStatus combines member monitor statuses. The worst active status wins
// (down > degraded > pending > up); paused monitors are ignored unless every
// member is paused.
func OverallStatus(monitors []MonitorSnapshot) string {
	if len(monitors) == 0 {
		return StatusPending
	}
	var down, degraded, pending, up bool
	for _, m := range monitors {
		switch m.Status {
		case StatusDown:
			down = true
		case StatusDegraded:
			degraded = true
		case StatusPending:
			pending = true
		case StatusUp:
			up = true
		}
	}
	switch {
	case down:
		return StatusDown
	case degraded:
		return StatusDegraded
	case pending:
		return StatusPending
	case up:
		return StatusUp
	default:
		return StatusPaused
	}
}

// RefreshStatusPage rebuilds the aggregate snapshot for pageID from its member
// monitor snapshots and upserts it.
func (s *Store) RefreshStatusPage(ctx context.Context, q Querier, pageID uuid.UUID, now time.Time) error {
	var name, pageSlug string
	err := q.QueryRow(ctx, `SELECT name, slug FROM status_pages WHERE id = $1`, pageID).Scan(&name, &pageSlug)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load status page for snapshot: %w", err)
	}

	rows, err := q.Query(ctx, `
		SELECT m.id, ms.payload
		FROM status_page_monitors spm
		JOIN monitors m ON m.id = spm.monitor_id
		LEFT JOIN monitor_snapshots ms ON ms.monitor_id = m.id
		WHERE spm.status_page_id = $1
		ORDER BY spm.position, spm.added_at, m.id
	`, pageID)
	if err != nil {
		return fmt.Errorf("load status page members: %w", err)
	}
	type member struct {
		id      uuid.UUID
		payload []byte
	}
	var members []member
	for rows.Next() {
		var m member
		if err := rows.Scan(&m.id, &m.payload); err != nil {
			rows.Close()
			return fmt.Errorf("scan status page member: %w", err)
		}
		members = append(members, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate status page members: %w", err)
	}

	monitors := make([]MonitorSnapshot, 0, len(members))
	for _, m := range members {
		if len(m.payload) == 0 {
			snap, err := s.buildMonitorSnapshot(ctx, q, m.id, now)
			if errors.Is(err, ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			monitors = append(monitors, snap)
			continue
		}
		var snap MonitorSnapshot
		if err := json.Unmarshal(m.payload, &snap); err != nil {
			return fmt.Errorf("decode member snapshot: %w", err)
		}
		monitors = append(monitors, snap)
	}

	pageSnap := StatusPageSnapshot{
		PageID:        pageID,
		Name:          name,
		Slug:          pageSlug,
		OverallStatus: OverallStatus(monitors),
		Monitors:      monitors,
		RefreshedAt:   now,
	}
	payload, err := json.Marshal(pageSnap)
	if err != nil {
		return fmt.Errorf("marshal status page snapshot: %w", err)
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO status_page_snapshots (status_page_id, payload, refreshed_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (status_page_id) DO UPDATE
		SET payload = EXCLUDED.payload, refreshed_at = EXCLUDED.refreshed_at
	`, pageID, payload, now); err != nil {
		return fmt.Errorf("upsert status page snapshot: %w", err)
	}
	return nil
}

func pageIDsForMonitor(ctx context.Context, q Querier, monitorID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := q.Query(ctx, `
		SELECT status_page_id FROM status_page_monitors WHERE monitor_id = $1
	`, monitorID)
	if err != nil {
		return nil, fmt.Errorf("status pages for monitor: %w", err)
	}
	defer rows.Close()
	ids := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan status page id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate status page ids: %w", err)
	}
	return ids, nil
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

// GetBySlug returns the stored snapshot for a monitor public slug.
func (s *Store) GetBySlug(ctx context.Context, monitorSlug string) (MonitorSnapshot, error) {
	var payload []byte
	err := s.pool.QueryRow(ctx, `
		SELECT ms.payload
		FROM monitor_snapshots ms
		JOIN monitors m ON m.id = ms.monitor_id
		WHERE m.slug = $1
	`, monitorSlug).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return MonitorSnapshot{}, ErrNotFound
	}
	if err != nil {
		return MonitorSnapshot{}, fmt.Errorf("load snapshot by slug: %w", err)
	}
	var snap MonitorSnapshot
	if err := json.Unmarshal(payload, &snap); err != nil {
		return MonitorSnapshot{}, fmt.Errorf("decode snapshot: %w", err)
	}
	return snap, nil
}

// GetStatusPage returns the stored snapshot for a status page.
func (s *Store) GetStatusPage(ctx context.Context, pageID uuid.UUID) (StatusPageSnapshot, error) {
	var payload []byte
	err := s.pool.QueryRow(ctx, `
		SELECT payload FROM status_page_snapshots WHERE status_page_id = $1
	`, pageID).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return StatusPageSnapshot{}, ErrNotFound
	}
	if err != nil {
		return StatusPageSnapshot{}, fmt.Errorf("load status page snapshot: %w", err)
	}
	var snap StatusPageSnapshot
	if err := json.Unmarshal(payload, &snap); err != nil {
		return StatusPageSnapshot{}, fmt.Errorf("decode status page snapshot: %w", err)
	}
	return snap, nil
}

// GetStatusPageBySlug returns the stored snapshot for a status page slug.
func (s *Store) GetStatusPageBySlug(ctx context.Context, pageSlug string) (StatusPageSnapshot, error) {
	var payload []byte
	err := s.pool.QueryRow(ctx, `
		SELECT sp.payload
		FROM status_page_snapshots sp
		JOIN status_pages p ON p.id = sp.status_page_id
		WHERE p.slug = $1
	`, pageSlug).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return StatusPageSnapshot{}, ErrNotFound
	}
	if err != nil {
		return StatusPageSnapshot{}, fmt.Errorf("load status page snapshot by slug: %w", err)
	}
	var snap StatusPageSnapshot
	if err := json.Unmarshal(payload, &snap); err != nil {
		return StatusPageSnapshot{}, fmt.Errorf("decode status page snapshot: %w", err)
	}
	return snap, nil
}
