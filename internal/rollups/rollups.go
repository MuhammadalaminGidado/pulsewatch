package rollups

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Querier is implemented by both *pgxpool.Pool and pgx.Tx.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// WindowSpec describes a summary window and its chart bucket size.
type WindowSpec struct {
	Key           string
	Duration      time.Duration
	BucketSeconds int
}

// Windows are the supported summary/rollup windows.
var Windows = []WindowSpec{
	{Key: "24h", Duration: 24 * time.Hour, BucketSeconds: 900},
	{Key: "7d", Duration: 7 * 24 * time.Hour, BucketSeconds: 7200},
	{Key: "30d", Duration: 30 * 24 * time.Hour, BucketSeconds: 21600},
	{Key: "90d", Duration: 90 * 24 * time.Hour, BucketSeconds: 86400},
}

// WindowByKey looks up a supported window.
func WindowByKey(key string) (WindowSpec, bool) {
	for _, w := range Windows {
		if w.Key == key {
			return w, true
		}
	}
	return WindowSpec{}, false
}

// WindowStats is the aggregated health of a monitor over a time window.
type WindowStats struct {
	Checks        int     `json:"checks"`
	UptimePct     float64 `json:"uptime_pct"`
	AvgResponseMs float64 `json:"avg_response_ms"`
	P50ResponseMs float64 `json:"p50_response_ms"`
	P95ResponseMs float64 `json:"p95_response_ms"`
}

// Summary holds windowed stats keyed by window name ("24h", "7d", ...).
type Summary struct {
	MonitorID uuid.UUID              `json:"monitor_id"`
	Windows   map[string]WindowStats `json:"windows"`
}

// Check is a single recorded probe result.
type Check struct {
	ID             int64     `json:"id"`
	MonitorID      uuid.UUID `json:"monitor_id"`
	StatusCode     *int      `json:"status_code"`
	ResponseTimeMs int       `json:"response_time_ms"`
	IsUp           bool      `json:"is_up"`
	Error          string    `json:"error,omitempty"`
	CheckedAt      time.Time `json:"checked_at"`
}

// Bucket is one point in a latency/uptime time series.
type Bucket struct {
	BucketStart   time.Time `json:"bucket_start"`
	Checks        int       `json:"checks"`
	UptimePct     float64   `json:"uptime_pct"`
	AvgResponseMs float64   `json:"avg_response_ms"`
	P95ResponseMs float64   `json:"p95_response_ms"`
}

// ComputeSummary aggregates uptime and latency over every supported window.
// Uptime counts all checks; latency percentiles only count successful checks so
// timeout durations do not distort normal latency.
func ComputeSummary(ctx context.Context, q Querier, monitorID uuid.UUID, now time.Time) (Summary, error) {
	summary := Summary{
		MonitorID: monitorID,
		Windows:   make(map[string]WindowStats, len(Windows)),
	}
	for _, w := range Windows {
		stats, err := windowStats(ctx, q, monitorID, now.Add(-w.Duration))
		if err != nil {
			return Summary{}, fmt.Errorf("summary %s: %w", w.Key, err)
		}
		summary.Windows[w.Key] = stats
	}
	return summary, nil
}

// WindowStatsForMonitors aggregates one time window for many monitors in a
// single query, keyed by monitor ID. Monitors with no checks in the window are
// absent from the map.
func WindowStatsForMonitors(ctx context.Context, q Querier, monitorIDs []uuid.UUID, since time.Time) (map[uuid.UUID]WindowStats, error) {
	out := make(map[uuid.UUID]WindowStats, len(monitorIDs))
	if len(monitorIDs) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `
		SELECT
			monitor_id,
			count(*),
			COALESCE(avg(is_up::int) * 100, 0),
			COALESCE(avg(response_time_ms) FILTER (WHERE is_up), 0),
			COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY response_time_ms) FILTER (WHERE is_up), 0),
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY response_time_ms) FILTER (WHERE is_up), 0)
		FROM check_logs
		WHERE monitor_id = ANY($1) AND checked_at >= $2
		GROUP BY monitor_id
	`, monitorIDs, since)
	if err != nil {
		return nil, fmt.Errorf("window stats for monitors: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id uuid.UUID
			s  WindowStats
		)
		if err := rows.Scan(&id, &s.Checks, &s.UptimePct, &s.AvgResponseMs, &s.P50ResponseMs, &s.P95ResponseMs); err != nil {
			return nil, fmt.Errorf("scan window stats: %w", err)
		}
		out[id] = s
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate window stats: %w", err)
	}
	return out, nil
}

