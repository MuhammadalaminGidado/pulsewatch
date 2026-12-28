package monitors

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// MinIntervalSeconds is the shortest allowed probe interval.
	MinIntervalSeconds = 30
	// MaxIntervalSeconds is the longest allowed probe interval.
	MaxIntervalSeconds = 86400
	// DefaultIntervalSeconds is applied when no interval is supplied.
	DefaultIntervalSeconds = 60
	// MinTimeoutMs is the shortest allowed per-check timeout.
	MinTimeoutMs = 1000
	// MaxTimeoutMs is the longest allowed per-check timeout.
	MaxTimeoutMs = 30000
	// DefaultTimeoutMs is applied when no timeout is supplied.
	DefaultTimeoutMs = 10000
)

var (
	// ErrNotFound is returned when a monitor does not exist for the user.
	ErrNotFound = errors.New("monitor not found")
	// ErrSlugTaken is returned when a generated slug could not be made unique.
	ErrSlugTaken = errors.New("monitor slug already taken")
)

// Monitor is an endpoint being watched by PulseWatch.
type Monitor struct {
	ID              uuid.UUID  `json:"id"`
	UserID          uuid.UUID  `json:"user_id"`
	Name            string     `json:"name"`
	Slug            string     `json:"slug"`
	URL             string     `json:"url"`
	IntervalSeconds int        `json:"interval_seconds"`
	TimeoutMs       int        `json:"timeout_ms"`
	IsActive        bool       `json:"is_active"`
	LastCheckedAt   *time.Time `json:"last_checked_at"`
	NextCheckAt     time.Time  `json:"next_check_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// CreateParams are the fields required to create a monitor.
type CreateParams struct {
	Name            string
	URL             string
	IntervalSeconds int
	TimeoutMs       int
	IsActive        bool
}

// UpdateParams are optional field updates; nil fields are left unchanged.
type UpdateParams struct {
	Name            *string
	URL             *string
	IntervalSeconds *int
	TimeoutMs       *int
	IsActive        *bool
}

// Store persists monitors in PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore returns a monitor store backed by pool.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const selectColumns = `id, user_id, name, slug, url, interval_seconds, timeout_ms, is_active, last_checked_at, next_check_at, created_at, updated_at`

// Create inserts a monitor with a generated shareable slug.
func (s *Store) Create(ctx context.Context, userID uuid.UUID, p CreateParams) (Monitor, error) {
	for attempt := 0; attempt < 5; attempt++ {
		slug, err := GenerateSlug(p.Name)
		if err != nil {
			return Monitor{}, err
		}
		m, err := scanMonitor(s.pool.QueryRow(ctx, `
			INSERT INTO monitors (user_id, name, slug, url, interval_seconds, timeout_ms, is_active)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING `+selectColumns,
			userID, p.Name, slug, p.URL, p.IntervalSeconds, p.TimeoutMs, p.IsActive,
		))
		if err == nil {
			return m, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "monitors_slug_key" {
			continue
		}
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Monitor{}, ErrSlugTaken
		}
		return Monitor{}, fmt.Errorf("create monitor: %w", err)
	}
	return Monitor{}, ErrSlugTaken
}

// ListByUser returns all monitors owned by userID, newest first.
func (s *Store) ListByUser(ctx context.Context, userID uuid.UUID) ([]Monitor, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+selectColumns+` FROM monitors
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list monitors: %w", err)
	}
	defer rows.Close()

	out := make([]Monitor, 0)
	for rows.Next() {
		m, err := scanMonitor(rows)
		if err != nil {
			return nil, fmt.Errorf("scan monitor: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate monitors: %w", err)
	}
	return out, nil
}

// Get returns a monitor only if it belongs to userID.
func (s *Store) Get(ctx context.Context, userID, id uuid.UUID) (Monitor, error) {
	m, err := scanMonitor(s.pool.QueryRow(ctx, `
		SELECT `+selectColumns+` FROM monitors WHERE id = $1 AND user_id = $2
	`, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Monitor{}, ErrNotFound
	}
	if err != nil {
		return Monitor{}, fmt.Errorf("get monitor: %w", err)
	}
	return m, nil
}

// Update applies the non-nil fields to a monitor owned by userID.
func (s *Store) Update(ctx context.Context, userID, id uuid.UUID, p UpdateParams) (Monitor, error) {
	m, err := scanMonitor(s.pool.QueryRow(ctx, `
		UPDATE monitors SET
			name             = COALESCE($3, name),
			url              = COALESCE($4, url),
			interval_seconds = COALESCE($5, interval_seconds),
			timeout_ms       = COALESCE($6, timeout_ms),
			is_active        = COALESCE($7, is_active),
			updated_at       = now()
		WHERE id = $1 AND user_id = $2
		RETURNING `+selectColumns,
		id, userID, p.Name, p.URL, p.IntervalSeconds, p.TimeoutMs, p.IsActive,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return Monitor{}, ErrNotFound
	}
	if err != nil {
		return Monitor{}, fmt.Errorf("update monitor: %w", err)
	}
	return m, nil
}

// Delete removes a monitor owned by userID.
func (s *Store) Delete(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM monitors WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return fmt.Errorf("delete monitor: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanMonitor(row rowScanner) (Monitor, error) {
	var m Monitor
	err := row.Scan(&m.ID, &m.UserID, &m.Name, &m.Slug, &m.URL, &m.IntervalSeconds, &m.TimeoutMs, &m.IsActive, &m.LastCheckedAt, &m.NextCheckAt, &m.CreatedAt, &m.UpdatedAt)
	return m, err
}

// GenerateSlug builds a URL-safe slug from name plus a short random suffix, so
// public links remain shareable but not trivially guessable.
func GenerateSlug(name string) (string, error) {
	base := slugify(name)
	const maxBase = 40
	if len(base) > maxBase {
		base = strings.TrimRight(base[:maxBase], "-")
	}
	if base == "" {
		base = "monitor"
	}
	suffix, err := randomSuffix(4)
	if err != nil {
		return "", err
	}
	return base + "-" + suffix, nil
}

func slugify(s string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case unicode.IsLetter(r) && r <= unicode.MaxASCII, unicode.IsDigit(r) && r <= unicode.MaxASCII:
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func randomSuffix(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("random suffix: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
