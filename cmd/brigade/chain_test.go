package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/Jpendy/brigade/internal/auth"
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

// noLoginMethods is every API method anyone may call without logging in. Adding one here is a security decision, so this
// file is on the guardrail flag's list (ADR-0011).
func noLoginMethods() []string {
	return []string{
		"/brigade.catalog.v1.CatalogService/GetMenu",
		"/brigade.catalog.v1.CatalogService/ListRestaurants",
	}
}

// TestMethodAccess calls every API method without a token, through the handler main serves (ADR-0011). It fails if a
// method has no auth decision, needs no login without being listed above, or is registered where auth doesn't cover it.
// It needs no database: a refused call never reaches one, and the others may fail any other way than 401.
// task lint runs it by name.
func TestMethodAccess(t *testing.T) {
	logger, buf := testLogging(t)
	pool, err := pgxpool.New(t.Context(), "postgres://nobody@127.0.0.1:1/none?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	handler, err := newHandler(logger, pool, auth.NewVerifier(t.Context(), "http://id.test", "api", "http://127.0.0.1:1"))
	if err != nil {
		t.Fatal(err)
	}

	var total int
	var open []string
	protoregistry.GlobalFiles.RangeFiles(func(fileDescriptor protoreflect.FileDescriptor) bool {
		if !strings.HasPrefix(string(fileDescriptor.Package()), "brigade.") {
			return true
		}
		for i := range fileDescriptor.Services().Len() {
			service := fileDescriptor.Services().Get(i)
			for j := range service.Methods().Len() {
				total++
				path := "/" + string(service.FullName()) + "/" + string(service.Methods().Get(j).Name())
				buf.Reset()
				req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)
				if rec.Code != http.StatusUnauthorized {
					open = append(open, path)
				}
				// The access log names the method, whether or not the call was let in.
				if got := logLines(t, buf)["request"]["route"]; got != path {
					t.Errorf("access log route = %v, want %s", got, path)
				}
			}
		}
		return true
	})
	slices.Sort(open)
	if want := noLoginMethods(); !slices.Equal(open, want) {
		t.Errorf("methods that answer without a token:\n%q\nwant:\n%q", open, want)
	}
	if total <= len(open) {
		t.Errorf("%d methods, %d of them open: found no method that needs a login", total, len(open))
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/brigade.orders.v1.OrderService/Nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown method: status = %d, want 404", rec.Code)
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
	for line := range strings.Lines(buf.String()) {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line is not JSON: %q", line)
		}
		msg, _ := record["msg"].(string)
		byMsg[msg] = record
	}
	return byMsg
}
