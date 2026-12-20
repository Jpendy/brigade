# ADR-0011: An auth decision on every API method, and orders limited to their caller

- **Status:** Accepted
- **Date:** 2026-12-19
- **Deciders:** Jake (owner), with Claude

## Context

ADR-0010 gave the core a way to verify a token, but nothing called it: anyone could place an order as any customer and read any order by its ID. Every later domain needs the same protection, and a method someone forgot to protect looks the same as one that works. Connect registers a whole service at one path, so the decision has to be made per method, not per route. #84 has the design note, which a fresh agent reviewed before it was agreed.

## Decision

### 1. Every method carries its auth decision in the proto
- The `(brigade.auth.v1.access)` option sits beside each method in its `.proto` file: either `{no_login: true}`, or `{roles: [...]}` with the roles allowed. Exactly one is set.
- `main` reads the decisions from the generated code's descriptors at startup, and the core doesn't start if a method has none. A request to a path that is no API method is a 404.
- "No login" is the term for a method anyone may call. "Public" already means exported Go names here (ADR-0006 §3).

### 2. Middleware checks the token and the role
- `httpmw.Auth` verifies the token with `auth.Verifier`, checks the role and puts the `Caller` on the request's context. `main` wraps it once around the mux that every domain registers on, inside ADR-0007's chain. Only the health checks are outside it. `Register` doesn't change.
- It answers before the body is read, in the protocol the client used:

| Case | Connect code | HTTP |
|---|---|---|
| No token, or an invalid one | `UNAUTHENTICATED` | 401 |
| A valid token with none of the allowed roles | `PERMISSION_DENIED` | 403 |
| Keycloak's public keys can't be fetched | `UNAVAILABLE`, logged as an error | 503 |

- While the keys can't be fetched, tokens signed with a key already in memory keep working. Any other token gets `UNAVAILABLE`, a forged one included, since nothing can tell them apart.
- The access log's route for an API call is now the method, not the service's prefix. **This amends ADR-0007 §1** (the route was the mux's pattern), and ADR-0008's consequence that the route is the service's prefix.

### 3. The service checks ownership, from a parameter
- The transport reads the caller with `auth.CallerFrom` and passes the ID to the service as a plain argument: `orders.Service.Get(ctx, customerID, orderID)`. The compiler then makes every caller supply one, and a Kafka consumer can call the service without a token. Services don't import `internal/auth`.
- The query filters on the owner, so another customer's order is the same `NOT_FOUND` as a missing one.
- `PlaceOrder` takes the customer from the token, and `customer_id` is gone from its request.

### 4. `v1` may change until it has a client
**This amends ADR-0008 §1** ("never an edit to `v1`"). Until the first client outside this repo's tests and curl exists, the owner may approve a breaking edit to `v1`. It needs a temporary exception in `buf.yaml` for that one rule and file, which the next PR removes. A removed field's number and name are reserved. Once the BFF or an outpost calls the core, ADR-0008 §1 applies as written.

### 5. Guardrails
- `TestMethodAccess` calls every method without a token through the handler `main` serves. It fails if a method has no decision, is registered outside the middleware, or answers without a login and isn't on the test's pinned list. `task lint` and `task test` run it, and the guardrail flag marks an edit to the list.
- archtest fails if a service imports `internal/auth`.
- forbidigo bans `auth.WithCaller` outside `internal/httpmw` and tests, so a caller on the context is always a verified one.
- depguard keeps `authtest`, which signs tokens for tests, out of non-test code.

## Options considered
- **A Connect interceptor.** Rejected: each domain's `Register` would have to add it, so one could forget, and it runs after the body is read and decoded.
- **A table of decisions in Go, in each transport.** Rejected: the decision would sit away from the contract it protects, and a missing entry needs the same kind of check.
- **A Go type that makes a missing decision a compile error.** Rejected: the generated handler interface has no place for one, so it needs a code generator of our own.
- **The service reads the caller from the context.** Rejected: a forgotten check would compile, and callers without a request would have to fake one.
- **`PERMISSION_DENIED` for another customer's order.** Rejected: it confirms that the order exists.
- **A `v2` of the orders API without `customer_id`.** Rejected: `v1` has no clients, and serving both would keep the hole open.
- **A limit on key fetches for bad tokens.** Rejected for now: go-oidc runs one fetch at a time per copy of the core, so a flood of bad tokens can't multiply the load on Keycloak. The gateway brings rate limits (phase 7).

## Consequences

**Positive**
- A new method can't be served without someone deciding who may call it, and opening one to everyone is flagged in review.
- The contract shows who may call each method, to readers and to the BFF's generated code.
- Reading another customer's order needs a service call that names that customer, which is visible in review.

**Negative**
- Roles are named in three places: Keycloak's realm, `auth.Role` and the proto enum. A proto role with no `auth.Role` stops the core at startup; a name that doesn't match the realm only refuses its users.
- The decision is a custom proto option, so a reader has to learn it.
- For up to 5 minutes after a role is taken away, a token that names it still works (ADR-0010).
