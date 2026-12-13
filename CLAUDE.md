# Brigade

A food delivery platform (DoorDash / Uber Eats style) built as a **citadel**: one core service plus a few outpost services. Two goals:
1. Learn system design by building each concept for real, one at a time.
2. Be a public showcase of backend and architecture skill for interviews.

The plan, every pattern's rating and the tooling order are in `docs/roadmap.md`. That file is the source of truth for scope and order.

## Decided
- **Domain:** food delivery. Customers, restaurants and couriers.
- **Name:** Brigade, after the kitchen brigade system: a head chef plus stations, each owning one job.
- **Public repo**, guardrails included.
- **Method, "earn every pattern":** show the problem first (load test or injected fault) → build the fix → measure before and after → write an ADR → add a guardrail where one fits. Small items just get an ADR line.
- **Start small:** the first slice is a menu plus placing an order. Iterate from there.
- **Real enterprise tooling**, each tool added in the phase that needs it (see the roadmap). The cheap ones (Docker Compose, CI, lint, migrations) come on day one.
- **Core service:** Go, binary `cmd/brigade` (#4).
- **Gateway:** Envoy Gateway on the Kubernetes Gateway API, not ingress-nginx (retired 2026).
- **Environments:**
  - Local: kind on Docker Desktop (WSL2)
  - Always-on demo: Oracle Cloud Always Free (Hetzner + k3s as fallback)
  - AWS EKS via Terraform: ephemeral, built for a session and destroyed after
  - The app depends only on Kubernetes, the S3 API and Postgres. Only the infra layer differs per cloud. Images are multi-arch (arm64 + amd64).

## Decision records
ADRs live in `docs/adr/` and are the source of truth for how we work and why. Read the relevant ADR before acting; don't restate ADR content here.
- **ADR-0001, how we build:** Claude writes most of the code, and the owner decides and can defend every design choice; only Learn-tier code is reviewed line by line. Every ticket gets a tier (Learn / Claude). PRs say what Claude is unsure about. A fresh AI review comes first, then pre-merge questions for the owner, and only the owner merges. Guardrails use one config per check at every speed, and only CI enforces. Each behavior is tested at the lowest level that can catch it.
- **ADR-0002, data access:** pgx + sqlc (SQL-first). The core splits into domains by capability; each owns a Postgres schema and its generated db package, which only it may import. IDs are UUIDv7, money is integer cents, every migration sets lock and statement timeouts (squawk enforces it where a statement locks an existing table).
- **ADR-0003, domain structure:** each domain is one package with three layers: transport (`handler.go`: decoding, shape checks, status codes), service (`service.go`: business rules and transactions, plain Go types only) and repository (the sqlc package, used only by the service). depguard and an architecture test enforce it.

## Proposed, not yet confirmed
- **Languages:** Go for the outposts, and a TypeScript GraphQL BFF.
- **Shape:** the core holds orders, menus and the marketplace ledger. Go outposts for dispatch (geo matching) and location intake.
- **First AWS deploy:** at the end of phase 1 (walking skeleton).

## Open
- Review the Core/Stretch/Skip ratings as each phase comes up.

## Sessions and where facts live
- **Start of a session:** check the open issues on the board, then read the one in progress, comments included.
- **Each fact has one home.** Issues are logs: a ticket's scope, plus decisions made while working on it, posted as comments when they're made. Closed issues are history and never updated. A decision that outlives its ticket moves into the repo in the same PR, next to what it governs (ADR, skill file, code comment), and the issue comment links to it.

## Working rules
- Before opening any PR, run the brigade-review skill (`.claude/skills/brigade-review/SKILL.md`) on the branch and put its review report in the PR description. Ask the pre-merge questions in the chat, not in the PR.
- Check with the owner before any install or system change.
- Explain unfamiliar infra/AWS pieces when they come up; the owner asked for help filling gaps.
- Every boundary gets a contract check in the phase where it first appears: GraphQL breaking changes, `buf breaking`, a schema registry, migration lint.
