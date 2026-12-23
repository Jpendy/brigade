// Command brigade is the core service: orders, menus and the marketplace ledger.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/Jpendy/brigade/internal/auth"
	"github.com/Jpendy/brigade/internal/catalog"
	"github.com/Jpendy/brigade/internal/catalog/cataloghttp"
	"github.com/Jpendy/brigade/internal/config"
	"github.com/Jpendy/brigade/internal/httpmw"
	"github.com/Jpendy/brigade/internal/orders"
	"github.com/Jpendy/brigade/internal/orders/ordershttp"
)

func main() {
	logger, level := setupLogging(os.Stdout)
	if err := run(logger, level); err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// setupLogging makes JSON logs with the request ID the default from the first line on (ADR-0007 §3): code that logs
// through slog's package functions, such as httpjson, gets them too. The level comes from config, which can fail, so it
// starts at info and run sets it once config loads.
func setupLogging(output io.Writer) (*slog.Logger, *slog.LevelVar) {
	level := new(slog.LevelVar)
	logger := slog.New(httpmw.NewLogHandler(slog.NewJSONHandler(output, &slog.HandlerOptions{Level: level})))
	slog.SetDefault(logger)
	return logger, level
}

func run(logger *slog.Logger, level *slog.LevelVar) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}
	level.Set(cfg.LogLevel)
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		// Not wrapped: pgx only tries to hide the password in its parse errors, and some malformed URLs leak part of it.
		return errors.New("invalid config: DATABASE_URL is not a valid Postgres connection string")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// The pool connects lazily: the service starts even if Postgres is down,
	// and /readyz reports it until Postgres answers.
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	verifier := auth.NewVerifier(ctx, cfg.AuthIssuer, cfg.AuthAudience, cfg.AuthJWKSURL)
	handler, err := newHandler(logger, pool, verifier)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Handler:           handler,
		Protocols:         serverProtocols(),
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError), // net/http's own errors, as JSON too
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.InfoContext(ctx, "listening", "addr", srv.Addr)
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

// newHandler is the service's full HTTP surface: the health checks plus each domain's routes, behind the middleware.
// main only wires: it builds each domain's service and passes it to its transport's Register (ADR-0003, ADR-0006).
//
// Domains register on api, which sits behind auth, so a new one can't miss it. Only the health checks are outside. It
// fails if an API method has no auth decision (ADR-0011).
func newHandler(logger *slog.Logger, pool *pgxpool.Pool, verifier *auth.Verifier) (http.Handler, error) {
	// The generated code of every domain imported here is in the global registry.
	policy, err := httpmw.NewAccessPolicy(protoregistry.GlobalFiles)
	if err != nil {
		return nil, err
	}
	api := http.NewServeMux()
	catalogService := catalog.New(pool)
	cataloghttp.Register(api, catalogService)
	ordershttp.Register(api, orders.New(pool, catalogService))

	mux := newMux(pool)
	mux.Handle("/", httpmw.Auth(policy, verifier, api))
	return chain(logger, mux), nil
}

// serverProtocols is HTTP/1.1, for curl and the health probes, plus HTTP/2 without TLS (h2c), which gRPC needs
// (ADR-0008). The service doesn't serve TLS itself; the gateway in front of it will (roadmap tooling order).
func serverProtocols() *http.Protocols {
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	return protocols
}

// chain wraps handler in the middleware every route runs through, outermost first (ADR-0007):
//   - RequestID first, so every log line after it, the access log's included, carries the request ID;
//   - AccessLog outside Recover, so it logs the 500 a panic turns into;
//   - Recover innermost, around the routes.
//
// Connect handlers are plain http.Handlers on the mux, so the chain wraps them unchanged (ADR-0008). OpenTelemetry's
// otelhttp (phase 1) goes outermost.
func chain(logger *slog.Logger, handler http.Handler) http.Handler {
	return httpmw.RequestID(httpmw.AccessLog(logger, httpmw.Recover(logger, handler)))
}

// newMux holds the health checks. It takes a pinger so the unit test can fake the database.
func newMux(db pinger) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", handleLivez)
	mux.HandleFunc("GET /readyz", handleReadyz(db))
	return mux
}
