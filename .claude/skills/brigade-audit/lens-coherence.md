# Lens: architecture coherence

Does the repo do each thing one way? Per-PR reviews compare a change with the code next to it; this lens compares every domain with every other. Finding IDs: `coherence-<k>`.

- **Domains.** Every domain under `internal/` has the same shape: the ADR-0003 layers, its own schema and db package (ADR-0002), and the same naming. A domain that differs is a finding unless an ADR or a code comment says why.
- **Wiring.** One way to build and connect the pieces in `cmd/`: config, the database pool, services, handlers and routes.
- **Errors.** One way to define domain errors, pass them up and map them to status codes and response bodies.
- **Types.** One way to represent IDs, money, time and request and response bodies across domains.
- **Tests.** One way to set up each kind of test (HTTP against real Postgres, unit, archtest), using the shared helpers.
- **Shared packages.** Code two domains repeat that belongs in a shared package, and a shared package only one domain uses.

For each finding, name the places that disagree and pick the one the others should follow, usually the one an ADR describes or the newer, reviewed one. Give the fix as moving the others to it.
