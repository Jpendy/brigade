package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Jpendy/brigade/internal/testdb"
)

// TestServiceAgainstPostgres runs the wired handler against a real, migrated Postgres:
// readiness passes, each domain's routes are registered, and every response goes through the middleware.
func TestServiceAgainstPostgres(t *testing.T) {
	pool := testdb.Start(t)
	h := newHandler(slog.New(slog.DiscardHandler), pool)

	tests := []struct {
		path string
		want int
	}{
		{"/readyz", http.StatusOK},
		{"/restaurants", http.StatusOK},
		{"/restaurants/not-a-uuid/menu", http.StatusBadRequest}, // 400 comes from the catalog; an unregistered route would be 404
		{"/orders/not-a-uuid", http.StatusBadRequest},           // same, from orders
	}
	for _, tt := range tests {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if rec.Code != tt.want {
			t.Errorf("GET %s status = %d, want %d; body %s", tt.path, rec.Code, tt.want, rec.Body)
		}
		if rec.Header().Get("X-Request-ID") == "" {
			t.Errorf("GET %s has no X-Request-ID header: the middleware chain isn't applied", tt.path)
		}
	}
}
