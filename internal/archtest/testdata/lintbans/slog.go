// Logs without the request's context inside a handler, which drops the request ID: sloglint flags it (ADR-0007).
package lintbans

import (
	"log/slog"
	"net/http"
)

func Handle(_ http.ResponseWriter, r *http.Request) {
	slog.Info("no request ID", "path", r.URL.Path)
}
