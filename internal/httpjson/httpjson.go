// Package httpjson writes plain JSON responses: the health checks' and the recovery middleware's. The domains' API
// goes through Connect (ADR-0008).
package httpjson

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// Write sends body as JSON with the given status code. It takes r so a failure is logged with the request's context,
// which carries the request ID (ADR-0007).
func Write(w http.ResponseWriter, r *http.Request, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.ErrorContext(r.Context(), "write response", "err", err)
	}
}

// Error sends {"error": msg} with the given status code.
func Error(w http.ResponseWriter, r *http.Request, code int, msg string) {
	Write(w, r, code, map[string]string{"error": msg})
}
