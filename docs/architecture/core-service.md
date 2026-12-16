# Core service

The Go binary built from `cmd/brigade`. It serves one HTTP API and owns one Postgres database. Its insides are on
the [components](components.md) page.

## What it does

- **Wiring only in `main`.** `main` reads its config from the environment, builds each domain's service and passes it
  to that domain's transport (`Register`). It holds no business logic ([ADR-0003](../adr/0003-domain-structure.md)).
- **Health checks.** `GET /livez` says the process is up and checks nothing else, so a database outage doesn't restart
  every copy. `GET /readyz` pings Postgres, so a copy that can't reach it leaves the load balancer until it can.
- **Graceful shutdown.** On SIGTERM it stops taking requests and lets those in flight finish, for up to 10 seconds.
- **Timeouts** on reading headers, reading the body and writing the response, so a slow client can't hold a
  connection open.

## Configuration

| Variable | Meaning |
|---|---|
| `DATABASE_URL` | Postgres connection string. Required. |
| `PORT` | Port to listen on. Default `8080`. |
| `HOST` | Interface to listen on. Empty means all; local dev sets `127.0.0.1`. |

## Run it

`task run` starts Postgres, applies migrations and runs the service. `task seed` loads demo restaurants and menus.
