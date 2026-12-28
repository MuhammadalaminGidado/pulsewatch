package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// Pinger is the dependency the health endpoint needs from the database.
type Pinger interface {
	Ping(ctx context.Context) error
}

// NewRouter builds the API router.
func NewRouter(db Pinger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthHandler(db))
	return mux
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
