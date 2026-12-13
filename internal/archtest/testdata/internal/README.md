# archtest fixtures

Fixture domains for the archtest self-tests (`detectors_test.go`). Each folder breaks one ADR-0003 rule once, so each detector has a case it must flag. Go tooling skips `testdata`, so these files are parsed by the tests but never built or linted.

- `layered`: follows every rule. Nothing is flagged.
- `dbonly`: a domain found only by its `dbonlydb` package, with no `handler.go`.
- `noservice`: a domain with `handler.go` and no `service.go`.
- `tagged`: a struct tag in `service.go`.
- `builder`: calls two other domains' `New`, one through an import alias.
