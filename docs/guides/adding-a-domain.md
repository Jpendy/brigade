# Adding a domain

The steps to add a domain to the core service, in order. A domain is one folder under `internal/` with three layers,
each its own Go package ([ADR-0006](../adr/0006-language-native-guardrails.md) §2). Copy
[`catalog`](../architecture/catalog.md) as the worked example: it is the smallest complete domain.

This page is a guide, not the rules. The ADRs linked from each step are the rules, and the checks enforce them: the
last column says what fails if the step is missed. `<d>` below is the domain's name, such as `ledger`.

| # | Step | Rule | If you miss it |
|---|---|---|---|
| 1 | **Migration.** A new file in `migrations/` that creates the schema `<d>` and its tables, starting with the lock and statement timeouts, then `atlas migrate hash` | [ADR-0002](../adr/0002-data-access.md) §2, §5 | `task lint` (Atlas checksums and replay, squawk); archtest (`TestMigrationsSetTimeouts`) for the timeouts; `TestSchemaConventions` in `task test` for the schema named `<d>` and its `id` and `*_cents` columns ([ADR-0002](../adr/0002-data-access.md) §2, §3, §4) |
| 2 | **Queries.** `internal/<d>/queries.sql`, plus a block for it in `sqlc.yaml` that writes `internal/<d>/internal/<d>db` | [ADR-0002](../adr/0002-data-access.md) §1, [ADR-0006](../adr/0006-language-native-guardrails.md) §2 | The service can't import `<d>db`, so it doesn't compile |
| 3 | **Contract.** `proto/brigade/<d>/v1/<d>.proto` with the domain's service | [ADR-0008](../adr/0008-api-contract.md) | `buf lint` in `task lint` |
| 4 | **Generate.** `task generate` runs sqlc and buf; commit what they write. The service and transport import this code, so generate before writing them | [ADR-0002](../adr/0002-data-access.md) §1, [ADR-0008](../adr/0008-api-contract.md) | `sqlc diff` and the stale-code check in `task lint` |
| 5 | **Service.** `internal/<d>/` (package `<d>`): `Service` and `New`, the domain's types and errors, and the only code that uses `<d>db` | [ADR-0003](../adr/0003-domain-structure.md) §2–4, [ADR-0006](../adr/0006-language-native-guardrails.md) §2, [ADR-0007](../adr/0007-middleware-config-logging.md) §3 | archtest (layout, `Service` and `New`, imports, no db or pgx type in the exported API); golangci-lint (forbidigo, sloglint) in `task lint` and the hook |
| 6 | **API pin.** `internal/archtest/api/<d>.txt`, written by `UPDATE_API=1 go test ./internal/archtest -run TestExportedAPIPinned` | [ADR-0006](../adr/0006-language-native-guardrails.md) §3 | archtest (`TestExportedAPIPinned`) |
| 7 | **Transport.** `internal/<d>/<d>http`: a `handler` that implements the generated `…ServiceHandler`, the `var _ …Handler` compile-time check, `Register` with a `WithReadMaxBytes` cap, and one `connectError` that ends in `connecterr.Internal`. No middleware of its own: request IDs, recovery and the access log come from main's chain | [ADR-0006](../adr/0006-language-native-guardrails.md) §2, [ADR-0007](../adr/0007-middleware-config-logging.md) §1, §3, [ADR-0008](../adr/0008-api-contract.md) §2–5 | The compiler (the `var _` check), archtest (`Register`, imports), golangci-lint (forbidigo, sloglint) in `task lint` and the hook; review for the cap and the error mapping ([guardrails](../guardrails.md)) |
| 8 | **Handler test.** Each method over JSON and gRPC, against a real Postgres from `testdb` | [ADR-0001](../adr/0001-how-we-build.md) §3, [ADR-0008](../adr/0008-api-contract.md) §5 | Review |
| 9 | **Wiring.** In `cmd/brigade/main.go`'s `newHandler`: build the service with `<d>.New`, then call `<d>http.Register` | [ADR-0003](../adr/0003-domain-structure.md) §5 | Nothing: the domain builds and its tests pass, but the core doesn't serve its routes |
| 10 | **Docs.** `docs/architecture/<d>.md` and its entry under Architecture in `mkdocs.yml`'s nav; a row in the components page's Domains table; in its diagram, a copy of `catalog`'s lines (the subgraph, edges, click links and `class` line), plus the schema in the Postgres node's label; and the schema's row on the [Postgres](../architecture/postgres.md) page | The docs drift check (#23) | archtest (`TestDocsMatchDomains`) and the strict docs build (`task docs:build`, CI), which check only the page, the nav, the table row and a click link to the page; the rest of the diagram and the Postgres page's row are review |

Run `task lint` and `task test` before opening the PR. A domain added this way changes guardrail files
(`sqlc.yaml`, `mkdocs.yml`), so the guardrail-change flag marks the PR for review, and adds an API pin, so the
api-change flag labels it and comments the exported lines added and removed.
