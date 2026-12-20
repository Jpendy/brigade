# ADR-0008: The core's API contract is protobuf, served with Connect

- **Status:** Accepted. Amended by ADR-0011
- **Date:** 2026-12-17
- **Deciders:** Jake (owner), with Claude

## Context

The core's API was hand-written JSON over REST routes, with no contract anyone could check: a renamed field or a changed status code broke clients silently. Three kinds of caller are coming. The TypeScript BFF (phase 5) and the Go outposts (phase 4) call the core from inside the cluster, and curl and tests call it by hand. Auth (#22) is next, and it wraps whatever the transport is, so the transport is settled first. #25 has the design note, reviewed by a fresh agent before it was agreed.

## Decision

### 1. The API is defined once, in `.proto` files, and served with Connect
- `proto/` holds the API, one versioned package per domain (`brigade.catalog.v1`, `brigade.orders.v1`). A change that breaks a client means a new version (`v2`) served beside the old one, never an edit to `v1`.
- Each domain's transport (`<d>http`, ADR-0006 §2) is a Connect handler (`connect-go`). Connect handlers are plain `http.Handler`s: `Register` mounts one on the mux, and ADR-0007's middleware chain wraps it unchanged. One handler serves three protocols: gRPC (for the BFF and outposts), gRPC-Web, and Connect's own protocol, which is JSON over HTTP POST (for curl and tests).
- The server speaks HTTP/1.1 and HTTP/2 without TLS (h2c), because gRPC needs HTTP/2. The service doesn't serve TLS itself; the gateway in front of it will.
- URLs are method-style: `POST /brigade.orders.v1.OrderService/PlaceOrder`. That is fine for an internal API: callers use generated clients, not hand-built URLs. Read-only methods are marked `idempotency_level = NO_SIDE_EFFECTS`, so Connect clients may call them with HTTP GET, which caches can store.
- The BFF calls the core through clients generated with Connect-ES, whatever API style the BFF offers its own clients (still open, see `CLAUDE.md`).
- The health checks (`/livez`, `/readyz`) stay plain HTTP for Kubernetes probes. The gRPC health protocol waits until an outpost or a mesh needs it.

### 2. Proto style
- buf's `STANDARD` lint rules. Each method has its own request and response message, so a method can grow without touching another's.
- IDs are `string` UUIDs; the transport parses them and answers `INVALID_ARGUMENT` if one doesn't parse. Money is `int64` with a `_cents` suffix. Times are `google.protobuf.Timestamp`.
- **This amends ADR-0002 §4's "an integer `price_cents` in JSON".** Proto's JSON format writes `int64` as a string (`"price_cents": "1150"`), because JavaScript numbers are exact only up to 2^53. The type stays `int64` everywhere: `bigint` in Postgres, `int64` in Go and the proto, `bigint` in Connect-ES clients. Only raw JSON readers see the string.
- Proto's JSON format also leaves out empty fields, so an empty list is absent rather than `[]`, and Connect's JSON decoding ignores unknown fields where the old handler rejected them. Generated clients see neither difference.
- Shape checks stay hand-written in the transport, with the same limits as before. The body limit is `connect.WithReadMaxBytes`. protovalidate waits until hand-written checks become a burden.

### 3. Generated code and who may see it
- `buf generate`, with local plugins pinned in `mise.toml` (no network call to buf's hosted plugins), writes Go into `internal/gen/brigade/<d>/v1` and its `…v1connect` package. `internal/gen` is shared code, not a domain.
- Only a domain's transport imports its domain's generated package. The service and its db package never see proto types: the transport converts them, as it converted its own JSON types before (ADR-0003 §2).
- **This amends ADR-0003 §2 and §3.** The transport's own types are the generated proto messages, not hand-written types with JSON tags; the transport still converts them to and from the service's types. Shape errors are `INVALID_ARGUMENT` instead of 400, and domain errors are `NOT_FOUND` or `FAILED_PRECONDITION` instead of 404 or 422 (§4).
- **This amends ADR-0006 §2's "(later `<d>grpc`)".** One Connect handler serves gRPC and JSON, so a domain keeps one transport, `<d>http`.

### 4. Errors map to codes in one place per domain
Shape problems are answered with `INVALID_ARGUMENT` where they are checked. The service's errors go through the transport's one `connectError` function: an unknown restaurant or order is `NOT_FOUND`, and items the restaurant can't sell are `FAILED_PRECONDITION`, with an `UnavailableItems` message listing their IDs in the error details. Anything else goes to the shared `connecterr.Internal`, which logs it with the request's context and sends a bare "internal error": connect-go sends a plain error's text to the client, and that text can carry database details.

### 5. Guardrails
- `task lint` runs `buf lint`, regenerates the code into `bin/` and fails if it differs from `internal/gen`, and runs `buf breaking` (the strictest rule set, `FILE`) against main's tip. Before main has a `proto/`, the breaking check has nothing to compare and passes.
- archtest fails if a service imports generated proto code, the protobuf or connect-go runtimes, or `connecterr`, or if a transport imports another domain's generated code (`TestLayerImports`, with fixtures in its self-test).
- The compiler checks each handler against its generated interface (`var _ <svc>Handler = (*handler)(nil)`), so a method in the proto with no handler fails the build.
- The tests run every case over JSON and gRPC, and an integration test sends gRPC over h2c through the full middleware chain.

## Options considered
- **grpc-go plus grpc-gateway.** Rejected: two servers or a generated proxy layer to get JSON, and grpc-go's server doesn't sit on `net/http`, so the middleware chain wouldn't wrap it.
- **OpenAPI and REST, with generated clients.** Rejected: the spec would be written beside the code, or generated from it, and gRPC for the outposts would need a second contract. buf's breaking-change check on proto is stricter than the OpenAPI diff tools.
- **`int32` cents, so JSON gets plain numbers.** Rejected: the proto type would differ from Go and Postgres, every boundary would need an overflow check, and ledger totals would outgrow it.
- **A custom JSON codec that writes `int64` as a number.** Rejected: it breaks proto's JSON spec, values above 2^53 round in JavaScript, and it is code to own.
- **The gRPC health protocol now.** Rejected until something needs it: Kubernetes probes use HTTP.

## Consequences

**Positive**
- The contract is checked in CI: a breaking change fails the build before a client sees it.
- The BFF and outposts get typed clients generated from the same files, in TypeScript and Go.
- curl still works, with JSON over HTTP/1.1.

**Negative**
- Raw JSON readers see `int64` values as strings and empty lists as absent fields.
- For gRPC calls the access log always shows status 200 (gRPC carries its status in a trailer), and the route is the service's prefix, not the method. A Connect interceptor can log both when that matters.
- A panic that the recovery middleware catches reaches a gRPC client as `UNKNOWN`, since recovery writes a JSON 500.
- Three more pinned tools (buf and two plugins) and generated code in the repo.
