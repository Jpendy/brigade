package connecterr_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/Jpendy/brigade/internal/connecterr"
)

// TestInternalLogsTheCauseAndHidesIt checks both halves of Internal: the cause reaches the log, and the client gets
// only a bare "internal error". Tests that swap slog's default logger can't run in parallel.
func TestInternalLogsTheCauseAndHidesIt(t *testing.T) {
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))

	err := connecterr.Internal(context.Background(), errors.New(`relation "catalog.restaurants" does not exist`))

	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != connect.CodeInternal || ce.Message() != "internal error" {
		t.Errorf("err = %v, want Internal with the bare message", err)
	}
	if log := buf.String(); !strings.Contains(log, `"msg":"request failed"`) || !strings.Contains(log, "catalog.restaurants") {
		t.Errorf("log = %q, want a request failed line with the cause", log)
	}
}
