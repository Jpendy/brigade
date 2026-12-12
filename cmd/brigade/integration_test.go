package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// TestReadyzAgainstPostgres runs the service against a real Postgres in a throwaway container,
// with every migration applied (ADR-0001: integration tests use real infrastructure, not mocks).
// It needs Docker and the atlas binary; `task test` provides both versions.
func TestReadyzAgainstPostgres(t *testing.T) {
	image := os.Getenv("POSTGRES_IMAGE")
	if image == "" {
		t.Fatal("POSTGRES_IMAGE is not set: run the tests with `task test`")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	ctr, err := postgres.Run(ctx, image,
		postgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, ctr)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	dbURL, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}

	out, err := exec.CommandContext(ctx, "atlas", "migrate", "apply", //nolint:gosec // fixed binary; the URL comes from the test container, not user input
		"--dir", "file://../../migrations", "--url", dbURL).CombinedOutput()
	if err != nil {
		t.Fatalf("atlas migrate apply: %v\n%s", err, out)
	}

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	rec := httptest.NewRecorder()
	newMux(pool).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/readyz status = %d, want %d; body %s", rec.Code, http.StatusOK, rec.Body)
	}
}
