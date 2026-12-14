# Guardrail status

The ADR rules with no check yet: why, and the ticket that will add one. What belongs here, and when entries change, is ADR-0004 §2.

## Layers (ADR-0001 §2)
Built: the compiler in the editor (gopls), Claude hooks (`.claude/settings.json`: after each edit, golangci-lint on the Go package or squawk on the migration, from `tools/claudehook`; plus the gopls-lsp plugin), and CI. Git hooks: undecided.

## ADR-0001: How we build
- **Every ADR rule has a check or an entry here, and every check we write has a self-test** (§2). Review: the brigade-review guardrail and test lenses, and the brigade-audit `guardrails` matrix. #41 adds a CI check for the first half.
- **Process and audit timing** (§1): tiers, PR description sections, pre-merge questions, owner-only merge, one ticket per PR, when each audit mode runs, and `CLAUDE.md`'s working rules. Review and the owner. The brigade-review skill runs the `guardrails` matrix when an ADR changes.
- **GitHub Actions pinned to commit SHAs** (§2). Review, until #38 (repo setting); #26 also covers it.
- **Skipped tests give a reason** (§2). Not built yet, #31.
- **Dependency and secret scanning** (§2). Not built yet, #26.
- **The guardrail-change flag's trigger, label and comment calls have no committed self-test** (§2). Its matcher does (`.github/guardrail-flag/match_test.sh`), but the workflow runs only from `main`'s copy (`pull_request_target`), so no fixture PR can exercise the rest in CI. To be break-tested by hand with throwaway PRs after merge (result posted on #36). Review: the brigade-review guardrails lens.
- **Mutation testing** (§2). Not built yet, arrives in P2 with the ledger (`docs/roadmap.md`).
- **Signed images** (§2). Not built yet, no phase yet.
- **No mocked database** (§3). Review, until #38.
- **Test each behavior at the lowest level that can catch it** (§3). Review: the tests lens; no reasonable automated check.
- **One config per check, run at every layer** (§2). Review. Met today because the main CI job and the Claude hook only call `task`, and the flag job runs `.github/guardrail-flag/match.sh`, whose self-test `task test` runs; the flag marks any PR that changes a CI workflow.

## ADR-0002: Data access
- **The `pgxpool.Pool` is opened in `main`** (§1). Review, until #43.
- **No cross-schema SQL** (§2): sqlc reads the whole schema, so another domain's SQL could still name `catalog.*` tables. The schema prefix makes it visible in review. A check arrives with the first outpost (phase 4), when a domain may move to its own database.
- **IDs are UUIDv7 in a `uuid` column** (§3) and **money is `bigint` cents with a `CHECK`** (§4). Review, until a schema-convention check against the migrated database lands (#32).
- **Timeouts in migrations that only create tables** (§5): squawk requires them only before a lock on an existing table. Review, until #43.
- **One currency, USD, and `subtotal_cents` is a snapshot taken at placement** (amendment 2026-12-13). Review.
- **`price_cents` is an integer in JSON** (§4) and **Go IDs are `uuid.UUID` outside generated code** (§3). Review.

## ADR-0003: Domain structure
- **Package per domain** (§1) and **caller-defined interfaces** (§4). Review.
- **Plain conversions when fields match** (§2), **each kind of rule in its one home** (§3), and **no business rules or transactions in the transport** (§1). Review: no reasonable automated check.
- **No package-level dependencies** (§5). Review, until #38.
- **`Register` takes only the service** (§5). Review.
- **Every domain's db package has its depguard rule, service signatures never carry db rows, a domain has no non-test Go files besides `handler.go` and `service.go`, and `Register` lives in `handler.go`** (§1, §5). Review, until archtest covers them (#31).

## ADR-0004: How decisions are recorded
- **An accepted ADR's body is never edited** (§1). Review: the brigade-review rules lens and the brigade-audit drift lens, until #42.
- **An amendment never changes a decision** (§1). Review: no reasonable automated check.
- **A superseded or amended ADR's status line names the ADR that changes it** (§1). Review: the brigade-review rules lens and the brigade-audit drift lens, until #42.
- **Enforcement status lives only in this file, and each entry is removed when its check lands** (§2). Review: the same lenses, and the `guardrails` matrix flags stale entries.
