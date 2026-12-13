package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Jpendy/brigade/internal/testdb"
)

// TestServiceAgainstPostgres runs the wired router against a real, migrated Postgres:
// readiness passes, and each domain's routes are registered.
func TestServiceAgainstPostgres(t *testing.T) {
	pool := testdb.Start(t)
	mux := newRouter(pool)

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
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if rec.Code != tt.want {
			t.Errorf("GET %s status = %d, want %d; body %s", tt.path, rec.Code, tt.want, rec.Body)
		}
	}
}
