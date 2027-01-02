# Brigade

A food delivery platform for customers, restaurants and couriers, built as a citadel: one core Go service plus a few
outpost services. Every pattern is earned: built only when the system needs it, measured before and after, recorded
in an architecture decision record, and guarded by an automated check.

**Docs site: [jpendy.github.io/brigade](https://jpendy.github.io/brigade/)**: clickable C4 architecture, request
flows, and every decision with the options it considered.

## Where things are

| What | Where |
|---|---|
| Core service | `cmd/brigade` (wiring) and `internal/<domain>` (each domain's transport, service and repository) |
| Architecture decisions | [`docs/adr/`](docs/adr/), with a generated [timeline](docs/adr/timeline.md) |
| Architecture pages and diagrams | [`docs/architecture/`](docs/architecture/) |
| Enforced rules and the ones only review checks | [`docs/guardrails.md`](docs/guardrails.md) |
| How-tos, such as adding a domain | [`docs/guides/`](docs/guides/) |
| Plan and the order things arrive in | [`docs/roadmap.md`](docs/roadmap.md) |
| Database migrations | `migrations/` |

## Run it

Needs [mise](https://mise.jdx.dev) (it installs the pinned Go, Task and tool versions from `mise.toml`) and Docker.

```sh
mise install     # pinned toolchain
task run         # start Postgres and Keycloak, apply migrations, run the service on 127.0.0.1:8080
task seed        # load demo restaurants and menus
task token       # print a demo customer's access token
task test        # all tests, with real Postgres and Keycloak in containers
task lint        # Go lint, vulnerabilities, generated code, migrations, API contract, ADR timeline (needs the network)
task docs:serve  # the docs site at http://127.0.0.1:8000/brigade/
```

`task --list` shows every task. CI runs the same tasks.

## While you're coding

Quick checks for one step at a time, run from the repo root:

```sh
sqlc compile     # check the SQL queries without writing files
buf lint         # check the .proto files
task generate    # write the Go code from the SQL and the .proto files
go build ./...   # check that everything compiles
go test -run TestName -v ./internal/orders/...   # run one test and show its output
```

A test that starts Postgres needs `POSTGRES_IMAGE`. `task test` sets it. To run one on its own, set it once per
terminal, with `PG_VERSION` from `Taskfile.yml`: `export POSTGRES_IMAGE=postgres:<PG_VERSION>-alpine`.
