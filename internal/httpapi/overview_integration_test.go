package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/incidents"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/rollups"
)

type overviewItemResponse struct {
	Monitor struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		URL  string `json:"url"`
		Slug string `json:"slug"`
	} `json:"monitor"`
	Summary24h   rollups.WindowStats `json:"summary_24h"`
	LatestCheck  *rollups.Check      `json:"latest_check"`
	OpenIncident *incidents.Incident `json:"open_incident"`
}

func TestMonitorsOverview(t *testing.T) {
	h, pool := newTestServer(t)
	cookieA := registerUser(t, h, "overview-a@example.com")
	cookieB := registerUser(t, h, "overview-b@example.com")

	// Fresh account with no monitors returns an empty array, not null.
	rec := doJSON(t, h, http.MethodGet, "/api/monitors/overview", nil, cookieA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty overview: %d %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); body != "[]\n" {
		t.Fatalf("expected empty overview array, got %q", body)
	}

	m1 := createMonitorViaAPI(t, h, cookieA, "API", "https://api.example.com/health")
	m2 := createMonitorViaAPI(t, h, cookieA, "Web", "https://web.example.com")
	createMonitorViaAPI(t, h, cookieB, "Bob API", "https://bob.example.com")

	now := time.Now().UTC().Truncate(time.Second)
	proberStore := wireProber(pool, 2, 1)
	// m1: healthy, with an old check outside the 24h window that must not count.
	recordCheck(t, proberStore, m1["id"].(string), true, now.Add(-25*time.Hour))
	recordCheck(t, proberStore, m1["id"].(string), true, now.Add(-2*time.Minute))
	// m2: two consecutive failures open an incident.
	recordCheck(t, proberStore, m2["id"].(string), false, now.Add(-3*time.Minute))
	recordCheck(t, proberStore, m2["id"].(string), false, now.Add(-2*time.Minute))

	rec = doJSON(t, h, http.MethodGet, "/api/monitors/overview", nil, cookieA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview: %d %s", rec.Code, rec.Body.String())
	}
	var items []overviewItemResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 monitors for user A, got %d", len(items))
	}

	byName := make(map[string]overviewItemResponse, len(items))
	for _, item := range items {
		byName[item.Monitor.Name] = item
	}
	if _, ok := byName["Bob API"]; ok {
		t.Fatal("overview leaked another user's monitor")
	}

	api := byName["API"]
	if api.Monitor.ID != m1["id"].(string) {
		t.Fatalf("unexpected monitor payload: %+v", api.Monitor)
	}
	if api.Summary24h.Checks != 1 || api.Summary24h.UptimePct != 100 {
		t.Fatalf("expected 24h summary over the single recent check at 100%% (excluding old check), got %+v", api.Summary24h)
	}
	if api.LatestCheck == nil || !api.LatestCheck.IsUp {
		t.Fatalf("expected healthy latest check, got %+v", api.LatestCheck)
	}
	if api.OpenIncident != nil {
		t.Fatalf("expected no open incident, got %+v", api.OpenIncident)
	}

	web := byName["Web"]
	if web.Summary24h.Checks != 2 || web.Summary24h.UptimePct != 0 {
		t.Fatalf("expected 0%% uptime over 2 failed checks, got %+v", web.Summary24h)
	}
	if web.LatestCheck == nil || web.LatestCheck.IsUp {
		t.Fatalf("expected failing latest check, got %+v", web.LatestCheck)
	}
	if web.OpenIncident == nil || web.OpenIncident.ResolvedAt != nil {
		t.Fatalf("expected open incident on Web, got %+v", web.OpenIncident)
	}

	// Monitor with no checks yet still appears with zeroed stats.
	m3 := createMonitorViaAPI(t, h, cookieB, "Fresh", "https://fresh.example.com")
	rec = doJSON(t, h, http.MethodGet, "/api/monitors/overview", nil, cookieB, nil)
	items = nil
	decodeBody(t, rec, &items)
	if rec.Code != http.StatusOK || len(items) != 2 {
		t.Fatalf("user B overview: %d %d items", rec.Code, len(items))
	}
	for _, item := range items {
		if item.Monitor.ID == m3["id"].(string) {
			if item.Summary24h.Checks != 0 || item.LatestCheck != nil || item.OpenIncident != nil {
				t.Fatalf("expected empty overview item for unchecked monitor, got %+v", item)
			}
		}
	}
}
