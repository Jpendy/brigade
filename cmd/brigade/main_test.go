package main

import (
	"log/slog"
	"strings"
	"testing"
)

// TestRunRejectsBadDatabaseURL checks that a DATABASE_URL pgx can't parse stops startup with a message naming the
// setting, and that pgx's own error, whose password masking is only best effort, isn't passed on. run returns before
// it opens a pool or listens.
func TestRunRejectsBadDatabaseURL(t *testing.T) {
	t.Setenv("AUTH_ISSUER", "http://id.test/realms/x")
	t.Setenv("AUTH_AUDIENCE", "api")
	t.Setenv("AUTH_JWKS_URL", "http://id.test/keys")
	t.Setenv("DATABASE_URL", "postgres://brigade:p@ss-secret@db:notaport/brigade")
	err := run(slog.New(slog.DiscardHandler), new(slog.LevelVar))
	if err == nil {
		t.Fatal("want an error, got nil")
	}
	if msg := err.Error(); !strings.Contains(msg, "DATABASE_URL") || strings.Contains(msg, "secret") {
		t.Errorf("error = %q, want one that names DATABASE_URL and holds no part of the URL", msg)
	}
}
