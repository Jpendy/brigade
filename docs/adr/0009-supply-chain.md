# ADR-0009: Supply-chain checks: govulncheck, Renovate and repo settings

- **Status:** Accepted
- **Date:** 2026-12-18
- **Deciders:** Jake (owner), with Claude

## Context

ADR-0001 §2 lists the supply-chain layer: dependency and secret scanning, GitHub Actions pinned to commit SHAs, and signed images. Before this ADR, only the pinning existed. Nothing failed the build on a known vulnerability, and dependencies moved only when someone bumped them by hand. The dependency list is still short, and auth (#22) is next, so this is the cheap time to start. #26 has the design note, which a fresh agent reviewed before it was agreed. The first `govulncheck` run found two vulnerabilities on `main`, in modules that testcontainers pulls in. This PR fixes them.

## Decision

### 1. Known vulnerabilities fail the build
- `task lint:vuln` runs `govulncheck ./...`, and `task lint` runs it, locally and in CI. govulncheck is pinned in `mise.toml`.
- It fails only when our code calls a vulnerable function. That covers a module, or the standard library of the Go that `mise.toml` pins. Test-only modules aren't scanned.
- Between PRs, GitHub's Dependabot alerts read `go.mod`, test-only modules included. They are alerts only: Dependabot opens no PRs. Renovate turns each alert into a fix PR at once, with no schedule or cooldown.

### 2. Renovate opens the dependency update PRs
- Renovate's config is `.github/renovate.json`. It covers Go modules, GitHub Actions (kept pinned to digests), every tool in `mise.toml`, the docs images pinned by digest in `Taskfile.yml`, `PG_VERSION`, and the mise version that `mise-action` installs. A `# renovate:` comment marks each of the last two.
- **Grouping:**
  - Minor and patch updates come in one PR a week, after a 3-day cooldown, so a release pulled soon after publishing never reaches us.
  - Each major update gets a PR of its own.
  - Code generators and their runtimes come as one group: sqlc, and protobuf and connect together with their `protoc-gen` plugins. They change the generated code, so they need `task generate`.
- **Go:** Renovate updates Go in `mise.toml` as soon as a release is out, with no schedule or cooldown. A Go security release turns govulncheck red on the standard library, so the fix can't wait a week. Renovate leaves the `go` line in `go.mod` alone: it is the minimum Go the module needs, and it is raised by hand on a minor Go release.

### 3. How a dependency PR is reviewed
**This amends ADR-0005 §1** ("every piece of work starts as a ticket"; "a fresh AI review comes before the owner's").
- Renovate's weekly minor and patch PR needs no ticket and no brigade-review. The owner merges it once CI is green and the release notes have been read.
- The Go PR and Renovate's security-fix PRs are handled the same way, since they exist to land fast, unless they need code changes.
- A major update, the code-generator group, and any update that needs code changes get a ticket and the full brigade-review, like any other change.
- The brigade-review skill holds the procedure.

### 4. Repo settings
- Secret scanning and push protection are on.
- So are the dependency graph and Dependabot alerts, and `sha_pinning_required`: an Action that isn't pinned to a full commit SHA can't run.
- These are settings, not files. `docs/guardrails.md` lists them, with the commands that read them.

### 5. Guardrails
- The guardrail-change flag marks any PR that changes Renovate's config, under every file name Renovate reads.
- govulncheck is a third-party tool, so it gets a break test in the PR (ADR-0005 §3). On #26 it was the two real vulnerabilities on `main`. A committed self-test would need a vulnerable module in the repo, and that module would trip the alerts.
- depguard's `pgx-only` rule also denies `github.com/jackc/pgx/v5/stdlib`, pgx's adapter for `database/sql` (ADR-0002 §1), and its fixture proves it.

### 6. Later
Container image scanning (Trivy) joins in phase 1, with the first images. It will be a `task` step after `build`, and Renovate's Dockerfile support will update the base images. SBOMs come at the same time. Signed images have no phase yet.

## Options considered
- **Dependabot for updates.** Rejected: it has no support for `mise.toml`, where every tool version lives. Its PRs also get only Dependabot secrets, so CI's Docker Hub login would need its own copies of the secrets.
- **One weekly group for every minor and patch update, code generators included.** Rejected: an update to sqlc or protoc-gen-go makes the committed generated code stale. Renovate can't run `task generate`, so the whole weekly PR would go red.
- **Renovate updating `go.mod`'s `go` line with Go.** Rejected: that line is the module's minimum Go, not the build version, and raising it on every patch release forces it on every importer.
- **A committed self-test for govulncheck, using a fake advisory database in `testdata`.** Rejected: it tests a third-party tool, in several files of govulncheck's database format, at more cost than it is worth. The break test in the PR meets ADR-0005 §3.
- **A weekly scheduled CI run of govulncheck on `main`.** Rejected for now: Go updates arrive as soon as they're out, and Dependabot alerts cover our modules between PRs.

## Consequences

**Positive**
- A known vulnerability in code we call fails the build, locally and in CI.
- Updates arrive as a few grouped PRs a week, not one PR per dependency, and the 3-day cooldown keeps out releases that are pulled soon after publishing.
- Every pinned version, from Go modules to Docker digests, has an update path.

**Negative**
- **Lighter review for the weekly PR.** It gets CI and the owner's reading of the release notes, not an AI review. A bad patch release that passes CI can reach `main`.
- **Network dependence.** govulncheck needs the network, like the breaking check, so `task lint` fails offline.
- **A third-party app.** Renovate runs as a GitHub app with write access to the repo.
- **Go upgrades by hand.** A new Go release can still need a manual change to `go.mod`.
