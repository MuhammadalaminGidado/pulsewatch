package prober

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrMonitorNotFound is returned when a probe target does not exist or is
// paused and therefore cannot be checked.
var ErrMonitorNotFound = errors.New("monitor not found")

// Store handles prober persistence: claiming due monitors and recording check
// results.
type Store struct {
	pool *pgxpool.Pool

	// AfterCheck, when set, runs inside the same transaction that writes the
	// check result. Incident state transitions hook in here.
	AfterCheck func(ctx context.Context, tx pgx.Tx, res CheckResult) error
}

// NewStore returns a prober store backed by pool.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// ClaimDue atomically selects up to limit active monitors whose next_check_at
// is due and pushes their next_check_at forward by their interval. Concurrent
// schedulers skip rows locked by another transaction.
func (s *Store) ClaimDue(ctx context.Context, now time.Time, limit int) ([]Target, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `
		WITH due AS (
			SELECT id
			FROM monitors
			WHERE is_active AND next_check_at <= $1
			ORDER BY next_check_at
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		UPDATE monitors m
		SET next_check_at = $1 + (m.interval_seconds * interval '1 second')
		FROM due
		WHERE m.id = due.id
		RETURNING m.id, m.url, m.timeout_ms, m.interval_seconds
	`, now, limit)
	if err != nil {
		return nil, fmt.Errorf("claim due monitors: %w", err)
	}
	defer rows.Close()

	var targets []Target
	for rows.Next() {
		var t Target
		if err := rows.Scan(&t.ID, &t.URL, &t.TimeoutMs, &t.IntervalSeconds); err != nil {
			return nil, fmt.Errorf("scan due monitor: %w", err)
		}
		targets = append(targets, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate due monitors: %w", err)
	}
	return targets, nil
}

// TargetByID loads a single active monitor's probe target.
func (s *Store) TargetByID(ctx context.Context, id uuid.UUID) (Target, error) {
	var t Target
	err := s.pool.QueryRow(ctx, `
		SELECT id, url, timeout_ms, interval_seconds
		FROM monitors
		WHERE id = $1 AND is_active
	`, id).Scan(&t.ID, &t.URL, &t.TimeoutMs, &t.IntervalSeconds)
	if errors.Is(err, pgx.ErrNoRows) {
		return Target{}, ErrMonitorNotFound
	}
	if err != nil {
		return Target{}, fmt.Errorf("load probe target: %w", err)
	}
	return t, nil
}

// RecordResult inserts the check log and updates the monitor's last_checked_at
// in a single transaction.
func (s *Store) RecordResult(ctx context.Context, res CheckResult) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin record result: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var errText *string
	if res.Error != "" {
		errText = &res.Error
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO check_logs (monitor_id, status_code, response_time_ms, is_up, error, checked_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, res.MonitorID, res.StatusCode, res.ResponseTimeMs, res.IsUp, errText, res.CheckedAt); err != nil {
		return fmt.Errorf("insert check log: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		UPDATE monitors SET last_checked_at = $2 WHERE id = $1
	`, res.MonitorID, res.CheckedAt)
	if err != nil {
		return fmt.Errorf("update last_checked_at: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("monitor %s not found", res.MonitorID)
	}

	if s.AfterCheck != nil {
		if err := s.AfterCheck(ctx, tx, res); err != nil {
			return fmt.Errorf("after check hook: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit record result: %w", err)
	}
	return nil
}
