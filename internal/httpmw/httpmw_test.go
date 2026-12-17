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
	for l := range strings.Lines(buf.String()) {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", l)
		}
		out = append(out, m)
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
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var inCtx string
			h := RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				inCtx = RequestIDFrom(r.Context())
			}))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.incoming != "" {
				req.Header.Set(HeaderRequestID, tt.incoming)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			got := rec.Header().Get(HeaderRequestID)
			if got != inCtx {
				t.Errorf("response header %q != context %q", got, inCtx)
			}
			if tt.keep {
				if got != tt.incoming {
					t.Errorf("request ID = %q, want the incoming %q", got, tt.incoming)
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
	h := RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		logger.InfoContext(r.Context(), "inside")
		logger.With("k", "v").WithGroup("g").InfoContext(r.Context(), "derived logger")
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(HeaderRequestID, "abc")
	h.ServeHTTP(httptest.NewRecorder(), req)
	logger.InfoContext(t.Context(), "outside a request")

	ls := lines(t, buf)
	if len(ls) != 3 {
		t.Fatalf("got %d log lines, want 3", len(ls))
	}
	for _, l := range ls[:2] {
		// A record's own attrs go into the open group, so the derived logger nests it under "g".
		id := l["request_id"]
		if g, ok := l["g"].(map[string]any); ok {
			id = g["request_id"]
		}
		if id != "abc" {
			t.Errorf("line %v: request_id = %v, want abc", l, id)
		}
	}
	if _, ok := ls[2]["request_id"]; ok {
		t.Errorf("line outside a request has a request_id: %v", ls[2])
	}
}

func TestAccessLog(t *testing.T) {
	t.Parallel()
	logger, buf := newLogger()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /things/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})
	h := RequestID(AccessLog(logger, mux))

	req := httptest.NewRequest(http.MethodPost, "/things/42", nil)
	req.Header.Set(HeaderRequestID, "abc")
	h.ServeHTTP(httptest.NewRecorder(), req)
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/nowhere", nil))

	ls := lines(t, buf)
	if len(ls) != 2 {
		t.Fatalf("got %d log lines, want 2", len(ls))
	}
	l := ls[0]
	want := map[string]any{"msg": "request", "method": "POST", "route": "POST /things/{id}", "status": 201.0, "request_id": "abc"}
	for k, v := range want {
		if l[k] != v {
			t.Errorf("%s = %v, want %v", k, l[k], v)
		}
	}
	if d, ok := l["duration_ms"].(float64); !ok || d < 0 {
		t.Errorf("duration_ms = %v, want a number of milliseconds", l["duration_ms"])
	}
	if ls[1]["status"] != 404.0 || ls[1]["route"] != "" {
		t.Errorf("unmatched route: status %v route %q, want 404 and an empty route", ls[1]["status"], ls[1]["route"])
	}
}

func TestRecover(t *testing.T) {
	t.Parallel()
	logger, buf := newLogger()
	h := RequestID(Recover(logger, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(HeaderRequestID, "abc")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if body := rec.Body.String(); body != `{"error":"internal error"}`+"\n" {
		t.Errorf("body = %q: the panic's value must not reach the client", body)
	}
	ls := lines(t, buf)
	if len(ls) != 1 {
		t.Fatalf("got %d log lines, want 1", len(ls))
	}
	l := ls[0]
	if l["level"] != "ERROR" || l["panic"] != "boom" || l["request_id"] != "abc" {
		t.Errorf("panic line = %v, want level ERROR, panic boom, request_id abc", l)
	}
	if s, _ := l["stack"].(string); !strings.Contains(s, "httpmw.TestRecover") {
		t.Errorf("stack doesn't name the panicking function: %q", s)
	}
}

// TestRecoverReraisesAbort checks that http.ErrAbortHandler passes through: net/http uses it to abort a response on
// purpose, and handles the panic itself without logging a stack.
func TestRecoverReraisesAbort(t *testing.T) {
	t.Parallel()
	logger, buf := newLogger()
	h := Recover(logger, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	defer func() {
		v := recover()
		if err, ok := v.(error); !ok || !errors.Is(err, http.ErrAbortHandler) {
			t.Errorf("recovered %v, want http.ErrAbortHandler re-raised", v)
		}
		if buf.Len() != 0 {
			t.Errorf("logged %q, want nothing", buf)
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}
