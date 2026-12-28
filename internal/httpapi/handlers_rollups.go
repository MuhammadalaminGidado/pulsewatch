package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/auth"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/incidents"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/monitors"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/rollups"
)

// requireMonitorOwner parses {id} and verifies the current user owns it. It
// writes the error response and returns false when the check fails.
func (s *Server) requireMonitorOwner(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	userID, _ := auth.UserFromContext(r.Context())
	id, ok := parseUUIDPath(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "monitor not found")
		return uuid.Nil, false
	}
	if _, err := s.monitors.Get(r.Context(), userID, id); errors.Is(err, monitors.ErrNotFound) {
		writeError(w, http.StatusNotFound, "monitor not found")
		return uuid.Nil, false
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load monitor")
		return uuid.Nil, false
	}
	return id, true
}

func (s *Server) handleMonitorSummary(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireMonitorOwner(w, r)
	if !ok {
		return
	}
	summary, err := rollups.ComputeSummary(r.Context(), s.pool, id, time.Now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not compute summary")
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

type seriesResponse struct {
	MonitorID     uuid.UUID        `json:"monitor_id"`
	Window        string           `json:"window"`
	From          time.Time        `json:"from"`
	To            time.Time        `json:"to"`
	BucketSeconds int              `json:"bucket_seconds"`
	Buckets       []rollups.Bucket `json:"buckets"`
}

func (s *Server) handleMonitorSeries(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireMonitorOwner(w, r)
	if !ok {
		return
	}
	key := r.URL.Query().Get("window")
	if key == "" {
		key = "24h"
	}
	spec, ok := rollups.WindowByKey(key)
	if !ok {
		writeError(w, http.StatusBadRequest, "window must be one of 24h, 7d, 30d, 90d")
		return
	}

	now := time.Now()
	since := now.Add(-spec.Duration)
	buckets, err := rollups.Series(r.Context(), s.pool, id, since, now, spec.BucketSeconds)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load series")
		return
	}
	writeJSON(w, http.StatusOK, seriesResponse{
		MonitorID:     id,
		Window:        key,
		From:          since,
		To:            now,
		BucketSeconds: spec.BucketSeconds,
		Buckets:       buckets,
	})
}

func (s *Server) handleMonitorChecks(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireMonitorOwner(w, r)
	if !ok {
		return
	}
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 500 {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and 500")
			return
		}
		limit = n
	}

	since := time.Time{}
	if raw := r.URL.Query().Get("window"); raw != "" {
		spec, ok := rollups.WindowByKey(raw)
		if !ok {
			writeError(w, http.StatusBadRequest, "window must be one of 24h, 7d, 30d, 90d")
			return
		}
		since = time.Now().Add(-spec.Duration)
	}

	checks, err := rollups.RecentChecks(r.Context(), s.pool, id, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load checks")
		return
	}
	// RecentChecks is ordered newest first; apply the optional window filter
	// in memory since the limit already bounds the result set.
	if !since.IsZero() {
		filtered := checks[:0]
		for _, c := range checks {
			if !c.CheckedAt.Before(since) {
				filtered = append(filtered, c)
			}
		}
		checks = filtered
	}
	writeJSON(w, http.StatusOK, checks)
}

func (s *Server) handleMonitorIncidents(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireMonitorOwner(w, r)
	if !ok {
		return
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 200 {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and 200")
			return
		}
		limit = n
	}

	list, err := incidents.ListByMonitor(r.Context(), s.pool, id, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load incidents")
		return
	}
	writeJSON(w, http.StatusOK, list)
}
