// Package testdb starts a throwaway Postgres for integration tests, with every migration applied
// (ADR-0001: integration tests use real infrastructure, not mocks).
// It needs Docker and the atlas binary; `task test` provides both, and POSTGRES_IMAGE.
package testdb

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// Start runs Postgres in a container, applies the migrations and returns a pool connected to it.
// The container and pool are cleaned up when the test ends.
func Start(t *testing.T) *pgxpool.Pool {
	t.Helper()
	image := os.Getenv("POSTGRES_IMAGE")
	if image == "" {
		t.Fatal("POSTGRES_IMAGE is not set: run the tests with `task test`")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	ctr, err := postgres.Run(ctx, image, postgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, ctr)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	url, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}

	out, err := exec.CommandContext(ctx, "atlas", "migrate", "apply", //nolint:gosec // fixed binary; the URL comes from the test container, not user input
		"--dir", "file://"+filepath.ToSlash(filepath.Join(RepoRoot(t), "migrations")), "--url", url).CombinedOutput()
	if err != nil {
		t.Fatalf("atlas migrate apply: %v\n%s", err, out)
	}

	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// RepoRoot returns the module root (the folder holding go.mod), so paths don't depend on
// how deep the calling test package sits.
func RepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the test's folder")
		}
		dir = parent
	}
}

// Seed loads seed/dev.sql, the demo data local dev uses. Loading the real file in tests also
// proves it still matches the schema.
func Seed(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	sql, err := os.ReadFile(filepath.Join(RepoRoot(t), "seed", "dev.sql"))
	if err != nil {
		t.Fatal(err)
	}
	// No arguments, so pgx uses the simple protocol, which runs a multi-statement script.
	if _, err := pool.Exec(context.Background(), string(sql)); err != nil {
		t.Fatalf("load seed: %v", err)
	}
}
