# ADR-0004: How decisions are recorded

- **Status:** Accepted
- **Date:** 2026-12-14
- **Deciders:** Jake (owner), with Claude

## Context

ADRs are meant to be a history: each one says what was decided, when and why. Until now every PR that changed a decision rewrote the ADR's body to the current truth and logged an amendment at the bottom. The first audit (#29) then added "Enforced / Not enforced" lists to each ADR, with ticket numbers that change every few PRs. The result is that a reader of an old ADR can't tell which lines were decided on its date, which came later, and which are already stale.

Two kinds of fact were sharing one file. A decision is fixed once made. Enforcement status (which rules have a check, which are review-only, which ticket adds the next check) changes with nearly every guardrail PR.

## Decision

### 1. An accepted ADR's decision is never edited
- An ADR may change freely while its PR is open. Once merged it is Accepted, and its body (everything above `## Amendments`) stays as written.
- **A changed decision gets a new ADR.** The new ADR says which one it changes and how. The old one's status line points to it: `Superseded by ADR-000N` when the whole decision is replaced, `Amended by ADR-000N` when part of it is. The status line is the only part of an accepted ADR's body that changes.
- **Small corrections are a dated amendment** appended under `## Amendments`: a wrong path, a broken link, a clarification that changes no rule. An amendment never changes a decision; that needs a new ADR.

### 2. Enforcement status lives in `docs/guardrails.md`
- ADR-0001 §2 requires every ADR rule to have a check or a recorded reason why not. The reasons, and the tickets that will add the missing checks, live in one committed file, `docs/guardrails.md`. ADRs no longer carry Enforced or Not enforced lists.
- The file lists the guardrail layers built so far, and only the rules **without** a check: the rule, the ADR section that states it, why it has no check, and the ticket that will add one if any. A rule with a check isn't listed: the check's config is its home and names the ADR it enforces.
- A PR that adds a check deletes its rule's entry in the same PR. A PR that adds a rule without a check adds an entry.
- **Rejected: the brigade-audit `guardrails` matrix as the home.** The matrix is generated output and isn't committed. A "no check, because…" entry is an owner decision with a reason, and generated output can't hold a decision.
- **Rejected: a committed table of every rule, enforced and not.** The enforced half repeats what the configs say, and it would go stale with each new check, the same reason the matrix isn't committed.
- **Rejected: keeping the lists in the ADRs as the one living section.** Half-frozen documents are the problem this ADR fixes.

### 3. The transition
The PR for this ADR (#37) is the last one that edits accepted ADR bodies. It moves the Enforcement and Not enforced lists of ADR-0001 to ADR-0003, ADR-0001's built-or-not notes and its layers line into `docs/guardrails.md`, rewords ADR-0003 §1's pointer to the guardrails it named, points ADR-0001's guardrail and revisit sections here, and gives ADR-0001 to ADR-0003 the `Amended by ADR-0004` status line. Their earlier amendments, which rewrote bodies, stay as they are.

## Consequences

**Positive**
- An ADR reads as what was decided on its date. To find the current decision, follow the status line.
- Enforcement status has one home that changes freely, so ADRs stop churning with each guardrail PR.

**Negative**
- The current rule set is spread over a chain of ADRs; a reader follows status lines to assemble it.
- `docs/guardrails.md` lists exceptions only. Seeing every enforced rule at a glance needs the `guardrails` matrix or the configs, until rule IDs land (#41).
- An entry left behind when its check lands is stale until a review or the matrix catches it.

## Amendments
- **2026-12-16:** Options considered, recorded for the docs site (#23). Taken from this ADR's text and the ticket #37.
    - **Keep rewriting ADR bodies to the current truth, with an amendment log.** Rejected: a reader of an old ADR can't tell which lines were decided on its date and which came later (Context, #37).
    - **The brigade-audit `guardrails` matrix as the home for enforcement status.** Rejected: it is generated and not committed, and a "no check, because…" entry is an owner decision with a reason.
    - **A committed table of every rule, enforced and not.** Rejected: the enforced half repeats the configs and goes stale with each new check.
    - **Keeping the lists in the ADRs as their one living section.** Rejected: half-frozen documents are the problem this ADR fixes.
