# ADR-0007: Cross-cutting HTTP concerns in middleware, typed config, and structured logs

- **Status:** Accepted. Amended by ADR-0011
- **Date:** 2026-12-17
- **Deciders:** Jake (owner), with Claude

## Context

The core service had no request IDs, logged plain text, and read its settings with `os.Getenv` scattered through `main`. Each next ticket makes that worse: auth (#22) is middleware and brings keys and token lifetimes, Connect (#25) changes the transport, and phase 1 adds OpenTelemetry traces. While the service is small, the foundations they build on go in once, with guardrails, instead of being retrofitted handler by handler. #24 has the design note.

## Decision

### 1. Cross-cutting HTTP concerns live in middleware, applied once in `main`
A concern every request needs (request IDs, access logs, panic recovery, and later auth, tracing and rate limits) is middleware in `internal/httpmw`, not code in each handler. `main` wraps the whole mux in one chain, so a new route can't miss it. The order, outermost first:
1. **Request ID.** Taken from the `X-Request-ID` header if it is 1 to 128 characters of `A-Z a-z 0-9 . _ -`, otherwise generated as a UUIDv7. It is echoed in the response header and put in the request's context. It goes first so every later log line carries it.
2. **Access log.** One line per request: method, route (the mux's pattern, such as `GET /orders/{id}`, not the raw path), status, duration and request ID. It sits outside recovery so the 500 from a panic is logged.
3. **Recovery.** A panic becomes a 500 with a generic body, and its value and stack are logged. `http.ErrAbortHandler` is re-raised, because net/http uses it to abort a response on purpose.

Connect handlers (#25) are plain `http.Handler`s on the mux, so the chain wraps them unchanged. OpenTelemetry's `otelhttp` goes outermost in phase 1.

### 2. Config is read once, typed and checked, by `internal/config`
`config.Load` reads the environment into one struct at startup and returns one error naming every missing or invalid setting, and `main` stops if it fails. No other service code reads the environment. The standard library is enough for a handful of settings; a config library is reconsidered when there are many, or other sources than the environment.

### 3. Logs are structured, and carry the request's context
- `slog` with its JSON handler on stdout, wrapped by `httpmw.NewLogHandler`, which adds `request_id` from the context to every record. Phase 1 adds `trace_id` and `span_id` the same way, under the OpenTelemetry names.
- A log call where a context is in scope uses the `Context` variant (`InfoContext`, `ErrorContext`), since that context is the only way the request ID reaches the line. Shared helpers that log during a request take the request (`httpjson.Write(w, r, ...)`).
- No `log` package or `fmt.Print*` outside `main` and the dev tools.
- No `context.Background()` or `context.TODO()` outside `main`, the dev tools and test code: a fresh context drops the request's deadline, cancellation and, later, its trace and caller.

### 4. Guardrails
Each rule above is an off-the-shelf linter where one can express it (ADR-0006 §1), with a committed self-test (ADR-0005 §3):
- forbidigo bans `context.Background`/`TODO`, `os.Getenv`/`LookupEnv`/`Environ` and `log.*`/`fmt.Print*`, each with its own exclusion matched on its message, so allowing one ban in a folder doesn't switch off the others there.
- sloglint, with `context: scope`, flags a log call without the context wherever one is in scope, a handler's `r` included.
- Like the other repo-wide bans, sloglint can't be switched off with a `//nolint` comment (archtest's `TestNoSuppressedBans`, ADR-0006 §3).
- A lint fixture under `cmd/` fails if an exclusion that covers `cmd/` is widened to lift the other bans there.
- A test in `cmd/brigade` fails if the chain's order changes, and the integration test fails if a route answers without a request ID.

## Options considered
- **A config library** (envconfig, koanf). Rejected for now: four settings, hand-written messages read better, and it is one less dependency before the supply-chain checks (#26).
- **A logger passed in the context** instead of a handler that reads the request ID from it. Rejected: every function would fetch its logger first, and the handler gives the same result with plain `slog` calls.
- **Requiring the `Context` variant on every slog call** (sloglint `context: all`). Rejected: code with no context, such as `main`'s last error line, would have to invent one; `scope` catches every handler.
- **Dropping the log line in `httpjson.Write`** instead of giving it the request. Rejected: an encode failure is rare but then has no request ID to trace it by.
- **Recording these rules in ADR-0003.** Not possible: an accepted ADR's body doesn't change (ADR-0004 §1), and these rules are new, not changes to ADR-0003's.

## Consequences

**Positive**
- Every request has an ID that the client sees and every log line written for it carries, so one failed request is found in the logs by its ID.
- Auth, tracing and rate limits each become one more link in an existing chain.
- A bad deploy config fails at startup, naming each bad setting, not at the first request that needs it.

**Negative**
- Logs written where no context is in scope have no request ID, and sloglint can't see that. Review catches a helper that should take one.
- Health probes write an access log line each time they're called. If that gets noisy, the fix is a filter in the access log, not a second chain.
