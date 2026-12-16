# ADR-0005: Process principles in the ADR, procedure in the skills

- **Status:** Accepted
- **Date:** 2026-12-15
- **Deciders:** Jake (owner), with Claude

## Context

ADR-0001 §1 mixes decisions with step-by-step procedure, such as "Claude asks the owner two or three pointed questions" before merging. Since ADR-0004, each of those details can only change through a new ADR. #52 found that out when it tried to reshape the pre-merge questions. Many of these details are about how this one owner likes to work, not about the app or the team's architecture, so an ADR is the wrong home for them.

The pre-merge questions themselves didn't earn their place. They arrived seconds after Claude wrote the code and quizzed the owner on implementation details, often about a tool the owner hadn't used, and the owner skipped them on PRs #30, #40 and #53. The learning-debt list tracks understanding in the same way, and it lives outside the repo, where nothing checks it.

ADR-0001 §2 also disagrees with practice. It says a third-party tool's config change gets a break test shown in the PR, not a committed test. #43 committed one anyway (`TestForbidigoFlagsPoolFixture`), because it was cheap and keeps the config honest in CI.

## Decision

### 1. ADR-0001 §1 becomes these principles
This replaces ADR-0001 §1 (steps 1 to 6, the learning-debt list and the audit paragraph). The tier table stays, except that the Claude tier's review no longer includes pre-merge questions.

- **Every piece of work starts as a ticket** with a goal, acceptance criteria, what's out of scope and a tier. The owner approves it.
- **Non-trivial tickets get a design note** that the owner and Claude agree before any code is written.
- **One ticket, one PR, one concern,** small enough for one review to cover.
- **A fresh AI review comes before the owner's.** It runs in agents that didn't write the code, so they don't share the writer's blind spots.
- **Only the owner merges.** Claude never does.
- **A whole-repo audit** catches drift that per-PR reviews miss. It runs at the end of each roadmap phase and whenever an ADR changes.

**Procedure lives in the skill that runs it.** The PR description's sections, the review's passes, its report layout and what the owner is asked before merging are in `.claude/skills/brigade-review/`. The audit's modes and how each one runs are in `.claude/skills/brigade-audit/`. A skill can change in any PR without a new ADR, as long as it still meets the principles above.

### 2. No pre-merge questions and no learning-debt list
- The pre-merge questions are dropped. So are ADR-0001's consequence "Understanding is tested before each merge" and the learning-debt list.
- Instead, the review report explains the tricky parts in plain language, and before merging Claude offers the owner a design walkthrough or conversation about the PR. The owner decides how far to go into each change. The details are in the brigade-review skill.

### 3. Third-party tool configs may carry a committed self-test
This amends ADR-0001 §2. A change to a third-party tool's config (golangci-lint, squawk) needs at least a break test shown in the PR. Where a committed self-test is cheap, as on #43, it is added too, so CI goes red if the config stops matching.

## Consequences

**Positive**
- Process details can change in a skill PR without a new ADR.
- Every PR skips a quiz that taught nothing, and the owner still gets a plain-language explanation and a walkthrough when they want one.
- ADR-0001 §2 now matches practice.

**Negative**
- Nothing checks that the owner understands a Claude-tier change. A bug that the AI review misses, and the owner doesn't ask about, reaches `main` unread. The guardrails and tests are what catch it.
- The process now spans an ADR and two skills, so a reader follows the pointers to see how a PR actually runs.

## Amendments
- **2026-12-16:** Options considered, recorded for the docs site (#23). Taken from this ADR's Context and the tickets #52 and #54.
    - **Keep the step-by-step procedure in ADR-0001 §1.** Rejected: since ADR-0004 every detail could change only through a new ADR, as #52 found, and many details are about how this owner works, not the architecture.
    - **Keep the pre-merge questions, reshaped** (#52's attempt). Rejected: they quizzed the owner on implementation details seconds after the code was written and were skipped on PRs #30, #40 and #53; one offer of a design walkthrough instead (#54).
    - **Keep the learning-debt list.** Rejected: it lives outside the repo, where nothing checks it.
    - **Third-party tool configs get a break test only, never a committed test** (ADR-0001 §2 as written). Rejected where a committed self-test is cheap, as #43 showed.
