# ADR-0001: How we build: work split, review loop and guardrail layers

- **Status:** Accepted. Amended by ADR-0004, ADR-0005, ADR-0006
- **Date:** 2026-12-11
- **Deciders:** Jake (owner), with Claude

## Context

Brigade is built by one engineer working with an AI coding agent (Claude). Two goals pull against each other:

1. **Speed.** If the owner types every line, the project moves too slowly to cover the roadmap.
2. **Understanding and reliability.** A human who owns the code has to be able to explain the design and every decision behind it, and the system has to stay correct as it grows.

This is the same tension most teams now face: AI writes much of the code, the business wants to ship quickly, and the product still has to be reliable. Two observations shape the decision:

- **Speed and stability are not a straight tradeoff.** The DORA research (Google's long-running study of software delivery) finds that teams that deploy more often also tend to have lower change failure rates. What drives both is small batches, fast feedback and cheap rollback, not more gates before merge.
- **AI-written code has its own failure modes.**
  - Understanding fades quietly when a human only skims diffs.
  - A reviewer from the same session as the writer shares the writer's blind spots.
  - When a check fails, the cheapest fix for the agent is often to weaken the check: suppress a lint rule, skip a test, or write a test that asserts nothing.

## Decision

### 1. Work split and review loop

Each piece of work follows the same flow:

1. **Ticket.** Claude drafts the goal, acceptance criteria, out-of-scope items and the tier (below). The owner edits and approves it.
2. **Design note,** for non-trivial tickets only. Claude proposes the options, a pick and the reasons. The owner pushes back, and both agree before any code is written.
3. **Build,** on a branch, in small commits. One ticket, one PR, one concern: small enough that one review covers it and the owner can follow every decision in it. Every piece of code has one tier, set on the ticket:

   | Tier | Who writes it | Review depth | Typical contents |
   |---|---|---|---|
   | **Owner** | The owner types it, or sketches an approach first and compares it with Claude's | Line by line | The first instance of each pattern, ledger and money logic |
   | **Claude** | Claude | Decisions: the ticket, the design note, anything the review sends to the owner, the review report and the pre-merge questions | Business logic, handlers, SQL, tests, config, CI YAML, generated code, Dockerfiles, Helm |

4. **Pull request description:** what changed and why, the non-obvious parts, **what Claude is unsure about**, and how it was tested. The "unsure" section shows the reviewer where to spend attention.
5. **Review.** First a fresh AI review that did not write the code (the brigade-review skill, `.claude/skills/brigade-review/`), then the owner. Before merging, Claude asks the owner two or three pointed questions about the change. Any question the owner can't answer gets discussed before merging.
6. **Merge.** Only the owner merges. Claude never does.

**Understanding-gap list.** Claude-tier pieces the owner can't yet explain go on a list outside the repo, to be worked through later. This keeps skimming from quietly turning into code no one can explain.

**Audit.** A review sees one diff, so drift across PRs needs a whole-repo check: the brigade-audit skill (`.claude/skills/brigade-audit/`), run by fresh agents. Its `full` mode runs at the end of each roadmap phase and on demand. Its `guardrails` mode, the enforcement matrix alone, runs whenever an ADR changes and on demand. Small findings are fixed in the audit's PR; bigger ones become tickets the owner approves.

### 2. Guardrail layers

**One config per check, run at every speed.** Each check has a single configuration and runs at every layer, so the layers can never disagree:

| Layer | Feedback time | Role |
|---|---|---|
| Editor / language server | Instant | Fast feedback |
| Claude hooks | Seconds, inside the agent loop | Fast feedback for the agent |
| Git hooks | Before each commit | Fast feedback, skippable |
| **CI** | Minutes | **The only layer that enforces** |

Branch protection on `main` requires CI to pass before anything merges. The local layers exist to make feedback fast, and CI is where rules are actually enforced.

**What the layers check:**

- **Types and linters:** the Go compiler and golangci-lint, plus TypeScript in strict mode where TypeScript appears.
- **Architecture tests:** enforced import rules between packages, from the moment a second package exists.
- **Generated code at the database boundary:** sqlc generates typed Go from SQL, so a query that doesn't match the schema fails at compile time.
- **Contract checks** at each boundary, in the phase where that boundary first appears: migration lint, `buf breaking` for gRPC, a schema registry for Kafka, and breaking-change checks for GraphQL.
- **Tests:** see section 3.
- **Supply chain:** dependency and secret scanning, GitHub Actions pinned to commit SHAs, and signed images.
- **Production, the last layer:** SLOs (service-level objectives), alerts, canary releases, feature flags and rollback. Not every bug can be caught before merge, so a bad deploy must be cheap to detect and undo.

**Every rule gets a guardrail.** Every rule an ADR sets is enforced by a check in its cheapest generic form, unless no reasonable check exists. Those rules are listed with a reason in `docs/guardrails.md` (ADR-0004). Every check we write ourselves (architecture tests, scripts) has a committed self-test proving it fires on a known violation, so a check that stops firing turns CI red. A third-party tool (golangci-lint, squawk) is tested by its maintainers; a change to its config gets a break test shown in the PR instead.

**Guardrails protect themselves:**

- A guardrail-change flag: CI labels and annotates any PR that changes a guardrail file (linters, CI workflows, architecture rules, hooks), so the owner sees it before merging. CODEOWNERS was skipped: GitHub doesn't let a sole owner approve their own PR, so a required code-owner review would block every guardrail change. Revisit when a second maintainer joins.
- Suppressions are rejected unless they give a reason: `//nolint` by nolintlint, skipped tests by an architecture test.
- Mutation testing to catch tests that check nothing. It breaks the code on purpose and verifies that some test fails.

Each tool arrives in the roadmap phase that needs it (see `docs/roadmap.md`).

### 3. Test layers

**Test each behavior at the lowest level that can catch it.** A higher level covers only what lower levels can't, so the same behavior isn't tested again and again.

| Level | Covers | Doesn't cover |
|---|---|---|
| **Unit** | Pure logic: domain rules, state machines, money math | Anything that needs I/O |
| **Integration** | One service against real infrastructure: SQL, migrations, transactions, queues. Uses real Postgres via testcontainers (throwaway Docker containers for tests), not a mocked database | Rules already proven at the unit level |
| **Contract** | The agreements between services and clients (see section 2) | Internal behavior |
| **End-to-end** | A few critical journeys only, such as placing an order | Edge cases, which belong lower down |

Mocking the database is avoided because mocked database tests tend to pass while the real SQL is broken.

## Consequences

**Positive**

- Faster than the owner typing everything, while the owner still decides every design question and types every Owner-tier line.
- Understanding is tested before each merge, not assumed.
- One config per check means the local layers and CI never disagree.
- The agent can't quietly weaken a guardrail to get past it.
- The review and guardrail system lives in the repo, where anyone can read it and see it run.

**Negative**

- Pre-merge questions and design notes add friction to every pull request.
- Owner-tier work is slow on purpose.
- Claude-tier code isn't read line by line, so a bug that both the AI review and the pre-merge questions miss reaches `main` unread.
- Integration tests with real containers are slower than mocked tests, and CI needs Docker.
- Mutation testing is slow, so it may run nightly or only on changed packages rather than on every push.

**Revisit**

The process is expected to change as experience shows what works. How a change is recorded is ADR-0004.

## Amendments

- **2026-12-11:** Step 3 now states the PR scope rule: one ticket, one PR, one concern, small enough to read and understand every line. It was implied before (small commits, small diffs) but never stated for the PR itself.
- **2026-12-11:** The owner no longer reviews the old Own tier (Claude-written code) line by line. The owner's review is the decisions (the ticket, the design note, anything the review sends to the owner) plus the review report and the pre-merge questions; the Owner tier stays line by line. Reading every line of AI-written code doesn't scale, and trust now comes from the tested review skill and the guardrails. Step 3's scope rule, the Own row, Context point 2 and the first positive consequence changed to match (#8, decided on PR #7).
- **2026-12-11:** Architecture tests start when a second package exists, not from the first commit: with one package there is no import rule to enforce (#4).
- **2026-12-11:** Own and Trust merge into one Claude tier. After the amendment above they got the same owner review, so two names only added a concept. Two tiers remain: Owner and Claude. The tier table, the understanding-gap list and the negative consequence changed to match (#10).
- **2026-12-13:** Section 2 now says every ADR rule gets a guardrail in its cheapest generic form or a "Not enforced" entry with a reason, and every check we write ourselves gets a committed self-test (a third-party tool's config change gets a break test in its PR). A pattern only review catches isn't enforced, and custom check code proven only by a manual break test can stop firing unnoticed. The review skill gained a test lens and a guardrail lens to check both (#28).
- **2026-12-13:** Section 1 adds the audit. Per-PR reviews miss drift that builds up across PRs, so a whole-repo audit runs at each phase boundary (`full`) and whenever an ADR changes (`guardrails`) (#29).
- **2026-12-13:** Section 2 now says which guardrails exist and when the rest arrive, found by the first audit (#29). CODEOWNERS is replaced by a guardrail-change flag in CI, since a sole owner can't approve their own PRs (decided on PR #11, never recorded until now). Mutation testing arrives in P2 with the ledger. Signed images and git hooks are undecided. A "Not enforced" list now covers the rest of this ADR's rules.
- **2026-12-14:** Section 2's Not enforced list, its built-or-not notes and ticket numbers moved to `docs/guardrails.md`, and Revisit points to ADR-0004 (ADR-0004, #37).
- **2026-12-16:** Options considered, recorded for the docs site (#23). Taken from this ADR's own Context and Decision; PR #1 records no others.
    - **The owner types every line.** Rejected: too slow to cover the roadmap (Context, goal 1).
    - **Claude writes everything and the owner skims the diffs.** Rejected: understanding fades quietly when a human only skims diffs, and no one can then explain or change the design safely (Context).
    - **More gates before merge, for reliability.** Rejected: DORA finds speed and stability come together from small batches, fast feedback and cheap rollback, not more gates (Context).
    - **Review by the session that wrote the code.** Rejected: it shares the writer's blind spots, so a fresh reviewer goes first (Context; §1 step 5).
    - **Local hooks as the enforcing layer.** Rejected: hooks can be skipped, so they give fast feedback and only CI enforces (§2).
    - **CODEOWNERS on guardrail files.** Rejected: a sole owner can't approve their own PR, so it would block every guardrail change; the guardrail-change flag instead (§2).
    - **A mocked database in tests.** Rejected: mocked tests pass while the real SQL is broken; real Postgres in containers instead (§3).
