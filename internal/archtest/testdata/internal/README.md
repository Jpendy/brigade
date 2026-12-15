# archtest fixtures

Fixture domains for the archtest self-tests (`detectors_test.go`). Each folder breaks one ADR-0003 rule, so each detector has a case it must flag. Go tooling skips `testdata`, so these files are parsed by the tests but never built or linted.

- `layered`: follows every rule. Nothing is flagged.
- `dbonly`: a domain found only by its `dbonlydb` package, with no `handler.go`.
- `noservice`: a domain with `handler.go` and no `service.go`.
- `tagged`: a struct tag in `service.go`.
- `builder`: calls two other domains' `New`, one through an import alias.
- `extrafile`: a third non-test Go file, `extra.go`.
- `noregister`: no `Register` in `handler.go`. With no db package either, it is found only by its file names.
- `registerinservice`: `Register` declared in `service.go` instead of `handler.go`.
- `leakyrows`: its db package, under an alias, in a method's signature, wrapped in a struct type, and as an embedded and an aliased `Queries`. The named `Queries` field is allowed.
- `handlerreach`: `handler.go` calls the repository through the service's `q` field, without importing the db package. Its `service.go` imports the db package without an alias.

The sibling folders hold the other detectors' fixtures: `../depguard` (one `.golangci.yml` per way to break a db package's rule), `../skips` (skipped tests with and without a reason), `../migrations` and `../pool`.
