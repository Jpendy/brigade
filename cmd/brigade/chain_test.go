package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Jpendy/brigade/internal/httpmw"
)

// TestChainOrder checks the middleware order main applies (ADR-0007): a panicking route becomes a 500, and both
// the panic line and the access log line carry the request ID echoed to the client. The wrong order fails it:
// RequestID inside AccessLog drops the ID from the access line, and Recover outside AccessLog logs no request at all.
func TestChainOrder(t *testing.T) {
	logger, buf := testLogging(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /boom", func(http.ResponseWriter, *http.Request) { panic("boom") })

	rec := httptest.NewRecorder()
	chain(logger, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/boom", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	id := rec.Header().Get(httpmw.HeaderRequestID)
	if id == "" {
		t.Fatal("no request ID in the response")
	}
	byMsg := logLines(t, buf)
	for _, msg := range []string{"panic", "request"} {
		if got := byMsg[msg]["request_id"]; got != id {
			t.Errorf("%q line request_id = %v, want %s", msg, got, id)
		}
	}
	if got := byMsg["request"]["status"]; got != 500.0 {
		t.Errorf("access log status = %v, want 500", got)
	}
}

// TestDefaultLoggerCarriesRequestID checks the logger main sets up (ADR-0007 §3): code that logs through slog's package
// functions, as httpjson and the readiness check do, writes JSON with the request ID. Dropping the request-ID handler
// or slog.SetDefault from setupLogging fails it.
func TestDefaultLoggerCarriesRequestID(t *testing.T) {
	logger, buf := testLogging(t)
	rec := httptest.NewRecorder()
	chain(logger, newMux(fakePinger{err: errors.New("down")})).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	line, ok := logLines(t, buf)["readiness check failed"]
	if !ok {
		t.Fatalf("no readiness line in the log:\n%s", buf)
	}
	if id := rec.Header().Get(httpmw.HeaderRequestID); line["request_id"] != id {
		t.Errorf("readiness line request_id = %v, want %s", line["request_id"], id)
	}
}

// testLogging runs main's setupLogging into a buffer, and restores slog's default logger after the test.
// Tests that call it can't run in parallel: the default logger is global.
func testLogging(t *testing.T) (*slog.Logger, *bytes.Buffer) {
	t.Helper()
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
	var buf bytes.Buffer
	logger, _ := setupLogging(&buf)
	return logger, &buf
}

// logLines decodes each JSON log line in buf, by message.
func logLines(t *testing.T, buf *bytes.Buffer) map[string]map[string]any {
	t.Helper()
	byMsg := map[string]map[string]any{}
	for l := range strings.Lines(buf.String()) {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", l)
		}
		msg, _ := m["msg"].(string)
		byMsg[msg] = m
	}
	return byMsg
}
