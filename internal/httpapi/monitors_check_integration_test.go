package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/prober"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/testutil"
)

func newTestServerWithTrigger(t *testing.T, trigger CheckTrigger) (http.Handler, *pgxpool.Pool) {
	t.Helper()
	pool := testutil.OpenDB(t)
	return New(pool, defaultTestConfig(), WithCheckTrigger(trigger)).Handler(), pool
}

func TestCheckMonitorEndpoint(t *testing.T) {
	var (
		triggered  []uuid.UUID
		triggerErr error
	)
	trigger := func(_ context.Context, id uuid.UUID) error {
		triggered = append(triggered, id)
		return triggerErr
	}
	h, _ := newTestServerWithTrigger(t, trigger)

	cookieA := registerUser(t, h, "check-a@example.com")
	cookieB := registerUser(t, h, "check-b@example.com")
	monitor := createMonitorViaAPI(t, h, cookieA, "API", "https://api.example.com")
	idStr := monitor["id"].(string)
	id := mustParseUUID(t, idStr)

	// Authentication is required.
	rec := doJSON(t, h, http.MethodPost, "/api/monitors/"+idStr+"/check", nil, nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated check: expected 401, got %d", rec.Code)
	}

	// Another user cannot trigger someone else's monitor.
	rec = doJSON(t, h, http.MethodPost, "/api/monitors/"+idStr+"/check", nil, cookieB, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("foreign check: expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(triggered) != 0 {
		t.Fatalf("foreign check should not trigger, got %v", triggered)
	}

	// Owner queues a check.
	rec = doJSON(t, h, http.MethodPost, "/api/monitors/"+idStr+"/check", nil, cookieA, nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("owner check: expected 202, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]string
	decodeBody(t, rec, &body)
	if body["status"] != "queued" {
		t.Fatalf("unexpected check response: %v", body)
	}
	if len(triggered) != 1 || triggered[0] != id {
		t.Fatalf("expected trigger for %s, got %v", id, triggered)
	}

	// A probe already in flight is accepted without queueing another.
	triggerErr = prober.ErrCheckInFlight
	rec = doJSON(t, h, http.MethodPost, "/api/monitors/"+idStr+"/check", nil, cookieA, nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("in-flight check: expected 202, got %d", rec.Code)
	}
	body = nil
	decodeBody(t, rec, &body)
	if body["status"] != "already_running" {
		t.Fatalf("unexpected in-flight response: %v", body)
	}

	// A full worker queue surfaces as 503.
	triggerErr = prober.ErrQueueFull
	rec = doJSON(t, h, http.MethodPost, "/api/monitors/"+idStr+"/check", nil, cookieA, nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("full queue: expected 503, got %d", rec.Code)
	}

	// Paused monitors cannot be checked.
	triggerErr = nil
	rec = doJSON(t, h, http.MethodPatch, "/api/monitors/"+idStr, map[string]any{"is_active": false}, cookieA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("pause monitor: expected 200, got %d", rec.Code)
	}
	callsBefore := len(triggered)
	rec = doJSON(t, h, http.MethodPost, "/api/monitors/"+idStr+"/check", nil, cookieA, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("paused check: expected 400, got %d", rec.Code)
	}
	if len(triggered) != callsBefore {
		t.Fatal("paused monitor should not trigger a check")
	}
}

func TestCheckMonitorUnavailableWithoutTrigger(t *testing.T) {
	h, _ := newTestServer(t)
	cookie := registerUser(t, h, "check-none@example.com")
	monitor := createMonitorViaAPI(t, h, cookie, "API", "https://api.example.com")

	rec := doJSON(t, h, http.MethodPost, "/api/monitors/"+monitor["id"].(string)+"/check", nil, cookie, nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 without a trigger, got %d: %s", rec.Code, rec.Body.String())
	}
}
