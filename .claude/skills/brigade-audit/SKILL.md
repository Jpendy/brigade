---
name: brigade-audit
description: Brigade's audit from ADR-0001. Fresh agents audit the whole repo on main, not a diff, to catch drift that per-PR reviews miss. Two modes. `full` runs every brigade-review lens over the whole repo plus coherence, drift and process lenses, and a judge sorts findings into fixes for this branch and new tickets. `guardrails` builds the enforcement matrix only (every ADR rule → its check → the check's self-test → the speeds it runs at), with gaps marked. Use when ADR-0005 calls for an audit, or when the owner asks for one.
---

# Brigade audit

A review sees one diff. The audit sees the whole repo, so it catches what builds up across PRs: two domains solving one problem two ways, a past decision that later code broke, an ADR that no longer matches the code.

`full` runs at the end of each roadmap phase (the milestone's last ticket) and on demand. `guardrails` runs whenever an ADR changes (brigade-review step 3) and on demand. ADR-0005 §1 sets the principle.

The files in this folder:

- `auditor.md`: how a brigade-review lens runs as an audit lens. It replaces the parts of `reviewer.md` that assume a diff.
- `lens-coherence.md`, `lens-drift.md`, `lens-process.md`: the audit's own lenses.
- `matrix.md`: the `guardrails` mode.
- `judge.md`: how the brigade-review judge runs on audit findings.

The review lenses, `reviewer.md` and the review judge stay in `.claude/skills/brigade-review/`. The audit reuses them and never copies them.

## Before the audit

1. For `full`, or `guardrails` on demand: have an audit ticket and a branch off an up-to-date `main` for it. The lenses read the working tree, so commit or stash any work that isn't part of the audit. When brigade-review calls `guardrails`, it runs on the branch under review.
2. Choose the mode from the request. If none is named, ask the owner.

## Mode `full`

1. **Lenses.** Start all nine at once: one message, one Agent call per lens, `subagent_type: general-purpose`, never `fork`. The six review lenses are `rules`, `simplicity`, `security`, `correctness`, `tests` and `guardrails`; the three audit lenses are `coherence`, `drift` and `process`. Use the lens prompt below, and add nothing to it.
2. **Judge.** Start a fresh `general-purpose` agent with the judge prompt below, and paste the nine reports verbatim.
3. **Act on the decisions.**
   - **Fix now:** fix each one on the audit branch with the judge's fix, or one at least as simple. Don't commit.
   - **Ticket:** draft each one in the ticket template's format (`.github/ISSUE_TEMPLATE/ticket.yml`) and bring the drafts to the owner. Open them only once the owner approves.
4. **Findings comment.** Once the tickets are open, post the judge's decisions as one comment on the audit ticket, with each ticket linked.
5. **PR.** The fixes go through the normal flow: the brigade-review skill on the branch, then the PR. That review is the fixes' check pass, so the audit has none of its own.

## Mode `guardrails`

One fresh `general-purpose` agent with the matrix prompt below. Post its matrix where the caller says: in the PR description when brigade-review runs it for an ADR change, or as a comment on the audit ticket when run on demand. Each gap becomes a ticket draft for the owner, as in `full`. The matrix is not committed: it would go stale with the next check.

### Lens prompt

```
You are an auditor for Brigade, the repo in the current folder, checked out on main or an audit branch off it.
Read and follow .claude/skills/brigade-audit/auditor.md, then <lens file>.
Audit ticket: #<number>.
Do not edit any file, and run nothing that changes the repo, its branches or GitHub.
Return your report in the format reviewer.md gives.
```

The lens file is `.claude/skills/brigade-review/lens-<lens>.md` for a review lens and `.claude/skills/brigade-audit/lens-<lens>.md` for an audit lens.

### Judge prompt

```
You are the judge for a Brigade audit. The repo is in the current folder.
Read and follow .claude/skills/brigade-audit/judge.md.
Audit ticket: #<number>. Lenses run: <list>.
Do not edit any file, and run nothing that changes the repo, its branches or GitHub.

Lens reports, verbatim:
<each report>
```

### Matrix prompt

```
You are a guardrail auditor for Brigade, the repo in the current folder.
Read and follow .claude/skills/brigade-audit/matrix.md.
Do not edit any file, and run nothing that changes the repo, its branches or GitHub.
```

## Why it works this way

- **Reuse, not copies.** The review lenses already say what to look for. Only their input changes, from a diff to the whole repo, so `auditor.md` swaps the input and the lens files stay the single source.
- **Fixes are checked by the normal review.** The audit's fixes land in a PR, and every PR gets the brigade-review skill. A second check pass inside the audit would repeat it.
- **Big findings become tickets, not audit-branch work.** A whole-repo audit can find more than one PR should hold. The owner approves each ticket, so the audit can't grow the roadmap on its own.
- **One agent per lens reads the whole repo.** That fits while the repo is small. Revisit when a lens can't read its scope in full: split the per-domain lenses (simplicity, security, correctness, tests) by domain and outpost, and give the cross-cutting ones (coherence, drift, process, guardrails) the rules, the configs and one file of each kind per domain. The judge still sees every report.
- **The matrix is output, not a file.** Committed, it would be a second home for facts the ADRs and configs already hold, and it would drift.
