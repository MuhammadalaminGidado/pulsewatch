package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"time"

	"github.com/google/uuid"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/auth"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/monitors"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/prober"
)

const maxMonitorNameLength = 100

type createMonitorRequest struct {
	Name            string `json:"name"`
	URL             string `json:"url"`
	IntervalSeconds *int   `json:"interval_seconds"`
	TimeoutMs       *int   `json:"timeout_ms"`
	IsActive        *bool  `json:"is_active"`
}

type updateMonitorRequest struct {
	Name            *string `json:"name"`
	URL             *string `json:"url"`
	IntervalSeconds *int    `json:"interval_seconds"`
	TimeoutMs       *int    `json:"timeout_ms"`
	IsActive        *bool   `json:"is_active"`
}

func validateMonitorName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", errors.New("name is required")
	}
	if utf8.RuneCountInString(name) > maxMonitorNameLength {
		return "", fmt.Errorf("name must be at most %d characters", maxMonitorNameLength)
	}
	return name, nil
}

func validateMonitorURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("url is required")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("url must be a valid http or https URL")
	}
	return raw, nil
}

func validateInterval(seconds int) error {
	if seconds < monitors.MinIntervalSeconds || seconds > monitors.MaxIntervalSeconds {
		return fmt.Errorf("interval_seconds must be between %d and %d", monitors.MinIntervalSeconds, monitors.MaxIntervalSeconds)
	}
	return nil
}

func validateTimeout(ms int) error {
	if ms < monitors.MinTimeoutMs || ms > monitors.MaxTimeoutMs {
		return fmt.Errorf("timeout_ms must be between %d and %d", monitors.MinTimeoutMs, monitors.MaxTimeoutMs)
	}
	return nil
}

func (s *Server) handleListMonitors(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserFromContext(r.Context())
	list, err := s.monitors.ListByUser(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load monitors")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateMonitor(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserFromContext(r.Context())

	var req createMonitorRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	name, err := validateMonitorName(req.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rawURL, err := validateMonitorURL(req.URL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	params := monitors.CreateParams{
		Name:            name,
		URL:             rawURL,
		IntervalSeconds: monitors.DefaultIntervalSeconds,
		TimeoutMs:       monitors.DefaultTimeoutMs,
		IsActive:        true,
	}
	if req.IntervalSeconds != nil {
		if err := validateInterval(*req.IntervalSeconds); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		params.IntervalSeconds = *req.IntervalSeconds
	}
	if req.TimeoutMs != nil {
		if err := validateTimeout(*req.TimeoutMs); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		params.TimeoutMs = *req.TimeoutMs
	}
	if req.IsActive != nil {
		params.IsActive = *req.IsActive
	}

	monitor, err := s.monitors.Create(r.Context(), userID, params)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create monitor")
		return
	}
	// Seed the initial snapshot so public pages show "pending" immediately.
	_ = s.snapshots.RefreshMonitor(r.Context(), s.pool, monitor.ID, time.Now())
	writeJSON(w, http.StatusCreated, monitor)
}

func (s *Server) handleGetMonitor(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserFromContext(r.Context())
	id, ok := parseUUIDPath(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "monitor not found")
		return
	}

	monitor, err := s.monitors.Get(r.Context(), userID, id)
	if errors.Is(err, monitors.ErrNotFound) {
		writeError(w, http.StatusNotFound, "monitor not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load monitor")
		return
	}
	writeJSON(w, http.StatusOK, monitor)
}

func (s *Server) handleUpdateMonitor(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserFromContext(r.Context())
	id, ok := parseUUIDPath(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "monitor not found")
		return
	}

	var req updateMonitorRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Name == nil && req.URL == nil && req.IntervalSeconds == nil && req.TimeoutMs == nil && req.IsActive == nil {
		writeError(w, http.StatusBadRequest, "at least one field is required")
		return
	}

	var params monitors.UpdateParams
	if req.Name != nil {
		name, err := validateMonitorName(*req.Name)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		params.Name = &name
	}
	if req.URL != nil {
		rawURL, err := validateMonitorURL(*req.URL)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		params.URL = &rawURL
	}
	if req.IntervalSeconds != nil {
		if err := validateInterval(*req.IntervalSeconds); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		params.IntervalSeconds = req.IntervalSeconds
	}
	if req.TimeoutMs != nil {
		if err := validateTimeout(*req.TimeoutMs); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		params.TimeoutMs = req.TimeoutMs
	}
	params.IsActive = req.IsActive

	monitor, err := s.monitors.Update(r.Context(), userID, id, params)
	if errors.Is(err, monitors.ErrNotFound) {
		writeError(w, http.StatusNotFound, "monitor not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update monitor")
		return
	}
	// Refresh the public snapshot (and any status pages containing it) so
	// renames, URL changes, and pause/resume show up before the next probe.
	// The store also sets next_check_at to now() for URL, interval, and resume
	// changes, so the scheduler probes the monitor on its next tick.
	_ = s.snapshots.RefreshMonitor(r.Context(), s.pool, monitor.ID, time.Now())
	writeJSON(w, http.StatusOK, monitor)
}

// handleCheckMonitor queues an immediate probe for one monitor. The probe runs
// asynchronously through the scheduler's worker pool; clients poll the monitor
// (or overview) for the refreshed result.
func (s *Server) handleCheckMonitor(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserFromContext(r.Context())
	id, ok := parseUUIDPath(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "monitor not found")
		return
	}

	monitor, err := s.monitors.Get(r.Context(), userID, id)
	if errors.Is(err, monitors.ErrNotFound) {
		writeError(w, http.StatusNotFound, "monitor not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load monitor")
		return
	}
	if !monitor.IsActive {
		writeError(w, http.StatusBadRequest, "monitor is paused")
		return
	}
	if s.checkTrigger == nil {
		writeError(w, http.StatusServiceUnavailable, "checking is not available")
		return
	}

	switch err := s.checkTrigger(r.Context(), monitor.ID); {
	case err == nil:
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued"})
	case errors.Is(err, prober.ErrCheckInFlight):
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "already_running"})
	case errors.Is(err, prober.ErrMonitorNotFound):
		writeError(w, http.StatusNotFound, "monitor not found")
	case errors.Is(err, prober.ErrQueueFull):
		writeError(w, http.StatusServiceUnavailable, "check queue is busy, try again")
	default:
		writeError(w, http.StatusInternalServerError, "could not queue check")
	}
}

func (s *Server) handleDeleteMonitor(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserFromContext(r.Context())
	id, ok := parseUUIDPath(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "monitor not found")
		return
	}
	// Remember which status pages included this monitor so their snapshots can
	// be rebuilt after the membership rows cascade away.
	pageIDs, _ := s.statusPages.PageIDsForMonitor(r.Context(), s.pool, id)

	err := s.monitors.Delete(r.Context(), userID, id)
	if errors.Is(err, monitors.ErrNotFound) {
		writeError(w, http.StatusNotFound, "monitor not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete monitor")
		return
	}
	for _, pageID := range pageIDs {
		s.refreshPageSnapshot(r, pageID)
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseUUIDPath(r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}
