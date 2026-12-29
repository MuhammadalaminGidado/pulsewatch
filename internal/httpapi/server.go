package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/auth"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/config"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/monitors"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/snapshots"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/statuspages"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/users"
)

// Pinger is the dependency the health endpoint needs from the database.
type Pinger interface {
	Ping(ctx context.Context) error
}

// CheckTrigger queues an immediate probe for a monitor.
type CheckTrigger func(ctx context.Context, monitorID uuid.UUID) error

// Option customizes a Server.
type Option func(*Server)

// WithCheckTrigger wires the immediate-check path used by the Check now
// endpoint. Without it the endpoint reports that checking is unavailable.
func WithCheckTrigger(trigger CheckTrigger) Option {
	return func(s *Server) { s.checkTrigger = trigger }
}

// Server wires HTTP handlers to their stores and configuration.
type Server struct {
	cfg          config.Config
	pool         *pgxpool.Pool
	users        *users.Store
	monitors     *monitors.Store
	statusPages  *statuspages.Store
	snapshots    *snapshots.Store
	tokens       *auth.TokenManager
	publicCache  *responseCache
	checkTrigger CheckTrigger
}

// New builds a Server.
func New(pool *pgxpool.Pool, cfg config.Config, opts ...Option) *Server {
	s := &Server{
		cfg:         cfg,
		pool:        pool,
		users:       users.NewStore(pool),
		monitors:    monitors.NewStore(pool),
		statusPages: statuspages.NewStore(pool),
		snapshots:   snapshots.NewStore(pool),
		tokens:      auth.NewTokenManager(cfg.SessionSecret, cfg.SessionTTL),
		publicCache: newResponseCache(cfg.PublicCacheTTL),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Handler returns the fully wired HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", healthHandler(s.pool))

	mux.HandleFunc("POST /api/auth/register", s.handleRegister)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.Handle("GET /api/auth/me", s.withAuth(s.handleMe))

	mux.Handle("GET /api/monitors", s.withAuth(s.handleListMonitors))
	mux.Handle("GET /api/monitors/overview", s.withAuth(s.handleMonitorsOverview))
	mux.Handle("POST /api/monitors", s.withAuth(s.handleCreateMonitor))
	mux.Handle("GET /api/monitors/{id}", s.withAuth(s.handleGetMonitor))
	mux.Handle("PATCH /api/monitors/{id}", s.withAuth(s.handleUpdateMonitor))
	mux.Handle("DELETE /api/monitors/{id}", s.withAuth(s.handleDeleteMonitor))
	mux.Handle("POST /api/monitors/{id}/check", s.withAuth(s.handleCheckMonitor))
	mux.Handle("GET /api/monitors/{id}/summary", s.withAuth(s.handleMonitorSummary))
	mux.Handle("GET /api/monitors/{id}/series", s.withAuth(s.handleMonitorSeries))
	mux.Handle("GET /api/monitors/{id}/checks", s.withAuth(s.handleMonitorChecks))
	mux.Handle("GET /api/monitors/{id}/incidents", s.withAuth(s.handleMonitorIncidents))

	mux.Handle("GET /api/status-pages", s.withAuth(s.handleListStatusPages))
	mux.Handle("POST /api/status-pages", s.withAuth(s.handleCreateStatusPage))
	mux.Handle("GET /api/status-pages/{id}", s.withAuth(s.handleGetStatusPage))
	mux.Handle("PATCH /api/status-pages/{id}", s.withAuth(s.handleUpdateStatusPage))
	mux.Handle("DELETE /api/status-pages/{id}", s.withAuth(s.handleDeleteStatusPage))
	mux.Handle("POST /api/status-pages/{id}/monitors", s.withAuth(s.handleAddPageMonitor))
	mux.Handle("DELETE /api/status-pages/{id}/monitors/{monitorId}", s.withAuth(s.handleRemovePageMonitor))

	mux.HandleFunc("GET /api/public/monitors/{slug}", s.handlePublicMonitor)
	mux.HandleFunc("GET /api/public/status/{slug}", s.handlePublicStatusPage)

	return originGuard(s.cfg.AllowedOrigins, mux)
}

func (s *Server) withAuth(next http.HandlerFunc) http.Handler {
	return auth.RequireAuth(s.tokens, next)
}

func (s *Server) secureCookies() bool {
	return s.cfg.Env == "production"
}

type healthResponse struct {
	Status string `json:"status"`
	DB     string `json:"db"`
}

func healthHandler(db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := db.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, healthResponse{Status: "unavailable", DB: "down"})
			return
		}
		writeJSON(w, http.StatusOK, healthResponse{Status: "ok", DB: "up"})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
