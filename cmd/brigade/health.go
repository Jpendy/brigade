package main

import "net/http"

// handleHealthz reports that the process is up. It checks no dependencies;
// a readiness check (/readyz) arrives with Postgres.
func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