func windowStats(ctx context.Context, q Querier, monitorID uuid.UUID, since time.Time) (WindowStats, error) {
	var s WindowStats
	err := q.QueryRow(ctx, `
		SELECT
			count(*),
			COALESCE(avg(is_up::int) * 100, 0),
			COALESCE(avg(response_time_ms) FILTER (WHERE is_up), 0),
			COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY response_time_ms) FILTER (WHERE is_up), 0),
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY response_time_ms) FILTER (WHERE is_up), 0)
		FROM check_logs
		WHERE monitor_id = $1 AND checked_at >= $2
	`, monitorID, since).Scan(
		&s.Checks, &s.UptimePct, &s.AvgResponseMs, &s.P50ResponseMs, &s.P95ResponseMs,
	)
	if err != nil {
		return WindowStats{}, err
	}
	return s, nil
}

// RecentChecks returns the newest checks for a monitor, most recent first.
// When since is non-zero only checks at or after since are returned.
func RecentChecks(ctx context.Context, q Querier, monitorID uuid.UUID, limit int, since time.Time) ([]Check, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := q.Query(ctx, `
		SELECT id, monitor_id, status_code, response_time_ms, is_up, COALESCE(error, ''), checked_at
		FROM check_logs
		WHERE monitor_id = $1 AND ($3::timestamptz IS NULL OR checked_at >= $3)
		ORDER BY checked_at DESC, id DESC
		LIMIT $2
	`, monitorID, limit, nullableTime(since))
	if err != nil {
		return nil, fmt.Errorf("recent checks: %w", err)
	}
	defer rows.Close()

	out := make([]Check, 0)
	for rows.Next() {
		var c Check
		if err := rows.Scan(&c.ID, &c.MonitorID, &c.StatusCode, &c.ResponseTimeMs, &c.IsUp, &c.Error, &c.CheckedAt); err != nil {
			return nil, fmt.Errorf("scan check: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate checks: %w", err)
	}
	return out, nil
}

// LatestChecks returns the single newest check for each of monitorIDs, keyed
// by monitor ID. Monitors with no checks are absent from the map.
func LatestChecks(ctx context.Context, q Querier, monitorIDs []uuid.UUID) (map[uuid.UUID]Check, error) {
	out := make(map[uuid.UUID]Check, len(monitorIDs))
	if len(monitorIDs) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `
		SELECT DISTINCT ON (monitor_id)
			id, monitor_id, status_code, response_time_ms, is_up, COALESCE(error, ''), checked_at
		FROM check_logs
		WHERE monitor_id = ANY($1)
		ORDER BY monitor_id, checked_at DESC, id DESC
	`, monitorIDs)
	if err != nil {
		return nil, fmt.Errorf("latest checks: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var c Check
		if err := rows.Scan(&c.ID, &c.MonitorID, &c.StatusCode, &c.ResponseTimeMs, &c.IsUp, &c.Error, &c.CheckedAt); err != nil {
			return nil, fmt.Errorf("scan latest check: %w", err)
		}
		out[c.MonitorID] = c
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate latest checks: %w", err)
	}
	return out, nil
}

func nullableTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// Series buckets checks between since (inclusive) and until (exclusive) into
// fixed-width intervals aligned to the Unix epoch.
func Series(ctx context.Context, q Querier, monitorID uuid.UUID, since, until time.Time, bucketSeconds int) ([]Bucket, error) {
	if bucketSeconds <= 0 {
		bucketSeconds = 900
	}
	rows, err := q.Query(ctx, `
		SELECT
			to_timestamp(floor(extract(epoch FROM checked_at) / $3) * $3) AS bucket_start,
			count(*),
			COALESCE(avg(is_up::int) * 100, 0),
			COALESCE(avg(response_time_ms) FILTER (WHERE is_up), 0),
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY response_time_ms) FILTER (WHERE is_up), 0)
		FROM check_logs
		WHERE monitor_id = $1 AND checked_at >= $2 AND checked_at < $4
		GROUP BY bucket_start
		ORDER BY bucket_start
	`, monitorID, since, float64(bucketSeconds), until)
	if err != nil {
		return nil, fmt.Errorf("latency series: %w", err)
	}
	defer rows.Close()

	out := make([]Bucket, 0)
	for rows.Next() {
		var b Bucket
		if err := rows.Scan(&b.BucketStart, &b.Checks, &b.UptimePct, &b.AvgResponseMs, &b.P95ResponseMs); err != nil {
			return nil, fmt.Errorf("scan bucket: %w", err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate buckets: %w", err)
	}
	return out, nil
}
