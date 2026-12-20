# Core service

The Go binary built from `cmd/brigade`. It serves one API, defined in `proto/` and spoken as gRPC or JSON
([ADR-0008](../adr/0008-api-contract.md)), and owns one Postgres database. Its insides are on
the [components](components.md) page.

## What it does

- **Wiring only in `main`.** `main` loads its config, builds each domain's service and passes it to that domain's
  transport (`Register`). It holds no business logic ([ADR-0003](../adr/0003-domain-structure.md)).
- **One middleware chain around every route** ([ADR-0007](../adr/0007-middleware-config-logging.md)), outermost first:
    1. **Request ID:** kept from the `X-Request-ID` header if it looks safe, otherwise a new UUIDv7. Echoed in the
       response and put on every log line written for the request.
    2. **Access log:** one line per request with the method, route, status, duration and request ID.
    3. **Recovery:** a panic becomes a 500, and its stack is logged.
- **Auth around the whole API** ([ADR-0011](../adr/0011-auth-decisions.md)), inside that chain. Each method's `.proto`
  entry says which roles may call it, or that it needs no login. See [calling the API](flows/call-the-api.md).
- **HTTP/1.1 and h2c.** HTTP/2 without TLS is for gRPC; HTTP/1.1 keeps curl and the probes working. The gateway in
  front will serve TLS.
- **Structured logs:** JSON on stdout, one object per line, with `request_id` on every line written for a request.
- **Health checks.** `GET /livez` says the process is up and checks nothing else, so a database outage doesn't restart
  every copy. `GET /readyz` pings Postgres, so a copy that can't reach it leaves the load balancer until it can.
- **Graceful shutdown.** On SIGTERM it stops taking requests and lets those in flight finish, for up to 10 seconds.
- **Timeouts** on reading headers, reading the body and writing the response, so a slow client can't hold a
  connection open.

## Configuration

`internal/config` reads these once at startup. If any is missing or invalid, the service stops with one error naming
each bad setting. No other code reads the environment ([ADR-0007](../adr/0007-middleware-config-logging.md)).

| Variable | Meaning |
|---|---|
| `DATABASE_URL` | Postgres connection string. Required. |
| `AUTH_ISSUER` | The identity provider's issuer URL, which every access token must name. Required. |
| `AUTH_AUDIENCE` | The audience every access token must name. Required. |
| `AUTH_JWKS_URL` | Where the public keys that check the tokens are. Required. |
| `PORT` | Port to listen on, 1 to 65535. Default `8080`. |
| `HOST` | Interface to listen on. Empty means all; local dev sets `127.0.0.1`. |
| `LOG_LEVEL` | Lowest level logged: `debug`, `info`, `warn` or `error`. Default `info`. |

## Run it

`task run` starts Postgres and [Keycloak](keycloak.md), applies migrations and runs the service. `task seed` loads demo restaurants and menus.
Then call a method with JSON over HTTP:

```sh
curl -s -X POST http://127.0.0.1:8080/brigade.catalog.v1.CatalogService/ListRestaurants \
  -H 'Content-Type: application/json' -d '{}'
```

The orders methods need a customer's token, which `task token` prints:

```sh
curl -s -X POST http://127.0.0.1:8080/brigade.orders.v1.OrderService/PlaceOrder \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $(task token)" \
  -d '{"restaurant_id":"01938a10-0000-7000-8000-000000000001","items":[{"menu_item_id":"01938a10-0000-7000-8000-000000000102","quantity":1}]}'
```
