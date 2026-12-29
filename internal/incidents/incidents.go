package incidents

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/prober"
)

// Incident is a downtime period. ResolvedAt is nil while the incident is open.
type Incident struct {
	ID         uuid.UUID  `json:"id"`
	MonitorID  uuid.UUID  `json:"monitor_id"`
	StartedAt  time.Time  `json:"started_at"`
	ResolvedAt *time.Time `json:"resolved_at"`
	Summary    string     `json:"summary"`
}

// Queryer is the minimal query interface needed to list incidents.
type Queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Processor implements the incident state machine.
//
// An incident is opened only after FailureThreshold consecutive failed checks
// and resolved after SuccessThreshold consecutive successful checks. A
// successful manual check, or the first successful check after the monitor's
// URL changed, resolves an open incident immediately. The transition is
// evaluated inside the transaction that records the check.
type Processor struct {
	FailureThreshold int
	SuccessThreshold int
}

// NewProcessor builds a Processor, clamping thresholds to at least 1.
func NewProcessor(failureThreshold, successThreshold int) *Processor {
	if failureThreshold < 1 {
		failureThreshold = 1
	}
	if successThreshold < 1 {
		successThreshold = 1
	}
	return &Processor{FailureThreshold: failureThreshold, SuccessThreshold: successThreshold}
}

// AfterCheck evaluates incident transitions for the monitor whose check was
// just recorded. It is intended to be wired as prober.Store.AfterCheck.
func (p *Processor) AfterCheck(ctx context.Context, tx pgx.Tx, res prober.CheckResult) error {
	var monitorName string
	var urlChangedAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT name, url_changed_at FROM monitors WHERE id = $1 FOR UPDATE`, res.MonitorID).Scan(&monitorName, &urlChangedAt); err != nil {
		return fmt.Errorf("lock monitor: %w", err)
	}

	var openID uuid.UUID
	openErr := tx.QueryRow(ctx, `
		SELECT id FROM incidents WHERE monitor_id = $1 AND resolved_at IS NULL FOR UPDATE
	`, res.MonitorID).Scan(&openID)
	hasOpen := openErr == nil
	if openErr != nil && !errors.Is(openErr, pgx.ErrNoRows) {
		return fmt.Errorf("load open incident: %w", openErr)
	}

	limit := p.FailureThreshold
	if p.SuccessThreshold > limit {
		limit = p.SuccessThreshold
	}

	rows, err := tx.Query(ctx, `
		SELECT is_up, checked_at
		FROM check_logs
		WHERE monitor_id = $1
		ORDER BY checked_at DESC, id DESC
		LIMIT $2
	`, res.MonitorID, limit)
	if err != nil {
		return fmt.Errorf("load recent checks: %w", err)
	}
	defer rows.Close()

	var (
		latestUp    bool
		latestAt    time.Time
		streak      int
		streakStart time.Time
	)
	for rows.Next() {
		var up bool
		var at time.Time
		if err := rows.Scan(&up, &at); err != nil {
			return fmt.Errorf("scan recent check: %w", err)
		}
		if streak == 0 {
			latestUp = up
			latestAt = at
			streak = 1
			streakStart = at
			continue
		}
		if up != latestUp {
			break
		}
		streak++
		streakStart = at
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate recent checks: %w", err)
	}
	rows.Close()

	if latestUp {
		// A manual check or a check against a changed URL is an explicit
		// confirmation that the monitor is healthy again, so the streak
		// threshold does not apply.
		immediate := res.Manual || (urlChangedAt != nil && !latestAt.Before(*urlChangedAt))
		if hasOpen && (streak >= p.SuccessThreshold || immediate) {
			if _, err := tx.Exec(ctx, `UPDATE incidents SET resolved_at = $2 WHERE id = $1`, openID, latestAt); err != nil {
				return fmt.Errorf("resolve incident: %w", err)
			}
		}
		return nil
	}

	if !hasOpen && streak >= p.FailureThreshold {
		summary := fmt.Sprintf("%s appears to be down: %s", monitorName, failureReason(res))
		if _, err := tx.Exec(ctx, `
			INSERT INTO incidents (monitor_id, started_at, summary)
			VALUES ($1, $2, $3)
			ON CONFLICT (monitor_id) WHERE resolved_at IS NULL DO NOTHING
		`, res.MonitorID, streakStart, summary); err != nil {
			return fmt.Errorf("open incident: %w", err)
		}
	}
	return nil
}

func failureReason(res prober.CheckResult) string {
	if res.Error != "" {
		return res.Error
	}
	if res.StatusCode != nil {
		return fmt.Sprintf("HTTP %d", *res.StatusCode)
	}
	return "probe failed"
}

// OpenByMonitors returns the open incident (if any) for each of monitorIDs,
// keyed by monitor ID.
func OpenByMonitors(ctx context.Context, q Queryer, monitorIDs []uuid.UUID) (map[uuid.UUID]Incident, error) {
	out := make(map[uuid.UUID]Incident, len(monitorIDs))
	if len(monitorIDs) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `
		SELECT id, monitor_id, started_at, resolved_at, summary
		FROM incidents
		WHERE monitor_id = ANY($1) AND resolved_at IS NULL
	`, monitorIDs)
	if err != nil {
		return nil, fmt.Errorf("open incidents for monitors: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var inc Incident
		if err := rows.Scan(&inc.ID, &inc.MonitorID, &inc.StartedAt, &inc.ResolvedAt, &inc.Summary); err != nil {
			return nil, fmt.Errorf("scan open incident: %w", err)
		}
		out[inc.MonitorID] = inc
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate open incidents: %w", err)
	}
	return out, nil
}

// ListByMonitor returns the most recent incidents for a monitor, newest first.
func ListByMonitor(ctx context.Context, q Queryer, monitorID uuid.UUID, limit int) ([]Incident, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := q.Query(ctx, `
		SELECT id, monitor_id, started_at, resolved_at, summary
		FROM incidents
		WHERE monitor_id = $1
		ORDER BY started_at DESC, id DESC
		LIMIT $2
	`, monitorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list incidents: %w", err)
	}
	defer rows.Close()

	out := make([]Incident, 0)
	for rows.Next() {
		var inc Incident
		if err := rows.Scan(&inc.ID, &inc.MonitorID, &inc.StartedAt, &inc.ResolvedAt, &inc.Summary); err != nil {
			return nil, fmt.Errorf("scan incident: %w", err)
		}
		out = append(out, inc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate incidents: %w", err)
	}
	return out, nil
}
