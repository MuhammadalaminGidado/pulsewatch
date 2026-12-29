package httpapi

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/auth"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/incidents"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/monitors"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/rollups"
)

// overviewItem is one monitor card on the dashboard: the monitor plus the
// latest check, its 24h rollup, and any open incident.
type overviewItem struct {
	Monitor      monitors.Monitor    `json:"monitor"`
	Summary24h   rollups.WindowStats `json:"summary_24h"`
	LatestCheck  *rollups.Check      `json:"latest_check"`
	OpenIncident *incidents.Incident `json:"open_incident"`
}

// handleMonitorsOverview returns every monitor owned by the current user with
// the data the dashboard cards need, in a handful of batched queries instead
// of the 3-per-monitor fan-out.
func (s *Server) handleMonitorsOverview(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserFromContext(r.Context())
	ctx := r.Context()

	list, err := s.monitors.ListByUser(ctx, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load monitors")
		return
	}

	items := make([]overviewItem, 0, len(list))
	if len(list) == 0 {
		writeJSON(w, http.StatusOK, items)
		return
	}

	ids := make([]uuid.UUID, len(list))
	for i, m := range list {
		ids[i] = m.ID
	}

	now := time.Now()
	spec, _ := rollups.WindowByKey("24h")
	stats, err := rollups.WindowStatsForMonitors(ctx, s.pool, ids, now.Add(-spec.Duration))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not compute summaries")
		return
	}
	latest, err := rollups.LatestChecks(ctx, s.pool, ids)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load latest checks")
		return
	}
	open, err := incidents.OpenByMonitors(ctx, s.pool, ids)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load incidents")
		return
	}

	for _, m := range list {
		item := overviewItem{
			Monitor:    m,
			Summary24h: stats[m.ID],
		}
		if c, ok := latest[m.ID]; ok {
			item.LatestCheck = &c
		}
		if inc, ok := open[m.ID]; ok {
			item.OpenIncident = &inc
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, items)
}
