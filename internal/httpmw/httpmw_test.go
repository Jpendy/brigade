package httpmw

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// newLogger returns a logger built as main builds it, writing JSON lines into a buffer the test reads.
func newLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(NewLogHandler(slog.NewJSONHandler(&buf, nil))), &buf
}

// lines decodes each JSON log line in buf.
func lines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range strings.Lines(buf.String()) {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line is not JSON: %q", line)
		}
		out = append(out, record)
	}
	return out
}

func TestRequestID(t *testing.T) {
	tests := []struct {
		name     string
		incoming string
		keep     bool
	}{
		{name: "valid incoming ID is kept", incoming: "req-123_abc.4", keep: true},
		{name: "128 characters is kept", incoming: strings.Repeat("a", 128), keep: true},
		{name: "missing ID is generated", incoming: ""},
		{name: "too long is replaced", incoming: strings.Repeat("a", 129)},
		{name: "spaces are replaced", incoming: "a b"},
		{name: "a forged log field is replaced", incoming: `x","level":"ERROR`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var inCtx string
			handler := RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				inCtx = RequestIDFrom(r.Context())
			}))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if testCase.incoming != "" {
				req.Header.Set(HeaderRequestID, testCase.incoming)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			got := rec.Header().Get(HeaderRequestID)
			if got != inCtx {
				t.Errorf("response header %q != context %q", got, inCtx)
			}
			if testCase.keep {
				if got != testCase.incoming {
					t.Errorf("request ID = %q, want the incoming %q", got, testCase.incoming)
				}
				return
			}
			if id, err := uuid.Parse(got); err != nil || id.Version() != 7 {
				t.Errorf("request ID = %q, want a generated UUIDv7", got)
			}
		})
	}
}

func TestLogHandlerAddsRequestID(t *testing.T) {
	t.Parallel()
	logger, buf := newLogger()
	handler := RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		logger.InfoContext(r.Context(), "inside")
		logger.With("k", "v").WithGroup("g").InfoContext(r.Context(), "derived logger")
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(HeaderRequestID, "abc")
	handler.ServeHTTP(httptest.NewRecorder(), req)
	logger.InfoContext(t.Context(), "outside a request")

	records := lines(t, buf)
	if len(records) != 3 {
		t.Fatalf("got %d log lines, want 3", len(records))
	}
	for _, record := range records[:2] {
		// A record's own attrs go into the open group, so the derived logger nests it under "g".
		id := record["request_id"]
		if group, ok := record["g"].(map[string]any); ok {
			id = group["request_id"]
		}
		if id != "abc" {
			t.Errorf("line %v: request_id = %v, want abc", record, id)
		}
	}
	if _, ok := records[2]["request_id"]; ok {
		t.Errorf("line outside a request has a request_id: %v", records[2])
	}
}

func TestAccessLog(t *testing.T) {
	t.Parallel()
	logger, buf := newLogger()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /things/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})
	handler := RequestID(AccessLog(logger, mux))

	req := httptest.NewRequest(http.MethodPost, "/things/42", nil)
	req.Header.Set(HeaderRequestID, "abc")
	handler.ServeHTTP(httptest.NewRecorder(), req)
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/nowhere", nil))

	records := lines(t, buf)
	if len(records) != 2 {
		t.Fatalf("got %d log lines, want 2", len(records))
	}
	record := records[0]
	want := map[string]any{"msg": "request", "method": "POST", "route": "POST /things/{id}", "status": 201.0, "request_id": "abc"}
	for key, value := range want {
		if record[key] != value {
			t.Errorf("%s = %v, want %v", key, record[key], value)
		}
	}
	if duration, ok := record["duration_ms"].(float64); !ok || duration < 0 {
		t.Errorf("duration_ms = %v, want a number of milliseconds", record["duration_ms"])
	}
	if records[1]["status"] != 404.0 || records[1]["route"] != "" {
		t.Errorf("unmatched route: status %v route %q, want 404 and an empty route", records[1]["status"], records[1]["route"])
	}
}

func TestRecover(t *testing.T) {
	t.Parallel()
	logger, buf := newLogger()
	handler := RequestID(Recover(logger, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(HeaderRequestID, "abc")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if body := rec.Body.String(); body != `{"error":"internal error"}`+"\n" {
		t.Errorf("body = %q: the panic's value must not reach the client", body)
	}
	records := lines(t, buf)
	if len(records) != 1 {
		t.Fatalf("got %d log lines, want 1", len(records))
	}
	record := records[0]
	if record["level"] != "ERROR" || record["panic"] != "boom" || record["request_id"] != "abc" {
		t.Errorf("panic line = %v, want level ERROR, panic boom, request_id abc", record)
	}
	if stack, _ := record["stack"].(string); !strings.Contains(stack, "httpmw.TestRecover") {
		t.Errorf("stack doesn't name the panicking function: %q", stack)
	}
}

// TestRecoverReraisesAbort checks that http.ErrAbortHandler passes through: net/http uses it to abort a response on
// purpose, and handles the panic itself without logging a stack.
func TestRecoverReraisesAbort(t *testing.T) {
	t.Parallel()
	logger, buf := newLogger()
	handler := Recover(logger, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	defer func() {
		recovered := recover()
		if err, ok := recovered.(error); !ok || !errors.Is(err, http.ErrAbortHandler) {
			t.Errorf("recovered %v, want http.ErrAbortHandler re-raised", recovered)
		}
		if buf.Len() != 0 {
			t.Errorf("logged %q, want nothing", buf)
		}
	}()
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}
