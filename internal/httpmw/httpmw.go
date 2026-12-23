// Package httpmw holds the HTTP middleware every route runs through, and the log handler that puts the request ID on
// every log line (ADR-0007). Cross-cutting HTTP concerns live here, not in handlers. main applies the chain once.
package httpmw

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"time"

	"github.com/google/uuid"

	"github.com/Jpendy/brigade/internal/httpjson"
)

// HeaderRequestID is the header a request ID arrives in and is echoed back in.
const HeaderRequestID = "X-Request-ID"

// requestIDKey is the context key for the request ID.
type requestIDKey struct{}

// validRequestID is what an incoming request ID may look like. The header comes from outside, and the ID is copied
// into every log line, so anything longer or with other characters is replaced, not trusted.
var validRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// RequestID takes the request ID from the X-Request-ID header, or generates one, echoes it in the response header and
// puts it in the request's context, where NewLogHandler finds it. It goes outermost, so every later line carries it.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(HeaderRequestID)
		if !validRequestID.MatchString(id) {
			// A UUIDv7 starts with a timestamp, so IDs sort roughly by time. crypto/rand can't fail since Go 1.24.
			id = uuid.Must(uuid.NewV7()).String()
		}
		w.Header().Set(HeaderRequestID, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

// RequestIDFrom returns the request ID in ctx, or "" outside a request.
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// AccessLog writes one line per request: method, route, status, duration and, through the log handler, the request
// ID. It sits outside Recover, so a panic's 500 is logged too.
func AccessLog(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		// r.Pattern is the route the mux matched, such as "GET /readyz", or the API method, which Auth sets
		// ("/brigade.orders.v1.OrderService/GetOrder"): few distinct values, unlike the path, so metrics can group by
		// it later. ServeMux sets it on this same request. "/" when no route or method matched.
		log.InfoContext(r.Context(), "request",
			"method", r.Method,
			"route", r.Pattern,
			"status", recorder.status,
			"duration_ms", float64(time.Since(start).Microseconds())/1000,
		)
	})
}

// statusWriter records the status code a handler sends.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the underlying writer (flush, deadlines).
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Recover turns a panic in a handler into a 500 and logs it with its stack, so one bad request doesn't take the
// process down. http.ErrAbortHandler is re-raised: it's net/http's signal to abort the response, not a bug.
func Recover(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			if recovered == http.ErrAbortHandler { //nolint:errorlint // recover returns the value itself; nothing wraps it
				panic(recovered)
			}
			log.ErrorContext(r.Context(), "panic", "panic", recovered, "stack", string(debug.Stack()))
			httpjson.Error(w, r, http.StatusInternalServerError, "internal error")
		}()
		next.ServeHTTP(w, r)
	})
}

// NewLogHandler wraps handler so every record logged with a request's context carries its request ID. Phase 1's
// OpenTelemetry trace_id and span_id are added the same way.
func NewLogHandler(handler slog.Handler) slog.Handler {
	return logHandler{handler}
}

type logHandler struct {
	slog.Handler
}

func (h logHandler) Handle(ctx context.Context, rec slog.Record) error {
	if id := RequestIDFrom(ctx); id != "" {
		rec.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, rec)
}

func (h logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return logHandler{h.Handler.WithAttrs(attrs)}
}

func (h logHandler) WithGroup(name string) slog.Handler {
	return logHandler{h.Handler.WithGroup(name)}
}
