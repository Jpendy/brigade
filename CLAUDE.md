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
- **Gateway:** Envoy Gateway on the Kubernetes Gateway API, not ingress-nginx (retired 2026).
- **Environments:**
  - Local: kind on Docker Desktop (WSL2)
  - Always-on demo: Oracle Cloud Always Free (Hetzner + k3s as fallback)
  - AWS EKS via Terraform: ephemeral, built for a session and destroyed after
  - The app depends only on Kubernetes, the S3 API and Postgres. Only the infra layer differs per cloud. Images are multi-arch (arm64 + amd64).

## How we work (decided 2026-12-11, will be adjusted as we go)
Like a job: Claude writes most of the code for speed, and the owner must understand all of it well enough to defend any line in an interview.
1. **Ticket:** Claude drafts the goal, acceptance criteria, out-of-scope items and the tier (below). The owner edits and approves it.
2. **Design note** (non-trivial tickets only): Claude proposes the options, a pick and the reasons. The owner pushes back, and both agree before any code is written.
3. **Build** on a branch, in small commits. Each piece of code has one tier:
   - **Learn:** the owner types it (or sketches an approach and compares it with Claude's). This covers the first instance of each pattern, plus ledger and money logic. Reviewed line by line.
   - **Own:** Claude writes it, the owner reviews every line. Business logic, handlers, SQL, tests.
   - **Trust:** Claude writes it, the owner skims with Claude's walkthrough. Config, CI YAML, generated code, Dockerfiles, Helm.
4. **PR description:** what changed and why, the non-obvious parts, **what Claude is unsure about**, and how it was tested.
5. **Review:** first a fresh AI reviewer that didn't write the code, then the owner. Before merging, Claude asks the owner 2–3 pointed questions about the change; any the owner can't answer get discussed before merging.
6. **Merge:** only the owner merges, never Claude.
- **Learning-debt list:** Trust-tier pieces the owner skimmed without fully understanding go on a private list (outside the repo), to be worked through later.

## Guardrail and test layers (decided 2026-12-11)
- **One config per check, run at every speed:** editor/language server → Claude hooks → git hooks → CI. The local layers exist to make feedback fast. **Only CI enforces**, and branch protection requires CI to pass before merging to main.
- **Layers:** types and linters, architecture tests (enforced import rules between packages, from the first commit), generated code at the database boundary (sqlc), contract checks at each boundary, unit / integration / e2e tests, supply-chain checks (dependency and secret scanning, pinned Actions, signed images), and production as the last layer (SLOs, alerts, canary, feature flags, rollback).
- **Tests:** test each behavior at the lowest level that can catch it. Higher levels cover only what lower ones can't (wiring, real infrastructure, contracts between services). Integration tests use real Postgres via testcontainers rather than a mocked database. Only a few e2e tests, for critical journeys like placing an order.
- **Guardrails protect themselves:** CODEOWNERS on guardrail config, suppressions (`//nolint`, skipped tests) rejected unless they give a reason, mutation testing to catch tests that check nothing.
- Each tool arrives in the roadmap phase that needs it.

## Proposed, not yet confirmed
- **Languages:** Go for the core and the outposts, and a TypeScript GraphQL BFF.
- **Shape:** the core holds orders, menus and the marketplace ledger. Go outposts for dispatch (geo matching) and location intake.
- **First AWS deploy:** at the end of phase 1 (walking skeleton).

## Open
- Review the Core/Stretch/Skip ratings as each phase comes up.
- git init, the GitHub repo and the license.

## Working rules
- Check with the owner before any install or system change.
- Explain unfamiliar infra/AWS pieces when they come up; the owner asked for help filling gaps.
- Every boundary gets a contract check in the phase where it first appears: GraphQL breaking changes, `buf breaking`, a schema registry, migration lint.
