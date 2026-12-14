package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fakePinger stands in for the database in unit tests. The real database is covered
// by the integration test.
type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

func TestHealth(t *testing.T) {
	tests := []struct {
		name     string
		db       pinger
		method   string
		path     string
		wantCode int
		wantBody string
	}{
		{name: "livez ok", db: fakePinger{}, method: http.MethodGet, path: "/livez", wantCode: http.StatusOK, wantBody: `{"status":"ok"}` + "\n"},
		{name: "livez ok while database is down", db: fakePinger{err: errors.New("down")}, method: http.MethodGet, path: "/livez", wantCode: http.StatusOK, wantBody: `{"status":"ok"}` + "\n"},
		{name: "readyz ok", db: fakePinger{}, method: http.MethodGet, path: "/readyz", wantCode: http.StatusOK, wantBody: `{"status":"ok"}` + "\n"},
		{name: "readyz unavailable when database is down", db: fakePinger{err: errors.New("down")}, method: http.MethodGet, path: "/readyz", wantCode: http.StatusServiceUnavailable, wantBody: `{"status":"unavailable"}` + "\n"},
		{name: "POST is not allowed", db: fakePinger{}, method: http.MethodPost, path: "/livez", wantCode: http.StatusMethodNotAllowed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newMux(tt.db).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))

			if rec.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantCode)
			}
			if tt.wantBody == "" {
				return
			}
			if got := rec.Body.String(); got != tt.wantBody {
				t.Errorf("body = %q, want %q", got, tt.wantBody)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
		})
	}
}
