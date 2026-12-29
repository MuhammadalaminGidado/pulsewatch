package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/incidents"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/prober"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/snapshots"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/statuspages"
)

// wireProber mirrors main's AfterCheck hook chain so tests can simulate the
// worker recording check results.
func wireProber(pool *pgxpool.Pool, failureThreshold, successThreshold int) *prober.Store {
	snapshotStore := snapshots.NewStore(pool)
	processor := incidents.NewProcessor(failureThreshold, successThreshold)
	store := prober.NewStore(pool)
	store.AfterCheck = func(ctx context.Context, tx pgx.Tx, res prober.CheckResult) error {
		if err := processor.AfterCheck(ctx, tx, res); err != nil {
			return err
		}
		return snapshotStore.RefreshMonitor(ctx, tx, res.MonitorID, res.CheckedAt)
	}
	return store
}

func recordCheck(t *testing.T, store *prober.Store, monitorIDStr string, up bool, at time.Time) {
	t.Helper()
	id := mustParseUUID(t, monitorIDStr)
	code := 200
	res := prober.CheckResult{
		MonitorID:      id,
		StatusCode:     &code,
		ResponseTimeMs: 120,
		IsUp:           up,
		CheckedAt:      at,
	}
	if !up {
		code = 503
		res.StatusCode = &code
		res.Error = "unexpected status 503"
	}
	if err := store.RecordResult(context.Background(), res); err != nil {
		t.Fatalf("record check: %v", err)
	}
}

