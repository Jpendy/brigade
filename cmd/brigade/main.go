// Command brigade is the core service: orders, menus and the marketplace ledger.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Jpendy/brigade/internal/catalog"
	"github.com/Jpendy/brigade/internal/catalog/cataloghttp"
	"github.com/Jpendy/brigade/internal/orders"
	"github.com/Jpendy/brigade/internal/orders/ordershttp"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	// HOST is empty in Kubernetes, so the server listens on every interface.
	// Local dev sets 127.0.0.1 (task run): localhost-only, so Windows Firewall doesn't prompt.
	host := os.Getenv("HOST")

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is not set")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// The pool connects lazily: the service starts even if Postgres is down,
	// and /readyz reports it until Postgres answers.
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	srv := &http.Server{
		Addr:              net.JoinHostPort(host, port),
		Handler:           newRouter(pool),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", srv.Addr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// newRouter is the service's full HTTP surface: the health checks plus each domain's routes.
// main only wires: it builds each domain's service and passes it to its transport's Register (ADR-0003, ADR-0006).
func newRouter(pool *pgxpool.Pool) *http.ServeMux {
	mux := newMux(pool)
	cat := catalog.New(pool)
	cataloghttp.Register(mux, cat)
	ordershttp.Register(mux, orders.New(pool, cat))
	return mux
}

// newMux holds the health checks. It takes a pinger so the unit test can fake the database.
func newMux(db pinger) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", handleLivez)
	mux.HandleFunc("GET /readyz", handleReadyz(db))
	return mux
}
