// Package connecterr holds what every domain's Connect transport does with an error it didn't expect (ADR-0008).
package connecterr

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"
)

// Internal logs err with the request's context, which carries the request ID (ADR-0007), and returns a bare
// "internal error". connect-go sends a plain error's text to the client, and that text can carry database details,
// so each transport's error mapping ends in this.
func Internal(ctx context.Context, err error) error {
	slog.ErrorContext(ctx, "request failed", "err", err)
	return connect.NewError(connect.CodeInternal, errors.New("internal error"))
}
