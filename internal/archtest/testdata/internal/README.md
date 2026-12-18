# archtest fixtures

Fixture domains for the archtest self-tests (`detectors_test.go`). Each folder breaks one ADR-0006 or ADR-0003 rule, so each detector has a case it must flag. Go tooling skips `testdata`, so these files are parsed by the tests but never built or linted. Every folder here is a domain, as every non-shared folder under `internal/` is.

- `layered`: follows every rule. Nothing is flagged. Also the fixture for the exported-API listing: a struct, an alias, a constant, an interface that embeds another, and a generic type.
- `tagged`: a struct tag in the service.
- `builder`: calls other domains' `New`: twice in its service (once through an import alias), and once in its transport.
- `extrapkg`: four folders the layout doesn't allow: `extrapkgdb` (the old place for the db package), `repo`, `internal/cache`, and `extrapkghttp/sub` inside a transport.
- `noservice`: a transport and no service package.
- `noregister`: a transport with no `Register`.
- `unnamed`: a service package with no `Service` type and no `New`.
- `handwritten`: a sqlc package with hand-written files under sqlc's header, caught by their names (`pricing.go`, and `extra.sql.go`, which has no `extra.sql`), and a `models.go` with no header.
- `leakyrows`: db and pgx types where other packages can reach them: an exported field, an embedded `Queries`, an alias, exported results (one from pgx's root package), a callback parameter and a package-level var. Its unexported `raw` type has an exported field, which the API listing must include. The unexported fields, an unexported signature and `New`'s pool parameter are allowed.
- `badimports`: a service that imports `net/http`, `net/http/httptest`, `encoding/json`, `encoding/json/v2`, `httpjson`, `testdb`, its own generated proto package, connect-go, protobuf and `connecterr`, and a transport that imports pgx, a module package outside `internal/` (`pkg/dbx`), its own db package, another domain's db package, `testdb` and another domain's generated proto package, and dot-imports the service. Its import of its own generated package is allowed.

Each fixture's sqlc stubs carry sqlc's header, as generated files do.

The sibling folders hold the other detectors' fixtures: `../shared` (a shared package that imports pgx, a db package, `testdb` and a module package outside `internal/`), `../api` (a domain whose pin has drifted both ways, one that matches its pin, one with none, and a pin with no domain), `../nolint` (nolint comments that switch off a repo-wide ban), `../skips` (skipped tests with and without a reason), `../migrations` and `../lintbans` (one file per ban golangci-lint enforces, each breaking it: opening pools, importing `database/sql`, fresh contexts, reading the environment, `log` and `fmt.Print`, and slog without the context). `cmd/brigade/testdata/lintbans` sits where some of those bans are lifted, to check each exclusion lifts only its own.