func createMonitorViaAPI(t *testing.T, h http.Handler, cookie *http.Cookie, name, targetURL string) map[string]any {
	t.Helper()
	rec := doJSON(t, h, http.MethodPost, "/api/monitors", map[string]any{
		"name": name, "url": targetURL,
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create monitor %s: %d %s", name, rec.Code, rec.Body.String())
	}
	var m map[string]any
	decodeBody(t, rec, &m)
	return m
}

var pageSlugPattern = regexp.MustCompile(`^acme-status-[0-9a-f]{8}$`)

func TestStatusPagesAndPublicAPI(t *testing.T) {
	h, pool := newTestServer(t)
	cookieA := registerUser(t, h, "pages-a@example.com")
	cookieB := registerUser(t, h, "pages-b@example.com")

	m1 := createMonitorViaAPI(t, h, cookieA, "API", "https://api.example.com/health")
	m2 := createMonitorViaAPI(t, h, cookieA, "Web", "https://web.example.com")
	mB := createMonitorViaAPI(t, h, cookieB, "Bob API", "https://bob.example.com")

	// Creation seeds an initial pending snapshot for the public monitor page.
	snapshotStore := snapshots.NewStore(pool)
	pending, err := snapshotStore.Get(context.Background(), mustParseUUID(t, m1["id"].(string)))
	if err != nil {
		t.Fatalf("expected initial snapshot after create: %v", err)
	}
	if pending.Status != snapshots.StatusPending || pending.LastCheck != nil {
		t.Fatalf("expected pending snapshot before first check, got %+v", pending)
	}

	// Simulate probes: both monitors healthy.
	proberStore := wireProber(pool, 2, 1)
	now := time.Now().UTC().Truncate(time.Second)
	recordCheck(t, proberStore, m1["id"].(string), true, now.Add(-2*time.Minute))
	recordCheck(t, proberStore, m2["id"].(string), true, now.Add(-2*time.Minute))

	// Create aggregate page.
	rec := doJSON(t, h, http.MethodPost, "/api/status-pages", map[string]any{
		"name": "Acme Status", "monitor_ids": []string{m1["id"].(string), m2["id"].(string), m1["id"].(string)},
	}, cookieA, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create page: %d %s", rec.Code, rec.Body.String())
	}
	var page statuspages.Page
	decodeBody(t, rec, &page)
	if !pageSlugPattern.MatchString(page.Slug) {
		t.Fatalf("unexpected page slug %q", page.Slug)
	}
	if len(page.MonitorIDs) != 2 {
		t.Fatalf("expected duplicate monitor ids to be deduped, got %d", len(page.MonitorIDs))
	}

	// List + get.
	rec = doJSON(t, h, http.MethodGet, "/api/status-pages", nil, cookieA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list pages: %d", rec.Code)
	}
	var pages []statuspages.Page
	decodeBody(t, rec, &pages)
	if len(pages) != 1 || pages[0].ID != page.ID {
		t.Fatalf("unexpected pages list: %+v", pages)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/status-pages/"+page.ID.String(), nil, cookieA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get page: %d", rec.Code)
	}

	// Validation.
	for _, tc := range []struct {
		name string
		body any
		want int
	}{
		{"missing name", map[string]any{"monitor_ids": []string{}}, http.StatusBadRequest},
		{"blank name", map[string]any{"name": "   "}, http.StatusBadRequest},
		{"unknown monitor", map[string]any{"name": "X", "monitor_ids": []string{"7f9d3a7e-1c2b-4a5d-8e6f-0a1b2c3d4e5f"}}, http.StatusNotFound},
		{"bobs monitor", map[string]any{"name": "X", "monitor_ids": []string{mB["id"].(string)}}, http.StatusNotFound},
	} {
		t.Run("create validation "+tc.name, func(t *testing.T) {
			rec := doJSON(t, h, http.MethodPost, "/api/status-pages", tc.body, cookieA, nil)
			if rec.Code != tc.want {
				t.Fatalf("expected %d, got %d: %s", tc.want, rec.Code, rec.Body.String())
			}
		})
	}

	// Ownership isolation for page mutations.
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/status-pages/" + page.ID.String(), nil},
		{http.MethodPatch, "/api/status-pages/" + page.ID.String(), map[string]any{"name": "Hacked"}},
		{http.MethodDelete, "/api/status-pages/" + page.ID.String(), nil},
		{http.MethodPost, "/api/status-pages/" + page.ID.String() + "/monitors", map[string]any{"monitor_id": mB["id"]}},
		{http.MethodDelete, "/api/status-pages/" + page.ID.String() + "/monitors/" + m1["id"].(string), nil},
	} {
		rec := doJSON(t, h, tc.method, tc.path, tc.body, cookieB, nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("bob %s %s: expected 404, got %d: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// Unauthenticated access to management endpoints.
	rec = doJSON(t, h, http.MethodGet, "/api/status-pages", nil, nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated list: expected 401, got %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodPost, "/api/status-pages", map[string]any{"name": "X"}, nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated create: expected 401, got %d", rec.Code)
	}

	// Rename page.
	rec = doJSON(t, h, http.MethodPatch, "/api/status-pages/"+page.ID.String(), map[string]any{"name": "Acme Public Status"}, cookieA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename page: %d %s", rec.Code, rec.Body.String())
	}
	var renamed statuspages.Page
	decodeBody(t, rec, &renamed)
	if renamed.Name != "Acme Public Status" || renamed.Slug != page.Slug {
		t.Fatalf("unexpected renamed page: %+v", renamed)
	}
	rec = doJSON(t, h, http.MethodPatch, "/api/status-pages/"+page.ID.String(), map[string]any{}, cookieA, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("patch without name: expected 400, got %d", rec.Code)
	}

	// Public aggregate page: snapshots were built when the page was created.
	rec = doJSON(t, h, http.MethodGet, "/api/public/status/"+page.Slug, nil, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("public page: %d %s", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=60" {
		t.Errorf("Cache-Control = %q", cc)
	}
	if etag := rec.Header().Get("ETag"); etag == "" {
		t.Error("expected ETag header")
	}
	var pageSnap snapshots.StatusPageSnapshot
	decodeBody(t, rec, &pageSnap)
	if pageSnap.Name != "Acme Public Status" {
		t.Errorf("expected renamed page in snapshot, got %q", pageSnap.Name)
	}
	if pageSnap.OverallStatus != snapshots.StatusUp {
		t.Errorf("overall status = %q, want up", pageSnap.OverallStatus)
	}
	if len(pageSnap.Monitors) != 2 || pageSnap.Monitors[0].Name != "API" || pageSnap.Monitors[1].Name != "Web" {
		t.Errorf("unexpected page monitors: %+v", pageSnap.Monitors)
	}
	for _, m := range pageSnap.Monitors {
		if m.Status != snapshots.StatusUp || m.LastCheck == nil || !m.LastCheck.IsUp {
			t.Errorf("expected up member snapshot, got %+v", m)
		}
	}

	// Public monitor page + conditional GET.
	rec = doJSON(t, h, http.MethodGet, "/api/public/monitors/"+m1["slug"].(string), nil, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("public monitor: %d", rec.Code)
	}
	etag := rec.Header().Get("ETag")
	var monSnap snapshots.MonitorSnapshot
	decodeBody(t, rec, &monSnap)
	if monSnap.Status != snapshots.StatusUp || monSnap.Name != "API" {
		t.Fatalf("unexpected public monitor snapshot: %+v", monSnap)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/public/monitors/"+m1["slug"].(string), nil, nil, map[string]string{"If-None-Match": etag})
	if rec.Code != http.StatusNotModified {
		t.Fatalf("conditional GET: expected 304, got %d", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("304 response must have empty body, got %q", rec.Body.String())
	}
	// Unrelated etag gets full body.
	rec = doJSON(t, h, http.MethodGet, "/api/public/monitors/"+m1["slug"].(string), nil, nil, map[string]string{"If-None-Match": `"something-else"`})
	if rec.Code != http.StatusOK {
		t.Fatalf("mismatched etag: expected 200, got %d", rec.Code)
	}

	// Unknown public slugs.
	rec = doJSON(t, h, http.MethodGet, "/api/public/monitors/nope-00000000", nil, nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown monitor slug: expected 404, got %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/public/status/nope-00000000", nil, nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown page slug: expected 404, got %d", rec.Code)
	}

	// Membership: add a third monitor, idempotent add, remove.
	m3 := createMonitorViaAPI(t, h, cookieA, "Docs", "https://docs.example.com")
	rec = doJSON(t, h, http.MethodPost, "/api/status-pages/"+page.ID.String()+"/monitors", map[string]any{"monitor_id": m3["id"]}, cookieA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("add monitor: %d %s", rec.Code, rec.Body.String())
	}
	var withM3 statuspages.Page
	decodeBody(t, rec, &withM3)
	if len(withM3.MonitorIDs) != 3 || withM3.MonitorIDs[2].String() != m3["id"] {
		t.Fatalf("expected third monitor appended, got %v", withM3.MonitorIDs)
	}
	// Page snapshot refreshed in the database (bypasses the public cache).
	pageSnap, err = snapshots.NewStore(pool).GetStatusPage(context.Background(), page.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pageSnap.Monitors) != 3 || pageSnap.OverallStatus != snapshots.StatusPending {
		// m3 has a pending snapshot from creation.
		t.Fatalf("expected 3 monitors pending overall, got %d %q", len(pageSnap.Monitors), pageSnap.OverallStatus)
	}

	// Adding the same monitor again is idempotent.
	rec = doJSON(t, h, http.MethodPost, "/api/status-pages/"+page.ID.String()+"/monitors", map[string]any{"monitor_id": m3["id"]}, cookieA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("re-add monitor: %d", rec.Code)
	}
	decodeBody(t, rec, &withM3)
	if len(withM3.MonitorIDs) != 3 {
		t.Fatalf("duplicate add should not grow membership, got %d", len(withM3.MonitorIDs))
	}
	// Adding another user's monitor to my own page is rejected.
	rec = doJSON(t, h, http.MethodPost, "/api/status-pages/"+page.ID.String()+"/monitors", map[string]any{"monitor_id": mB["id"]}, cookieA, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("adding foreign monitor: expected 404, got %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodPost, "/api/status-pages/"+page.ID.String()+"/monitors", map[string]any{}, cookieA, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("add without monitor_id: expected 400, got %d", rec.Code)
	}

	// Remove member.
	rec = doJSON(t, h, http.MethodDelete, "/api/status-pages/"+page.ID.String()+"/monitors/"+m3["id"].(string), nil, cookieA, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("remove monitor: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodDelete, "/api/status-pages/"+page.ID.String()+"/monitors/"+m3["id"].(string), nil, cookieA, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("remove monitor again: expected 404, got %d", rec.Code)
	}
	pageSnap, err = snapshots.NewStore(pool).GetStatusPage(context.Background(), page.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pageSnap.Monitors) != 2 {
		t.Fatalf("expected 2 monitors after removal, got %d", len(pageSnap.Monitors))
	}

	// A single failing check (threshold 2 in this wiring) makes m1 degraded →
	// page overall degraded; a second failure opens an incident → down.
	recordCheck(t, proberStore, m1["id"].(string), false, now.Add(-time.Minute))
	pageSnap, _ = snapshots.NewStore(pool).GetStatusPage(context.Background(), page.ID)
	if pageSnap.OverallStatus != snapshots.StatusDegraded {
		t.Fatalf("expected overall degraded, got %q", pageSnap.OverallStatus)
	}
	recordCheck(t, proberStore, m1["id"].(string), false, now)
	pageSnap, _ = snapshots.NewStore(pool).GetStatusPage(context.Background(), page.ID)
	if pageSnap.OverallStatus != snapshots.StatusDown {
		t.Fatalf("expected overall down, got %q", pageSnap.OverallStatus)
	}

	// Deleting a monitor refreshes snapshots of pages that contained it.
	rec = doJSON(t, h, http.MethodDelete, "/api/monitors/"+m1["id"].(string), nil, cookieA, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete monitor: %d", rec.Code)
	}
	pageSnap, err = snapshots.NewStore(pool).GetStatusPage(context.Background(), page.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pageSnap.Monitors) != 1 || pageSnap.Monitors[0].Name != "Web" {
		t.Fatalf("deleted monitor still in page snapshot: %+v", pageSnap.Monitors)
	}
	if pageSnap.OverallStatus != snapshots.StatusUp {
		t.Fatalf("expected overall up after removing failing monitor, got %q", pageSnap.OverallStatus)
	}

	// Deleting the page removes everything.
	rec = doJSON(t, h, http.MethodDelete, "/api/status-pages/"+page.ID.String(), nil, cookieA, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete page: %d", rec.Code)
	}
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM status_pages WHERE id = $1`, page.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("page row still present after delete")
	}
}

func TestPublicResponseCacheExpires(t *testing.T) {
	cfg := defaultTestConfig()
	// Wide enough that recording a check between the two requests cannot race
	// the TTL under load, short enough to keep the test fast.
	cfg.PublicCacheTTL = 200 * time.Millisecond
	h, pool := newTestServerWithConfig(t, cfg)
	cookie := registerUser(t, h, "cache-expiry@example.com")

	m := createMonitorViaAPI(t, h, cookie, "API", "https://api.example.com")
	slug := m["slug"].(string)

	// Prime the cache while the monitor is pending.
	rec := doJSON(t, h, http.MethodGet, "/api/public/monitors/"+slug, nil, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("public monitor: %d", rec.Code)
	}
	var first snapshots.MonitorSnapshot
	decodeBody(t, rec, &first)
	if first.Status != snapshots.StatusPending {
		t.Fatalf("expected pending, got %q", first.Status)
	}

	// Record an up check (which refreshes the stored snapshot).
	wired := wireProber(pool, 2, 1)
	recordCheck(t, wired, m["id"].(string), true, time.Now().UTC())

	// Still cached: response remains pending until the TTL elapses.
	rec = doJSON(t, h, http.MethodGet, "/api/public/monitors/"+slug, nil, nil, nil)
	var cached snapshots.MonitorSnapshot
	decodeBody(t, rec, &cached)
	if cached.Status != snapshots.StatusPending {
		t.Fatalf("expected cached pending response, got %q", cached.Status)
	}

	time.Sleep(250 * time.Millisecond)
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/public/monitors/"+slug, nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public monitor after TTL: %d", rec.Code)
	}
	var fresh snapshots.MonitorSnapshot
	decodeBody(t, rec, &fresh)
	if fresh.Status != snapshots.StatusUp {
		t.Fatalf("expected refreshed snapshot status up, got %q", fresh.Status)
	}

	// Deleting the monitor removes the public page once the cache expires.
	rec = doJSON(t, h, http.MethodDelete, "/api/monitors/"+m["id"].(string), nil, cookie, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete monitor: %d", rec.Code)
	}
	time.Sleep(250 * time.Millisecond)
	rec = doJSON(t, h, http.MethodGet, "/api/public/monitors/"+slug, nil, nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete + TTL, got %d", rec.Code)
	}
}

func TestMonitorUpdateRefreshesPublicSnapshots(t *testing.T) {
	h, pool := newTestServer(t)
	cookie := registerUser(t, h, "refresh@example.com")
	m := createMonitorViaAPI(t, h, cookie, "API", "https://api.example.com/health")
	monitorID := m["id"].(string)
	slug := m["slug"].(string)

	proberStore := wireProber(pool, 2, 1)
	recordCheck(t, proberStore, monitorID, true, time.Now().UTC().Truncate(time.Second))

	// Sanity check: the public snapshot is up before the update.
	rec := doJSON(t, h, http.MethodGet, "/api/public/monitors/"+slug, nil, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("public monitor: %d %s", rec.Code, rec.Body.String())
	}
	var before snapshots.MonitorSnapshot
	decodeBody(t, rec, &before)
	if before.Status != snapshots.StatusUp {
		t.Fatalf("expected up snapshot before update, got %q", before.Status)
	}

	// Add the monitor to a status page so we can verify the page snapshot is
	// refreshed as well.
	rec = doJSON(t, h, http.MethodPost, "/api/status-pages", map[string]any{
		"name": "Acme Status", "monitor_ids": []string{monitorID},
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create page: %d %s", rec.Code, rec.Body.String())
	}
	var page statuspages.Page
	decodeBody(t, rec, &page)

	// Renaming and pausing refreshes the snapshot immediately, without waiting
	// for the next probe.
	rec = doJSON(t, h, http.MethodPatch, "/api/monitors/"+monitorID, map[string]any{
		"name": "Payments API", "is_active": false,
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("pause monitor: %d %s", rec.Code, rec.Body.String())
	}

	snapshotStore := snapshots.NewStore(pool)
	paused, err := snapshotStore.Get(context.Background(), mustParseUUID(t, monitorID))
	if err != nil {
		t.Fatalf("get snapshot after pause: %v", err)
	}
	if paused.Status != snapshots.StatusPaused || paused.Name != "Payments API" {
		t.Fatalf("expected paused snapshot named Payments API, got %q (%q)", paused.Status, paused.Name)
	}
	pageSnap, err := snapshotStore.GetStatusPage(context.Background(), page.ID)
	if err != nil {
		t.Fatalf("get page snapshot after pause: %v", err)
	}
	if pageSnap.OverallStatus != snapshots.StatusPaused || len(pageSnap.Monitors) != 1 || pageSnap.Monitors[0].Name != "Payments API" {
		t.Fatalf("expected page snapshot to reflect paused rename, got %+v", pageSnap)
	}

	// Resuming restores the previously observed healthy status.
	rec = doJSON(t, h, http.MethodPatch, "/api/monitors/"+monitorID, map[string]any{
		"is_active": true,
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("resume monitor: %d %s", rec.Code, rec.Body.String())
	}
	resumed, err := snapshotStore.Get(context.Background(), mustParseUUID(t, monitorID))
	if err != nil {
		t.Fatalf("get snapshot after resume: %v", err)
	}
	if resumed.Status != snapshots.StatusUp {
		t.Fatalf("expected up snapshot after resume, got %q", resumed.Status)
	}
}

func mustParseUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(s)
	if err != nil {
		t.Fatalf("parse uuid %q: %v", s, err)
	}
	return id
}
