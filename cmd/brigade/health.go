package main

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/Jpendy/brigade/internal/httpjson"
)

// readyTimeout bounds the database ping, so a hung database fails the readiness check quickly
// instead of holding the probe open.
const readyTimeout = 2 * time.Second

// pinger is what the readiness check needs from the database. *pgxpool.Pool satisfies it.
type pinger interface {
	Ping(ctx context.Context) error
}

// handleLivez reports that the process is up. It checks no dependencies on purpose:
// a failing liveness check restarts the pod, and a database outage shouldn't restart every pod.
func handleLivez(w http.ResponseWriter, r *http.Request) {
	httpjson.Write(w, r, http.StatusOK, map[string]string{"status": "ok"})
}

// handleReadyz reports whether the service can do its job: here, whether Postgres answers.
// A failing readiness check takes the pod out of the load balancer until it recovers.
func handleReadyz(db pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			// The cause goes to the log, not the response: probes only need the status.
			slog.WarnContext(r.Context(), "readiness check failed", "err", err)
			httpjson.Write(w, r, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		httpjson.Write(w, r, http.StatusOK, map[string]string{"status": "ok"})
	}
}
