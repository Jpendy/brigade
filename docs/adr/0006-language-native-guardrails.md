# ADR-0006: Language-native guardrails, and each domain's layers as packages

- **Status:** Accepted. Amended by ADR-0008
- **Date:** 2026-12-16
- **Deciders:** Jake (owner), with Claude

## Context

Brigade's code is mostly written by Claude, faster than a human can review every line. Claude, like any developer, doesn't hold the whole app and its design in mind at once, and at that speed a small deviation is copied before anyone notices. Guardrails exist so that the wrong thing is never easier than the right thing, and so that the owner can trust a change without reading all of it.

ADR-0003 put each domain in one package, with the layers as files (`handler.go`, `service.go`). The rule that only the service uses the repository was then a custom archtest check that reads syntax. #31's review showed it couldn't be closed: `handler.go` shared the service's package, so it reached the repository through a named field, an embedded `Queries`, a type alias and the service's pool, without importing anything. Every review found another route.

Go already enforces package boundaries. An unexported name can't be used from another package, and a package under `a/b/internal/` can be imported only by code under `a/b/`. Neither can be switched off. depguard, the import linter, can't express the rule generically either: its `deny` matches a literal path prefix (tested on #57: glob and regex patterns were ignored), so it needed one rule per domain.

## Decision

### 1. Guardrails use the language's own enforcement first
This amends ADR-0001 §2. Each rule is enforced by the first of these that can express it:
1. the compiler and types;
2. visibility: unexported names, and Go's `internal/` folders;
3. an off-the-shelf linter;
4. a custom check (archtest);
5. review.

A design is tested by asking whether a quiet change (capitalizing a name, moving a folder) could break the rule. If it could, a check must fail that can only be loosened by editing a guardrail file, which the guardrail-change flag marks. Guardrails stop plausible quiet changes, not deliberate evasion: a change that has to edit a guardrail file is already caught by the flag, and evasion (an unusual spelling, an indirect route chosen to get past a check) is review's job. A check for an edge case beyond that costs more to read than it protects. Each language gets its own guardrail design; the TypeScript BFF and other outposts design theirs when they arrive.

### 2. A domain's layers are packages
This supersedes ADR-0003 §1's one package per domain, and §5's `Register` in `handler.go`. For a domain `<d>`:

| Package | Path | Holds |
|---|---|---|
| **Service** | `internal/<d>/` (package `<d>`) | Business rules, transactions, domain types and errors: the domain's exported API. Any number of files. |
| **Repository** | `internal/<d>/internal/<d>db` | sqlc's generated code. The compiler refuses imports from outside `internal/<d>/`. |
| **Transport** | `internal/<d>/<d>http` (later `<d>grpc`) | Decoding, shape checks, mapping to status codes and JSON, and `Register`. It sees only the service's exported API. |

- Every domain has the same shape: the service type is `<d>.Service`, built by `<d>.New`, and other domains call its exported methods with its exported types. The transport can use only exported names, so ADR-0003's unexported examples are now exported: §2–3's `placeOrder`, `order`, `errOrderNotFound` and `unavailableError` are `PlaceOrder`, `Order`, `ErrOrderNotFound` and `UnavailableError`, and §4's `catalog.Catalog` is `catalog.Service`, and the compiler's `internal/` rule, not depguard, now keeps other domains out of the db package.
- The transport stays inside the domain's folder, so a domain is one folder to read, copy, scaffold (#59) or move into an outpost. It is named like `net/http/httptest`, so package names stay unique and `main` needs no import aliases.
- This replaces ADR-0002 §2's per-domain depguard rule: the compiler keeps other domains out of a db package, and the consequence "each new domain needs a depguard rule" no longer holds.
- **Rejected: the transport at top-level `internal/http/<d>`.** The compiler would block its db import too, but with the layout pinned (§3) both are equally enforced, and keeping a domain in one folder is easier to follow.
- **Rejected: a type-aware archtest check** (`golang.org/x/tools/go/packages`) on the one-package layout. It would work, but it is custom tooling for a boundary the compiler enforces for free.

### 3. What archtest pins
The compiler enforces the boundaries the layout gives it. archtest pins the layout and what the compiler can't see:
- **Layout:** every folder under `internal/` is a domain except a named list of shared packages. A domain's only subfolders are `internal/`, which holds only `<d>db`, and its transports, each one package with nothing nested in it. Each transport declares `Register`, and the service declares `Service` and `New`.
- **The repository is only sqlc's output:** every file in `<d>db` has a name sqlc generates and its header. `sqlc diff` checks the contents but ignores extra files, so a hand-written file is caught by its name. This checks ADR-0003 §1's "no logic beyond the query".
- **Imports** (`TestLayerImports`): a transport imports no pgx, nothing under any domain's `internal/`, and none of this module's packages outside `internal/`, which archtest doesn't check and so could re-export the pool. The service imports no `net/http`, `encoding/json` or `httpjson`, nor any package under them. No domain package imports `testdb`, which hands out a pool, or dot-imports. Shared packages a transport can import (`httpjson`) follow the transport's rule, so they can't carry the database in. Every import is declared, so these checks see every route in.
- **No db or pgx type in the exported API:** another package can use a value whose type it can't import, so outside function bodies these types may appear only in unexported fields, unexported signatures, and plain parameters (which flow in, as in `New(pool)`).
- **The exported API is pinned:** `internal/archtest/api/<d>.txt` lists every exported name in the service package, and a test fails when the code differs. Exporting something new (say `insert` → `Insert`, which would let callers skip pricing) shows up in the diff and is flagged for review. The Go project pins its standard library's API the same way.
- depguard keeps the repo-wide bans (`pgx-only`, `no-db-mocks`). A self-test lints a fixture to prove depguard still fires, and archtest fails on any `//nolint` comment in Go code that switches off depguard, forbidigo or gochecknoglobals: a domain file is not a guardrail file, so such a comment would be a quiet change. Narrowing a ban in `.golangci.yml` is not quiet: the guardrail flag marks it.
- **Speed:** the Claude hook runs archtest's checks after each Go edit (`task hook:go`), in parallel with golangci-lint and in under a second, so these rules fail on the next edit as the depguard rules they replace did. archtest's self-tests run in the hook only when archtest itself is edited, since no other edit can break them; CI runs everything.

## Consequences

**Positive**
- The repository boundary is the compiler's: no route through a field, an embedded type or the pool exists to find.
- Every route that breaks a boundary needs a guardrail-file change, which the owner sees flagged.
- A new domain gets every check from its first file, with no config to add.

**Negative**
- The service exports what the transport uses, so other domains can call it too. The API pin makes each such export a reviewed decision.
- More packages and import paths per domain.
- archtest's layout and API checks are still custom code to maintain.
- The after-edit hook does more: archtest's checks run beside golangci-lint on each Go edit, which keeps it under a second only by leaving archtest's self-tests to CI and to edits of archtest itself.

## Amendments
- **2026-12-16:** Options considered, recorded for the docs site (#23). Taken from this ADR's text and the ticket #57.
    - **Keep one package per domain and add more syntax checks to archtest** (#31's approach). Rejected: `handler.go` shared the service's package, and each review found another route to the repository (#57).
    - **A type-aware archtest check** (`golang.org/x/tools/go/packages`) on the one-package layout. Rejected: it would work, but it is custom tooling and a new dependency for a boundary the compiler enforces for free.
    - **The transport at top-level `internal/http/<d>`.** Rejected: once the layout is pinned it is no better enforced, and keeping a domain in one folder is easier to follow.
    - **depguard for the per-domain layer rules.** Rejected: its `deny` matches a literal path prefix only (tested in a scratch module, #57), so it would need a rule per domain.
- **2026-12-18:** §2's "scaffold (#59)": no scaffold was built, and #59 was closed. The steps to add a domain are a checklist, [Adding a domain](../guides/adding-a-domain.md) (#75).
- **2026-12-18:** §1 and §3: the exported-API pins (`internal/archtest/api/*.txt`) are marked by the api-change flag, not guardrail-change: a pin edit is a design change made under the rules, not a change to them. This changes no rule: a pin edit is still flagged for review, now with its diff shown (#61).
