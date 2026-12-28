// Package statuspages stores user-defined aggregate status pages and their
// membership.
package statuspages

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/slug"
)

var (
	// ErrNotFound is returned when a status page does not exist for the user.
	ErrNotFound = errors.New("status page not found")
	// ErrSlugTaken is returned when a unique slug could not be generated.
	ErrSlugTaken = errors.New("status page slug already taken")
)

// Page is an aggregate public status page.
type Page struct {
	ID         uuid.UUID   `json:"id"`
	UserID     uuid.UUID   `json:"user_id"`
	Name       string      `json:"name"`
	Slug       string      `json:"slug"`
	MonitorIDs []uuid.UUID `json:"monitor_ids"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
}

// Queryer is implemented by both *pgxpool.Pool and pgx.Tx.
type Queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Store persists status pages in PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore returns a status page store backed by pool.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const pageColumns = `id, user_id, name, slug, created_at, updated_at`

// Create inserts a status page and attaches monitorIDs in order.
func (s *Store) Create(ctx context.Context, userID uuid.UUID, name string, monitorIDs []uuid.UUID) (Page, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Page{}, fmt.Errorf("begin create status page: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var page Page
	var created bool
	for attempt := 0; attempt < 5 && !created; attempt++ {
		pageSlug, err := slug.Generate(name)
		if err != nil {
			return Page{}, err
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO status_pages (user_id, name, slug)
			VALUES ($1, $2, $3)
			RETURNING `+pageColumns,
			userID, name, pageSlug,
		).Scan(&page.ID, &page.UserID, &page.Name, &page.Slug, &page.CreatedAt, &page.UpdatedAt)
		if err == nil {
			created = true
			break
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "status_pages_slug_key" {
			continue
		}
		return Page{}, fmt.Errorf("create status page: %w", err)
	}
	if !created {
		return Page{}, ErrSlugTaken
	}

	for i, monitorID := range monitorIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO status_page_monitors (status_page_id, monitor_id, position)
			VALUES ($1, $2, $3)
		`, page.ID, monitorID, i); err != nil {
			return Page{}, fmt.Errorf("attach monitor: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Page{}, fmt.Errorf("commit create status page: %w", err)
	}
	page.MonitorIDs = append([]uuid.UUID{}, monitorIDs...)
	return page, nil
}

// ListByUser returns all status pages owned by userID, newest first.
func (s *Store) ListByUser(ctx context.Context, userID uuid.UUID) ([]Page, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+pageColumns+` FROM status_pages
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list status pages: %w", err)
	}
	pages := make([]Page, 0)
	for rows.Next() {
		var p Page
		if err := rows.Scan(&p.ID, &p.UserID, &p.Name, &p.Slug, &p.CreatedAt, &p.UpdatedAt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan status page: %w", err)
		}
		pages = append(pages, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate status pages: %w", err)
	}
	for i := range pages {
		ids, err := pageMonitorIDs(ctx, s.pool, pages[i].ID)
		if err != nil {
			return nil, err
		}
		pages[i].MonitorIDs = ids
	}
	return pages, nil
}

// Get returns a status page owned by userID.
func (s *Store) Get(ctx context.Context, userID, id uuid.UUID) (Page, error) {
	return getPage(ctx, s.pool, userID, id)
}

func getPage(ctx context.Context, q Queryer, userID, id uuid.UUID) (Page, error) {
	var p Page
	err := q.QueryRow(ctx, `
		SELECT `+pageColumns+` FROM status_pages WHERE id = $1 AND user_id = $2
	`, id, userID).Scan(&p.ID, &p.UserID, &p.Name, &p.Slug, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Page{}, ErrNotFound
	}
	if err != nil {
		return Page{}, fmt.Errorf("get status page: %w", err)
	}
	ids, err := pageMonitorIDs(ctx, q, p.ID)
	if err != nil {
		return Page{}, err
	}
	p.MonitorIDs = ids
	return p, nil
}

// UpdateName renames a status page owned by userID.
func (s *Store) UpdateName(ctx context.Context, userID, id uuid.UUID, name string) (Page, error) {
	var p Page
	err := s.pool.QueryRow(ctx, `
		UPDATE status_pages SET name = $3, updated_at = now()
		WHERE id = $1 AND user_id = $2
		RETURNING `+pageColumns,
		id, userID, name,
	).Scan(&p.ID, &p.UserID, &p.Name, &p.Slug, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Page{}, ErrNotFound
	}
	if err != nil {
		return Page{}, fmt.Errorf("update status page: %w", err)
	}
	ids, err := pageMonitorIDs(ctx, s.pool, p.ID)
	if err != nil {
		return Page{}, err
	}
	p.MonitorIDs = ids
	return p, nil
}

// Delete removes a status page owned by userID.
func (s *Store) Delete(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM status_pages WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return fmt.Errorf("delete status page: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AddMonitor attaches monitorID to the page. Adding an existing monitor is a
// no-op and returns the page. The caller must verify monitor ownership.
func (s *Store) AddMonitor(ctx context.Context, pageID, monitorID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO status_page_monitors (status_page_id, monitor_id, position)
		SELECT $1, $2, COALESCE((SELECT max(position) + 1 FROM status_page_monitors WHERE status_page_id = $1), 0)
		ON CONFLICT (status_page_id, monitor_id) DO NOTHING
	`, pageID, monitorID)
	if err != nil {
		return fmt.Errorf("add monitor to status page: %w", err)
	}
	return nil
}

// RemoveMonitor detaches monitorID from the page. It reports whether a row was
// removed.
func (s *Store) RemoveMonitor(ctx context.Context, pageID, monitorID uuid.UUID) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM status_page_monitors WHERE status_page_id = $1 AND monitor_id = $2
	`, pageID, monitorID)
	if err != nil {
		return false, fmt.Errorf("remove monitor from status page: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// PageIDsForMonitor lists status pages that contain monitorID.
func (s *Store) PageIDsForMonitor(ctx context.Context, q Queryer, monitorID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := q.Query(ctx, `
		SELECT status_page_id FROM status_page_monitors WHERE monitor_id = $1
	`, monitorID)
	if err != nil {
		return nil, fmt.Errorf("page ids for monitor: %w", err)
	}
	defer rows.Close()
	ids := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan page id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate page ids: %w", err)
	}
	return ids, nil
}

func pageMonitorIDs(ctx context.Context, q Queryer, pageID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := q.Query(ctx, `
		SELECT monitor_id FROM status_page_monitors
		WHERE status_page_id = $1
		ORDER BY position, added_at, monitor_id
	`, pageID)
	if err != nil {
		return nil, fmt.Errorf("status page monitors: %w", err)
	}
	defer rows.Close()
	ids := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan monitor id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate monitor ids: %w", err)
	}
	return ids, nil
}
