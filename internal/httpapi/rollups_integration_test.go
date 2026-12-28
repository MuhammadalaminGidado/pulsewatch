package httpapi

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/rollups"
)

func TestMonitorRollupEndpoints(t *testing.T) {
	h, pool := newTestServer(t)
	cookie := registerUser(t, h, "rollups@example.com")

	rec := doJSON(t, h, http.MethodPost, "/api/monitors", map[string]any{
		"name": "API", "url": "https://api.example.com/health",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create monitor: %d %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	decodeBody(t, rec, &created)
	id := created["id"].(string)

	now := time.Now().UTC()
	insert := func(up bool, status, ms int, at time.Time, msg string) {
		t.Helper()
		var msgPtr *string
		if msg != "" {
			msgPtr = &msg
		}
		if _, err := pool.Exec(context.Background(), `
			INSERT INTO check_logs (monitor_id, status_code, response_time_ms, is_up, error, checked_at)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, id, status, ms, up, msgPtr, at); err != nil {
			t.Fatal(err)
		}
	}
	insert(true, 200, 100, now.Add(-2*time.Hour), "")
	insert(true, 200, 200, now.Add(-1*time.Hour), "")
	insert(false, 500, 1000, now.Add(-30*time.Minute), "unexpected status 500")

	// Summary.
	rec = doJSON(t, h, http.MethodGet, "/api/monitors/"+id+"/summary", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("summary: %d %s", rec.Code, rec.Body.String())
	}
	var summary rollups.Summary
	decodeBody(t, rec, &summary)
	w := summary.Windows["24h"]
	if w.Checks != 3 {
		t.Fatalf("expected 3 checks in 24h, got %d", w.Checks)
	}
	if math.Abs(w.UptimePct-66.6666666667) > 1e-4 {
		t.Errorf("24h uptime = %v, want ~66.67", w.UptimePct)
	}
	if math.Abs(w.AvgResponseMs-150) > 1e-6 || math.Abs(w.P50ResponseMs-150) > 1e-6 || math.Abs(w.P95ResponseMs-195) > 1e-6 {
		t.Errorf("unexpected latency stats: %+v", w)
	}
	for _, key := range []string{"7d", "30d", "90d"} {
		if summary.Windows[key].Checks != 3 {
			t.Errorf("expected 3 checks in %s, got %d", key, summary.Windows[key].Checks)
		}
	}

	// Series.
	rec = doJSON(t, h, http.MethodGet, "/api/monitors/"+id+"/series?window=24h", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("series: %d %s", rec.Code, rec.Body.String())
	}
	var series seriesResponse
	decodeBody(t, rec, &series)
	if series.Window != "24h" || series.BucketSeconds != 900 {
		t.Fatalf("unexpected series metadata: window=%q bucket=%d", series.Window, series.BucketSeconds)
	}
	if len(series.Buckets) == 0 {
		t.Fatal("expected at least one bucket")
	}
	total := 0
	for _, b := range series.Buckets {
		total += b.Checks
	}
	if total != 3 {
		t.Fatalf("expected buckets to sum to 3 checks, got %d", total)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/monitors/"+id+"/series", nil, cookie, nil)
	if rec.Code != http.StatusOK || seriesResponseWindow(t, rec.Body.Bytes()) != "24h" {
		t.Fatalf("default series window should be 24h, got %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodGet, "/api/monitors/"+id+"/series?window=5m", nil, cookie, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid window: expected 400, got %d", rec.Code)
	}

	// Checks.
	rec = doJSON(t, h, http.MethodGet, "/api/monitors/"+id+"/checks?limit=2", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("checks: %d %s", rec.Code, rec.Body.String())
	}
	var checks []rollups.Check
	decodeBody(t, rec, &checks)
	if len(checks) != 2 {
		t.Fatalf("expected 2 checks, got %d", len(checks))
	}
	if checks[0].IsUp || checks[0].Error != "unexpected status 500" {
		t.Fatalf("expected newest check to be the failure, got %+v", checks[0])
	}
	rec = doJSON(t, h, http.MethodGet, "/api/monitors/"+id+"/checks?window=24h&limit=100", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("checks windowed: %d", rec.Code)
	}
	var allChecks []rollups.Check
	decodeBody(t, rec, &allChecks)
	if len(allChecks) != 3 {
		t.Fatalf("expected 3 checks within 24h, got %d", len(allChecks))
	}
	for _, bad := range []string{"0", "501", "abc"} {
		rec = doJSON(t, h, http.MethodGet, "/api/monitors/"+id+"/checks?limit="+bad, nil, cookie, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("limit=%s: expected 400, got %d", bad, rec.Code)
		}
	}

	// Incidents.
	rec = doJSON(t, h, http.MethodGet, "/api/monitors/"+id+"/incidents", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("incidents: %d %s", rec.Code, rec.Body.String())
	}
	var inc []map[string]any
	decodeBody(t, rec, &inc)
	if len(inc) != 0 {
		t.Fatalf("expected no incidents yet, got %d", len(inc))
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO incidents (monitor_id, started_at, summary) VALUES ($1, $2, $3)
	`, id, now.Add(-time.Hour), "API appears to be down"); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/monitors/"+id+"/incidents", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("incidents: %d", rec.Code)
	}
	decodeBody(t, rec, &inc)
	if len(inc) != 1 || inc[0]["summary"] != "API appears to be down" || inc[0]["resolved_at"] != nil {
		t.Fatalf("unexpected incidents: %+v", inc)
	}

	// Malformed monitor ID.
	rec = doJSON(t, h, http.MethodGet, "/api/monitors/not-a-uuid/summary", nil, cookie, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("malformed id: expected 404, got %d", rec.Code)
	}

	// Other users cannot read rollups for this monitor.
	otherCookie := registerUser(t, h, "other-rollups@example.com")
	paths := []string{
		"/api/monitors/" + id + "/summary",
		"/api/monitors/" + id + "/series",
		"/api/monitors/" + id + "/checks",
		"/api/monitors/" + id + "/incidents",
	}
	for _, p := range paths {
		rec = doJSON(t, h, http.MethodGet, p, nil, otherCookie, nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("other user %s: expected 404, got %d", p, rec.Code)
		}
		rec = doJSON(t, h, http.MethodGet, p, nil, nil, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated %s: expected 401, got %d", p, rec.Code)
		}
	}
}

func seriesResponseWindow(t *testing.T, body []byte) string {
	t.Helper()
	var series seriesResponse
	if err := json.Unmarshal(body, &series); err != nil {
		t.Fatalf("decode series: %v (%s)", err, string(body))
	}
	return series.Window
}
