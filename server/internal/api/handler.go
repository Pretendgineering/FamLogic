package api

import (
	"context"
	"encoding/json"
	"net/http"
)

// Check is one readiness check: it returns a plain-words problem, or "" when fine.
type Check func(ctx context.Context) string

// Deps is what the handlers need. Version is the server version.
type Deps struct {
	Version string
	Checks  []Check
}

// Handler serves the routes defined in contracts/openapi.yaml, using the
// generated types for every response body.
func Handler(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, Health{Status: HealthStatusOk})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		problems := []string{}
		for _, c := range d.Checks {
			if p := c(r.Context()); p != "" {
				problems = append(problems, p)
			}
		}
		if len(problems) > 0 {
			writeJSON(w, http.StatusServiceUnavailable, NotReady{Status: NotReadyStatusNotReady, Problems: problems})
			return
		}
		writeJSON(w, http.StatusOK, Health{Status: HealthStatusOk})
	})
	mux.HandleFunc("GET /v1/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, Ping{Status: PingStatusOk, Version: d.Version})
	})
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
