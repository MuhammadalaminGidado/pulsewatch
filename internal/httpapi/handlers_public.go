package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/snapshots"
)

func isNotFound(err error) bool {
	return errors.Is(err, snapshots.ErrNotFound)
}

// handlePublicMonitor serves the cached snapshot for a single monitor slug.
func (s *Server) handlePublicMonitor(w http.ResponseWriter, r *http.Request) {
	monitorSlug := r.PathValue("slug")
	s.servePublicJSON(w, r, "monitor:"+monitorSlug, func(ctx context.Context) ([]byte, error) {
		snap, err := s.snapshots.GetBySlug(ctx, monitorSlug)
		if err != nil {
			return nil, err
		}
		return json.Marshal(snap)
	})
}

// handlePublicStatusPage serves the cached snapshot for an aggregate status
// page slug.
func (s *Server) handlePublicStatusPage(w http.ResponseWriter, r *http.Request) {
	pageSlug := r.PathValue("slug")
	s.servePublicJSON(w, r, "page:"+pageSlug, func(ctx context.Context) ([]byte, error) {
		snap, err := s.snapshots.GetStatusPageBySlug(ctx, pageSlug)
		if err != nil {
			return nil, err
		}
		return json.Marshal(snap)
	})
}
