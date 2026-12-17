// Package httpjson writes JSON responses the same way for every domain.
package httpjson

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// Write sends v as JSON with the given status code. It takes r so a failure is logged with the request's context,
// which carries the request ID (ADR-0007).
func Write(w http.ResponseWriter, r *http.Request, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.ErrorContext(r.Context(), "write response", "err", err)
	}
}

// Error sends {"error": msg} with the given status code.
func Error(w http.ResponseWriter, r *http.Request, code int, msg string) {
	Write(w, r, code, map[string]string{"error": msg})
}

// ServerError logs err and sends a 500. The cause goes to the log, not the response.
func ServerError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	Error(w, r, http.StatusInternalServerError, "internal error")
}
