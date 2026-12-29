package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/auth"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/config"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/testutil"
)

func defaultTestConfig() config.Config {
	return config.Config{
		Env:            "development",
		SessionSecret:  "integration-test-secret",
		SessionTTL:     time.Hour,
		AllowedOrigins: []string{"http://localhost:3001"},
		PublicCacheTTL: time.Minute,
	}
}

func newTestServerWithConfig(t *testing.T, cfg config.Config) (http.Handler, *pgxpool.Pool) {
	t.Helper()
	pool := testutil.OpenDB(t)
	return New(pool, cfg).Handler(), pool
}

func newTestServer(t *testing.T) (http.Handler, *pgxpool.Pool) {
	t.Helper()
	return newTestServerWithConfig(t, defaultTestConfig())
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			return c
		}
	}
	t.Fatalf("expected %s cookie in response", auth.SessionCookieName)
	return nil
}

func registerUser(t *testing.T, h http.Handler, email string) *http.Cookie {
	t.Helper()
	rec := doJSON(t, h, http.MethodPost, "/api/auth/register", authRequest{Email: email, Password: "password123"}, nil, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register %s: expected 201, got %d: %s", email, rec.Code, rec.Body.String())
	}
	return sessionCookie(t, rec)
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
}

func TestAuthFlow(t *testing.T) {
	h, _ := newTestServer(t)

	// Register with mixed-case, whitespace-padded email.
	rec := doJSON(t, h, http.MethodPost, "/api/auth/register", authRequest{Email: "  User@Example.com ", Password: "password123"}, nil, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	cookie := sessionCookie(t, rec)
	if !cookie.HttpOnly {
		t.Error("session cookie must be HttpOnly")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("session cookie SameSite = %v, want Lax", cookie.SameSite)
	}
	if cookie.Path != "/" {
		t.Errorf("session cookie Path = %q, want /", cookie.Path)
	}
	if cookie.Secure {
		t.Error("session cookie must not be Secure in development")
	}
	if cookie.Value == "" {
		t.Error("session cookie must carry a token")
	}

	var user userResponse
	decodeBody(t, rec, &user)
	if user.Email != "user@example.com" {
		t.Fatalf("expected normalized email, got %q", user.Email)
	}

	// /me with cookie.
	rec = doJSON(t, h, http.MethodGet, "/api/auth/me", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("/me: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// /me without cookie.
	rec = doJSON(t, h, http.MethodGet, "/api/auth/me", nil, nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("/me unauthenticated: expected 401, got %d", rec.Code)
	}

	// /me with tampered cookie.
	tampered := &http.Cookie{Name: cookie.Name, Value: cookie.Value + "x"}
	rec = doJSON(t, h, http.MethodGet, "/api/auth/me", nil, tampered, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("/me tampered: expected 401, got %d", rec.Code)
	}

	// Duplicate registration.
	rec = doJSON(t, h, http.MethodPost, "/api/auth/register", authRequest{Email: "user@example.com", Password: "password123"}, nil, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate register: expected 409, got %d", rec.Code)
	}

	// Wrong password.
	rec = doJSON(t, h, http.MethodPost, "/api/auth/login", authRequest{Email: "user@example.com", Password: "wrong-password"}, nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("login wrong password: expected 401, got %d", rec.Code)
	}

	// Unknown email.
	rec = doJSON(t, h, http.MethodPost, "/api/auth/login", authRequest{Email: "nobody@example.com", Password: "password123"}, nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("login unknown email: expected 401, got %d", rec.Code)
	}

	// Correct login.
	rec = doJSON(t, h, http.MethodPost, "/api/auth/login", authRequest{Email: "USER@example.com", Password: "password123"}, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	loginCookie := sessionCookie(t, rec)

	// Logout clears the cookie.
	rec = doJSON(t, h, http.MethodPost, "/api/auth/logout", nil, loginCookie, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout: expected 204, got %d", rec.Code)
	}
	cleared := sessionCookie(t, rec)
	if cleared.MaxAge >= 0 {
		t.Errorf("logout must expire the cookie, MaxAge = %d", cleared.MaxAge)
	}
}

func TestRegisterValidation(t *testing.T) {
	h, _ := newTestServer(t)

	cases := []struct {
		name string
		body any
	}{
		{"invalid email", authRequest{Email: "not-an-email", Password: "password123"}},
		{"empty email", authRequest{Email: "", Password: "password123"}},
		{"short password", authRequest{Email: "a@example.com", Password: "short"}},
		{"long password", authRequest{Email: "a@example.com", Password: string(bytes.Repeat([]byte("a"), 73))}},
		{"unknown field", map[string]string{"email": "a@example.com", "password": "password123", "admin": "true"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doJSON(t, h, http.MethodPost, "/api/auth/register", tc.body, nil, nil)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

var slugPattern = regexp.MustCompile(`^[a-z0-9-]+-[0-9a-f]{8}$`)

func TestMonitorCRUD(t *testing.T) {
	h, _ := newTestServer(t)
	cookie := registerUser(t, h, "crud@example.com")

	// Create with explicit interval.
	rec := doJSON(t, h, http.MethodPost, "/api/monitors", map[string]any{
		"name": "My API", "url": "https://example.com/health", "interval_seconds": 30,
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	decodeBody(t, rec, &created)
	slug, _ := created["slug"].(string)
	if !slugPattern.MatchString(slug) {
		t.Fatalf("unexpected slug %q", slug)
	}
	if created["interval_seconds"].(float64) != 30 {
		t.Fatalf("expected interval 30, got %v", created["interval_seconds"])
	}
	if created["is_active"].(bool) != true {
		t.Fatal("expected is_active true by default")
	}
	if created["timeout_ms"].(float64) != 10000 {
		t.Fatalf("expected default timeout 10000, got %v", created["timeout_ms"])
	}
	id := created["id"].(string)

	// Create with defaults.
	rec = doJSON(t, h, http.MethodPost, "/api/monitors", map[string]any{
		"name": "Docs", "url": "http://docs.example.com",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create default: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var second map[string]any
	decodeBody(t, rec, &second)
	if second["interval_seconds"].(float64) != 60 {
		t.Fatalf("expected default interval 60, got %v", second["interval_seconds"])
	}
	if second["slug"] == slug {
		t.Fatal("expected distinct slugs")
	}

	// List returns both, newest first.
	rec = doJSON(t, h, http.MethodGet, "/api/monitors", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d", rec.Code)
	}
	var list []map[string]any
	decodeBody(t, rec, &list)
	if len(list) != 2 {
		t.Fatalf("expected 2 monitors, got %d", len(list))
	}
	if list[0]["name"] != "Docs" {
		t.Fatalf("expected newest first, got %v", list[0]["name"])
	}

	// Get one.
	rec = doJSON(t, h, http.MethodGet, "/api/monitors/"+id, nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get: expected 200, got %d", rec.Code)
	}

	// Patch name + active, leave interval untouched.
	rec = doJSON(t, h, http.MethodPatch, "/api/monitors/"+id, map[string]any{
		"name": "Renamed API", "is_active": false, "timeout_ms": 5000,
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var patched map[string]any
	decodeBody(t, rec, &patched)
	if patched["name"] != "Renamed API" || patched["is_active"].(bool) != false {
		t.Fatalf("unexpected patched monitor: %v", patched)
	}
	if patched["interval_seconds"].(float64) != 30 {
		t.Fatalf("interval should be preserved, got %v", patched["interval_seconds"])
	}
	if patched["timeout_ms"].(float64) != 5000 {
		t.Fatalf("expected timeout 5000, got %v", patched["timeout_ms"])
	}
	if patched["slug"] != slug {
		t.Fatalf("slug must be immutable, got %v", patched["slug"])
	}

	// Invalid patch.
	rec = doJSON(t, h, http.MethodPatch, "/api/monitors/"+id, map[string]any{"url": "ftp://example.com"}, cookie, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("patch invalid url: expected 400, got %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodPatch, "/api/monitors/"+id, map[string]any{}, cookie, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("patch empty: expected 400, got %d", rec.Code)
	}

	// Delete.
	rec = doJSON(t, h, http.MethodDelete, "/api/monitors/"+id, nil, cookie, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete: expected 204, got %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/monitors/"+id, nil, cookie, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get deleted: expected 404, got %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodDelete, "/api/monitors/"+id, nil, cookie, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("delete again: expected 404, got %d", rec.Code)
	}
}

func TestMonitorUpdateReschedulesAndTracksURLChange(t *testing.T) {
	h, pool := newTestServer(t)
	cookie := registerUser(t, h, "reschedule@example.com")

	rec := doJSON(t, h, http.MethodPost, "/api/monitors", map[string]any{
		"name": "API", "url": "https://old.example.com",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	decodeBody(t, rec, &created)
	id := mustParseUUID(t, created["id"].(string))

	setFutureCheck := func() {
		t.Helper()
		if _, err := pool.Exec(context.Background(), `UPDATE monitors SET next_check_at = now() + interval '1 hour' WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
	}
	// A name-only edit does not reschedule or mark the URL as changed.
	setFutureCheck()
	rec = doJSON(t, h, http.MethodPatch, "/api/monitors/"+id.String(), map[string]any{"name": "Renamed API"}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch name: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var due bool
	var changedAt *time.Time
	if err := pool.QueryRow(context.Background(), `
		SELECT next_check_at <= now(), url_changed_at FROM monitors WHERE id = $1
	`, id).Scan(&due, &changedAt); err != nil {
		t.Fatal(err)
	}
	if due {
		t.Fatal("name-only patch should not reschedule the monitor")
	}
	if changedAt != nil {
		t.Fatalf("name-only patch should not set url_changed_at, got %v", changedAt)
	}

	// Changing the URL makes the monitor due immediately and records the change.
	rec = doJSON(t, h, http.MethodPatch, "/api/monitors/"+id.String(), map[string]any{"url": "https://new.example.com"}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch url: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if err := pool.QueryRow(context.Background(), `
		SELECT next_check_at <= now(), url_changed_at FROM monitors WHERE id = $1
	`, id).Scan(&due, &changedAt); err != nil {
		t.Fatal(err)
	}
	if !due {
		t.Fatal("URL change should make the monitor due immediately")
	}
	if changedAt == nil {
		t.Fatal("URL change should set url_changed_at")
	}

	// Changing the interval also reschedules.
	setFutureCheck()
	rec = doJSON(t, h, http.MethodPatch, "/api/monitors/"+id.String(), map[string]any{"interval_seconds": 120}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch interval: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if err := pool.QueryRow(context.Background(), `SELECT next_check_at <= now() FROM monitors WHERE id = $1`, id).Scan(&due); err != nil {
		t.Fatal(err)
	}
	if !due {
		t.Fatal("interval change should make the monitor due immediately")
	}

	// Resuming a paused monitor makes it due immediately, and pausing keeps it
	// inactive even though the timestamp is set to now().
	rec = doJSON(t, h, http.MethodPatch, "/api/monitors/"+id.String(), map[string]any{"is_active": false}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("pause: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	setFutureCheck()
	rec = doJSON(t, h, http.MethodPatch, "/api/monitors/"+id.String(), map[string]any{"is_active": true}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("resume: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if err := pool.QueryRow(context.Background(), `SELECT next_check_at <= now() FROM monitors WHERE id = $1`, id).Scan(&due); err != nil {
		t.Fatal(err)
	}
	if !due {
		t.Fatal("resuming a monitor should make it due immediately")
	}
}

func TestMonitorValidation(t *testing.T) {
	h, _ := newTestServer(t)
	cookie := registerUser(t, h, "validation@example.com")

	cases := []struct {
		name string
		body map[string]any
	}{
		{"missing name", map[string]any{"url": "https://example.com"}},
		{"whitespace name", map[string]any{"name": "   ", "url": "https://example.com"}},
		{"long name", map[string]any{"name": string(bytes.Repeat([]byte("a"), 101)), "url": "https://example.com"}},
		{"missing url", map[string]any{"name": "API"}},
		{"ftp url", map[string]any{"name": "API", "url": "ftp://example.com"}},
		{"relative url", map[string]any{"name": "API", "url": "/health"}},
		{"interval too small", map[string]any{"name": "API", "url": "https://example.com", "interval_seconds": 10}},
		{"interval too large", map[string]any{"name": "API", "url": "https://example.com", "interval_seconds": 90000}},
		{"timeout too small", map[string]any{"name": "API", "url": "https://example.com", "timeout_ms": 100}},
		{"timeout too large", map[string]any{"name": "API", "url": "https://example.com", "timeout_ms": 60000}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doJSON(t, h, http.MethodPost, "/api/monitors", tc.body, cookie, nil)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestMonitorOwnershipIsolation(t *testing.T) {
	h, _ := newTestServer(t)
	cookieA := registerUser(t, h, "alice@example.com")
	cookieB := registerUser(t, h, "bob@example.com")

	rec := doJSON(t, h, http.MethodPost, "/api/monitors", map[string]any{
		"name": "Alice API", "url": "https://alice.example.com",
	}, cookieA, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", rec.Code)
	}
	var created map[string]any
	decodeBody(t, rec, &created)
	id := created["id"].(string)

	// Bob's list is empty.
	rec = doJSON(t, h, http.MethodGet, "/api/monitors", nil, cookieB, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d", rec.Code)
	}
	var list []map[string]any
	decodeBody(t, rec, &list)
	if len(list) != 0 {
		t.Fatalf("bob should see no monitors, got %d", len(list))
	}

	// Bob cannot read, update, or delete Alice's monitor.
	for _, tc := range []struct {
		method string
		body   any
	}{
		{http.MethodGet, nil},
		{http.MethodPatch, map[string]any{"name": "Hijacked"}},
		{http.MethodDelete, nil},
	} {
		rec = doJSON(t, h, tc.method, "/api/monitors/"+id, tc.body, cookieB, nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s as bob: expected 404, got %d: %s", tc.method, rec.Code, rec.Body.String())
		}
	}

	// Alice's monitor is untouched.
	rec = doJSON(t, h, http.MethodGet, "/api/monitors/"+id, nil, cookieA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("alice get: expected 200, got %d", rec.Code)
	}
	var aliceMonitor map[string]any
	decodeBody(t, rec, &aliceMonitor)
	if aliceMonitor["name"] != "Alice API" {
		t.Fatalf("alice's monitor was modified: %v", aliceMonitor["name"])
	}
}

func TestOriginGuard(t *testing.T) {
	h, _ := newTestServer(t)

	// Cross-origin mutation is rejected.
	rec := doJSON(t, h, http.MethodPost, "/api/auth/register",
		authRequest{Email: "origin@example.com", Password: "password123"}, nil,
		map[string]string{"Origin": "https://evil.example"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("evil origin: expected 403, got %d", rec.Code)
	}

	// Allowed origin passes.
	rec = doJSON(t, h, http.MethodPost, "/api/auth/register",
		authRequest{Email: "origin@example.com", Password: "password123"}, nil,
		map[string]string{"Origin": "http://localhost:3001"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("allowed origin: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// Read requests are not blocked by origin.
	rec = doJSON(t, h, http.MethodGet, "/healthz", nil, nil,
		map[string]string{"Origin": "https://evil.example"})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET with foreign origin: expected 200, got %d", rec.Code)
	}
}
