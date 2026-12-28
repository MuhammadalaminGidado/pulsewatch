package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/auth"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/monitors"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/statuspages"
)

type createStatusPageRequest struct {
	Name       string      `json:"name"`
	MonitorIDs []uuid.UUID `json:"monitor_ids"`
}

type updateStatusPageRequest struct {
	Name *string `json:"name"`
}

type addPageMonitorRequest struct {
	MonitorID uuid.UUID `json:"monitor_id"`
}

func (s *Server) ownedPage(w http.ResponseWriter, r *http.Request) (statuspages.Page, bool) {
	userID, _ := auth.UserFromContext(r.Context())
	id, ok := parseUUIDPath(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "status page not found")
		return statuspages.Page{}, false
	}
	page, err := s.statusPages.Get(r.Context(), userID, id)
	if errors.Is(err, statuspages.ErrNotFound) {
		writeError(w, http.StatusNotFound, "status page not found")
		return statuspages.Page{}, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load status page")
		return statuspages.Page{}, false
	}
	return page, true
}

func (s *Server) refreshPageSnapshot(r *http.Request, pageID uuid.UUID) {
	_ = s.snapshots.RefreshStatusPage(r.Context(), s.pool, pageID, time.Now())
}

func (s *Server) handleListStatusPages(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserFromContext(r.Context())
	pages, err := s.statusPages.ListByUser(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load status pages")
		return
	}
	writeJSON(w, http.StatusOK, pages)
}

func (s *Server) handleCreateStatusPage(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserFromContext(r.Context())

	var req createStatusPageRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	name, err := validateMonitorName(req.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	seen := make(map[uuid.UUID]struct{}, len(req.MonitorIDs))
	unique := make([]uuid.UUID, 0, len(req.MonitorIDs))
	for _, monitorID := range req.MonitorIDs {
		if monitorID == uuid.Nil {
			writeError(w, http.StatusBadRequest, "monitor_ids must contain valid monitor IDs")
			return
		}
		if _, dup := seen[monitorID]; dup {
			continue
		}
		if _, err := s.monitors.Get(r.Context(), userID, monitorID); errors.Is(err, monitors.ErrNotFound) {
			writeError(w, http.StatusNotFound, "monitor not found")
			return
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load monitors")
			return
		}
		seen[monitorID] = struct{}{}
		unique = append(unique, monitorID)
	}

	page, err := s.statusPages.Create(r.Context(), userID, name, unique)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create status page")
		return
	}
	s.refreshPageSnapshot(r, page.ID)
	writeJSON(w, http.StatusCreated, page)
}

func (s *Server) handleGetStatusPage(w http.ResponseWriter, r *http.Request) {
	page, ok := s.ownedPage(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleUpdateStatusPage(w http.ResponseWriter, r *http.Request) {
	page, ok := s.ownedPage(w, r)
	if !ok {
		return
	}
	var req updateStatusPageRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Name == nil {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	name, err := validateMonitorName(*req.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	userID, _ := auth.UserFromContext(r.Context())
	updated, err := s.statusPages.UpdateName(r.Context(), userID, page.ID, name)
	if errors.Is(err, statuspages.ErrNotFound) {
		writeError(w, http.StatusNotFound, "status page not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update status page")
		return
	}
	s.refreshPageSnapshot(r, page.ID)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteStatusPage(w http.ResponseWriter, r *http.Request) {
	page, ok := s.ownedPage(w, r)
	if !ok {
		return
	}
	userID, _ := auth.UserFromContext(r.Context())
	err := s.statusPages.Delete(r.Context(), userID, page.ID)
	if errors.Is(err, statuspages.ErrNotFound) {
		writeError(w, http.StatusNotFound, "status page not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete status page")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAddPageMonitor(w http.ResponseWriter, r *http.Request) {
	page, ok := s.ownedPage(w, r)
	if !ok {
		return
	}
	var req addPageMonitorRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.MonitorID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "monitor_id is required")
		return
	}

	userID, _ := auth.UserFromContext(r.Context())
	if _, err := s.monitors.Get(r.Context(), userID, req.MonitorID); errors.Is(err, monitors.ErrNotFound) {
		writeError(w, http.StatusNotFound, "monitor not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load monitor")
		return
	}

	if err := s.statusPages.AddMonitor(r.Context(), page.ID, req.MonitorID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not add monitor to status page")
		return
	}
	s.refreshPageSnapshot(r, page.ID)

	updated, err := s.statusPages.Get(r.Context(), userID, page.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load status page")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleRemovePageMonitor(w http.ResponseWriter, r *http.Request) {
	page, ok := s.ownedPage(w, r)
	if !ok {
		return
	}
	monitorID, ok := parseUUIDPath(r, "monitorId")
	if !ok {
		writeError(w, http.StatusNotFound, "monitor not on status page")
		return
	}

	removed, err := s.statusPages.RemoveMonitor(r.Context(), page.ID, monitorID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not remove monitor from status page")
		return
	}
	if !removed {
		writeError(w, http.StatusNotFound, "monitor not on status page")
		return
	}
	s.refreshPageSnapshot(r, page.ID)
	w.WriteHeader(http.StatusNoContent)
}
