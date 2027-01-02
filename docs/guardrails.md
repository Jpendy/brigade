# Guardrail status

The ADR rules with no check yet: why, and the ticket that will add one. What belongs here, and when entries change, is ADR-0004 §2.

## Layers (ADR-0001 §2)
Built: the editor (VS Code, `.vscode/`: the compiler through gopls as you type, and golangci-lint with `.golangci.yml` on save; squawk isn't there because its extension ignores `.squawk.toml`, #39), Claude hooks (`.claude/settings.json`: after each edit, golangci-lint on the Go package plus the architecture tests, squawk on the migration, or buf lint and the stale-code check on a `.proto` file, from `tools/claudehook`; plus the gopls-lsp plugin), CI, and GitHub repo settings (Actions must be pinned to full commit SHAs, `sha_pinning_required`, ADR-0001 §2; read with `gh api repos/Jpendy/brigade/actions/permissions`. Secret scanning and push protection, ADR-0009 §4; read with `gh api repos/Jpendy/brigade --jq .security_and_analysis`. Dependabot alerts, ADR-0009 §1; `gh api repos/Jpendy/brigade/vulnerability-alerts` answers 204 when on, 404 when off). Git hooks: undecided.

## ADR-0001: How we build
- **The tier table: who writes each tier and how deeply the owner reviews it** (§1, kept by ADR-0005 §1). Review and the owner: no reasonable automated check.
- **Every ADR rule has a check or an entry here, and every check we write has a self-test** (§2). Review: the brigade-review guardrail and test lenses, and the brigade-audit `guardrails` matrix. #41 adds a CI check for the first half.
- **Skipping tests with `go test -skip` or `-run` in the Taskfile or CI** (§2). Review: the guardrail flag marks any change to those files. archtest checks only `Skip` calls in test files. One `-skip` is deliberate: the Claude hook's `test:arch` leaves out archtest's self-tests (`*Fixture*`) unless archtest itself was edited, and CI runs them. One `-run` is too: `lint:proto` runs only `TestMethodAccess` (ADR-0011), and `task test` runs it again with everything else.
- **The guardrail-change and api-change flags' trigger and wiring have no committed self-test** (§2). Their scripts do: the matcher, the api-change comment text, and the label and comment calls against a stub `gh` (`.github/guardrail-flag/match_test.sh`, `api_diff_test.sh`, `flag_test.sh`). But the workflow runs only from `main`'s copy (`pull_request_target`), so no fixture PR can exercise the workflow itself in CI. To be break-tested by hand with throwaway PRs after merge (guardrail-change result posted on #36, api-change on #61). Review: the brigade-review guardrails lens.
- **The production layer: SLOs, alerts, canary deploys, feature flags and rollback** (§2). Not built yet, arrives with the deploy phase (`docs/roadmap.md`).
- **Mutation testing** (§2). Not built yet, arrives in P2 with the ledger (`docs/roadmap.md`).
- **Signed images** (§2). Not built yet, no phase yet.
- **Test each behavior at the lowest level that can catch it** (§3). Review: the tests lens; no reasonable automated check.
- **One config per check, run at every layer** (§2). Review. Met today because the main CI job and the Claude hook only call `task`; the editor runs the mise-pinned golangci-lint itself, not through `task`, with `go.lintFlags` set empty, so it finds `.golangci.yml` by golangci-lint's own lookup (#39); and the flag job runs the scripts in `.github/guardrail-flag/`, whose self-tests `task test` runs (the flag job uses the runner's jq; the self-tests use the jq pinned in `mise.toml`); the flag marks any PR that changes a CI workflow.

## ADR-0002: Data access
- **No cross-schema SQL** (§2): sqlc reads the whole schema, so another domain's SQL could still name `catalog.*` tables. The schema prefix makes it visible in review. A check arrives with the first outpost (phase 4), when a domain may move to its own database.
- **One currency, USD, and `subtotal_cents` is a snapshot taken at placement** (amendment 2026-12-13). Review.
- **The sqlc workarounds: no `sqlc.embed` on the nullable side of a join, and one query per case** (§1). Review: no reasonable automated check.
- **Go IDs are `uuid.UUID` outside generated code** (§3). Review. (§4's JSON line is amended by ADR-0008 §2, below.)

## ADR-0003: Domain structure
- **Caller-defined interfaces** (§4). Review.
- **Plain conversions when fields match** (§2), **each kind of rule in its one home** (§3), and **no business rules in the transport** (§1, kept by ADR-0006 §2). Review: no reasonable automated check. Transactions and SQL in the transport are checked: it can't import pgx, a db package, `testdb` or this module's packages outside `internal/` (ADR-0006 §3).
- **The transport has its own types (the generated proto messages, ADR-0008 §3) and never encodes the service's types directly** (§2). Review: only a type-aware check could see it, and ADR-0006 §2 rejects one. Struct tags on service types are checked, and so are direct HTTP and JSON imports in the service. An indirect one (another domain's transport, a third-party HTTP or JSON library) is review (ADR-0006 §1).
- **`Register` takes nothing beyond the service** (§5). Review. The transport can't take a database handle: the same import rule (ADR-0006 §3).

## ADR-0004: How decisions are recorded
- **An accepted ADR's body is never edited** (§1). Review: the brigade-review rules lens and the brigade-audit drift lens, until #42.
- **An amendment never changes a decision** (§1). Review: no reasonable automated check.
- **A superseded or amended ADR's status line names the ADR that changes it** (§1). Review: the brigade-review rules lens and the brigade-audit drift lens, until #42.
- **Enforcement status lives only in this file, and each entry is removed when its check lands** (§2). Review: the same lenses, and the `guardrails` matrix flags stale entries.

## ADR-0005: Process principles
- **The process principles** (§1): a ticket with a tier for every piece of work, a design note for non-trivial tickets, one ticket per PR, a fresh AI review before the owner's, owner-only merge, and an audit at each phase end and whenever an ADR changes. Also `CLAUDE.md`'s session and working rules. Review and the owner. The brigade-review skill runs the `guardrails` matrix when an ADR changes.
- **The review report has a plain-language Explained section, and Claude offers a design walkthrough before merge** (§2), and **procedure lives in the brigade-review and brigade-audit skills** (§1). Review and the owner: no reasonable automated check.
- **A third-party tool's config change has a break test in its PR, plus a committed self-test where one is cheap** (§3). Review: the brigade-review guardrails lens.

## ADR-0006: Language-native guardrails
- **Each rule uses the first enforcement that can express it, and no quiet change can break a boundary** (§1). Review: the brigade-review guardrails lens.
- **A deliberate export is a reviewed design decision** (§3). archtest fails until `internal/archtest/api/<d>.txt` is regenerated, and the api-change flag labels the PR and comments the exported lines added and removed (#61); whether the export is wise is review.

## ADR-0007: Middleware, config and logging
- **Cross-cutting HTTP concerns live in middleware, not handlers** (§1). Review: a handler that sets its own request ID or recovers its own panics compiles fine.
- **A shared helper that logs during a request takes the request or its context** (§3). Review: sloglint sees only calls where a context is already in scope.
- **Logs go through the logger `main` sets up, with the request ID** (§3). `TestDefaultLoggerCarriesRequestID` checks `main`'s setup; a package that builds its own logger (`slog.New`) is review, since nothing bans it.
- **The env ban's and the `auth.WithCaller` ban's exclusions lift only their own ban** (§4). Review: their folders (`internal/config`, `tools/`, `internal/testdb/`, `internal/httpmw/`, test files) hold no lint fixture, so widening one to all of forbidigo fails nothing. The guardrail flag marks any change to `.golangci.yml`.

## ADR-0008: The API contract
- **Money is `int64` cents, which proto's JSON format writes as a string** (§2, amending ADR-0002 §4). Review: no check reads the JSON format.
- **IDs are `string` UUIDs, money is `int64` with a `_cents` suffix, times are `Timestamp`, and read-only methods are marked `NO_SIDE_EFFECTS`** (§2). Review: buf lint has no rule for field types or options.
- **Each transport's `Register` caps the request body with `connect.WithReadMaxBytes`** (§2). Review: nothing checks the option; each handler test checks that its own domain rejects an over-cap body.
- **The handler tests run every case over JSON and gRPC** (§5). Review: nothing checks which protocols a test uses.
- **Each transport maps the service's errors in one `connectError` that ends in `connecterr.Internal`; shape errors are `INVALID_ARGUMENT` where they are checked** (§4). Review. The tests check that a database failure reaches the client as a bare "internal error".
- **Only a domain's transport imports its generated package** (§3). archtest checks services and other domains' transports. Shared packages and `cmd/` are review: tests in `cmd/brigade` import the generated clients as callers, which is allowed.
- **The compiler catches a proto method with no handler** (§5) only while the handler doesn't embed the generated `Unimplemented…Handler`, which would answer `UNIMPLEMENTED` at runtime instead. Review: nothing bans the embed yet.
- **`buf breaking` compares against main's tip** (§5). Third-party tool, no committed self-test: break-tested by hand in #84's PR, where a renamed field, an unreserved deletion and a deletion with no exception each failed it. The stale-code check was break-tested by hand in #25 (an edited `.proto` comment failed it).

## ADR-0009: Supply chain
- **The repo settings: secret scanning, push protection, Dependabot alerts and SHA pinning** (§1, §4). Settings, not files, so no PR shows a change to them; read them with the commands in Layers above. Review: the brigade-audit `guardrails` matrix.
- **Only the weekly minor and patch PR, the Go PR and security-fix PRs skip the ticket and brigade-review; majors, the code-generator group and updates that need code changes get both** (§3). Review and the owner: no reasonable automated check.
- **govulncheck fails on a known vulnerability in code we call** (§1). Third-party tool, no committed self-test (§5): break-tested on #26, where it failed on two real vulnerabilities on `main` before the fix.
- **Renovate's config does what §2 says: the groups, the cooldown, Go with no schedule, `go.mod`'s `go` line left alone, and digest pins kept.** `task lint` checks only that it parses (`jq empty`); Renovate checks the rest on each run and reports errors in an issue. Once #26 merges, its Dependency Dashboard is checked by hand against the expected list, with the result posted on #26. Nothing tests the grouping or that alert fixes skip the schedule. Review: the guardrail flag marks any change to the config.

## ADR-0010: Identity provider
- **A role never grants access to a particular restaurant or order; the domain's service checks that** (§4). Review: no reasonable automated check.
- **Brigade stores no accounts or passwords** (§1). Review: no reasonable automated check.
- **The realm file is for local use and tests only** (§5). Review. Nothing deploys Keycloak yet; the deploy phase needs its own realm.

## ADR-0011: Auth decisions
- **Only the health checks are outside auth** (§2). Review: `TestMethodAccess` sees proto methods, not a plain route on the outer mux, and `http.ServeMux` can't list its routes.
- **The service checks who owns the data, and another caller's data is `NOT_FOUND`** (§3). Review: no check knows which data has an owner. The orders tests cover `GetOrder` and `ListOrders`; the integration test also covers `GetOrder`.
- **The roles a method allows are the right ones** (§1). Review: `TestMethodAccess` pins only the methods that need no login. A changed role shows in the `.proto` diff.
- **The realm, `auth.Role` and the proto enum name the same roles** (Consequences). The Keycloak test checks the realm against `auth.Role`, and startup checks the proto roles in use.
- **`v1` gets a breaking edit only with the owner's approval and while it has no clients, and the next PR removes the `buf.yaml` exception** (§4). Review: the guardrail flag marks any change to `buf.yaml`.

## Go style (#86; the rules are in `docs/guides/go-style.md`)
Checked: `varnamelen` in golangci-lint flags short names outside the guide's list, and archtest's
`TestParametersTypedSeparately` flags parameters and named results that share one type.
- **Names varnamelen can't judge.** Review: the rules lens. `varnamelen` goes by length and distance, and its
  allow-list by name alone, so these pass: an unclear name of three letters or more, a short name used only on the
  next line, a short struct field, and an allowed short name holding something other than what the guide's table
  says. A `//nolint:varnamelen` is allowed with a reason (the guide), and review judges the reason.

## Docs site (#23; the rules are in the brigade-review rules lens)
Checked: CI builds the site in strict mode (broken links and anchors, pages missing from the navigation), parses
every Mermaid diagram (`task docs:diagrams`), fails if `docs/adr/timeline.md` is stale (`task lint`), and archtest
fails when the architecture pages don't match the domains under `internal/` or a diagram link points nowhere.
- **Each PR updates the site where it changed what the site describes.** Review: the rules lens. archtest sees only
  each domain's page, table row and diagram box, not whether what they say is still true.
- **The options an ADR lists are the ones really weighed.** Review: the rules lens. `tools/adrtimeline` (run by
  `task lint`) checks only that each ADR has an `## Options considered` section or an "Options considered" amendment.
- **The diagram check parses with Mermaid 12, the site draws with Mermaid 11.** Syntax only 12 knows would pass the
  check and fail on the site. Accepted: our diagrams use none (`Taskfile.yml`, `MERMAID_IMAGE`).
