# Brigade

A food delivery platform (DoorDash / Uber Eats style) built as a **citadel**: one core service plus a few outpost services. Each system-design concept is built for real, one at a time, when a problem calls for it.

The plan, every pattern's rating and the tooling order are in `docs/roadmap.md`. That file is the source of truth for scope and order.

## Decided
- **Domain:** food delivery. Customers, restaurants and couriers.
- **Name:** Brigade, after the kitchen brigade system: a head chef plus stations, each owning one job.
- **Public repo**, guardrails included.
- **Method, "earn every pattern":** see the top of the roadmap.
- **Start small:** the first slice is a menu plus placing an order. Iterate from there.
- **Real enterprise tooling**, each tool added in the phase that needs it (see the roadmap). The cheap ones (Docker Compose, CI, lint, migrations) come on day one.
- **Core service:** Go, binary `cmd/brigade` (#4).
- **Environments and gateway:** the roadmap's Environments section and tooling order.

## Decision records
ADRs live in `docs/adr/` and are the source of truth for how we work and why. Read the relevant ADR before acting; don't restate ADR content here.
- **ADR-0001, how we build:** tiers, guardrail layers and test layers. Its process steps are replaced by ADR-0005.
- **ADR-0002, data access:** pgx + sqlc, domain boundaries and schemas, IDs, money, migrations.
- **ADR-0003, domain structure:** the layers inside a domain, their types, where each rule lives, wiring.
- **ADR-0004, decision records:** how an ADR changes once accepted, and where enforcement status lives (`docs/guardrails.md`).
- **ADR-0005, process principles:** replaces ADR-0001 §1 with principles; the procedure lives in the brigade-review and brigade-audit skills.
- **ADR-0006, language-native guardrails:** the compiler and Go visibility before custom checks; each domain's layers as packages (service, `internal/<d>db`, `<d>http`), with archtest pinning the layout, imports and exported API.
- **ADR-0007, middleware, config and logging:** cross-cutting HTTP concerns in middleware applied once in `main`, typed config in `internal/config`, structured `slog` logs with the request's context.
- **ADR-0008, API contract:** the core's API is protobuf in `proto/`, served by Connect handlers (gRPC and JSON), with buf lint, breaking and stale-code checks.
- **ADR-0009, supply chain:** govulncheck in `task lint`, Renovate update PRs (grouped, with a cooldown), the security repo settings, and the lighter review for weekly dependency PRs.
- **ADR-0010, identity provider:** Keycloak owns login and tokens, `internal/auth` verifies them, and roles never grant access to particular data.
- **ADR-0011, auth decisions:** every proto method says who may call it, `httpmw.Auth` enforces that around the whole API, and services take the owner's ID as a parameter.

## Proposed, not yet confirmed
- **Languages:** Go for the outposts, and a TypeScript BFF.
- **Shape:** the core holds orders, menus and the marketplace ledger. Go outposts for dispatch (geo matching) and location intake.

## Open
- **BFF API style:** GraphQL, tRPC or REST. The core's contract is protobuf whichever the BFF uses (ADR-0008).
- Review the Core/Stretch/Skip ratings as each phase comes up.

## Sessions and where facts live
- **Start of a session:** read the ticket the checked-out branch names, comments included. On `main`, check the open issues on the board instead.
- **Move the ticket on the Projects board**, which doesn't move cards on its own: In Progress when its branch is created, In Review when the PR opens, Done after merge. `gh project item-edit --project-id PVT_kwHOA6PO6s4BvhUV --id <item id> --field-id PVTSSF_lAHOA6PO6s4BvhUVzhthOo4 --single-select-option-id <option>`, with options In Progress `b17539d5`, In Review `69a31941`, Done `381bf089`. The item id comes from `gh project item-list 1 --owner Jpendy`.
- **Each fact has one home.** Issues are logs: a ticket's scope, plus decisions made while working on it, posted as comments when they're made. Closed issues are history and never updated. A decision that outlives its ticket moves into the repo in the same PR, next to what it governs (ADR, skill file, code comment), and the issue comment links to it.

## Working rules
- Before opening any PR, run the brigade-review skill (`.claude/skills/brigade-review/SKILL.md`) on the branch and put its review report in the PR description. Before merge, offer the owner a design walkthrough in the chat, as the skill says.
- Check with the owner before any install or system change.
- Explain non-obvious infra/AWS pieces when they come up.
