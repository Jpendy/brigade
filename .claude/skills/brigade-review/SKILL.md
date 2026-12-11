---
name: brigade-review
description: Brigade's review loop from ADR-0001. Before a PR is opened, fresh reviewer agents (lenses) review the whole branch against main, a fresh judge decides what gets fixed, and the loop repeats for up to 3 fixing rounds, getting stricter each round. Produces the loop report and pre-merge questions for the PR description. Use before opening any PR on Brigade, or when the owner asks for a review of the branch.
---

# Brigade review

Run this on the current branch before its PR is opened. Claude runs it when the owner asks. The loop never merges; only the owner does.

The files in this folder:

- `reviewer.md`: rules every lens follows (what to read, evidence, levels, finding format).
- `lens-rules.md`, `lens-simplicity.md`, `lens-security.md`, `lens-correctness.md`: one per lens.
- `judge.md`: dedupes the lens findings and decides what gets fixed.

The review never commits. "The change" is the working tree against the point where the branch left its base, committed or not: `git diff --merge-base <base>`, plus the untracked files from `git ls-files --others --exclude-standard`. The base is `main`. Only the skill's own break tests use another branch as the base, so the diff holds just the test change.

## Before round 1

1. Know the ticket number, from the session or the branch name. If neither gives it, ask the owner.
2. Record the starting size: `git diff --merge-base <base> --shortstat`.
3. Choose the lenses from `git diff --merge-base <base> --name-only` and the untracked files. If any changed file is program code (Go, TypeScript, SQL, proto, GraphQL schema, shell or PowerShell scripts), run all four. If the change is only docs and config (Markdown, YAML, JSON, TOML, Dockerfiles and the like), run only rules and simplicity.

## Each round

Rounds 1 to 3 can fix; the judge decides what each round fixes (`judge.md`, step 5).

1. **Lenses.** Start every chosen lens at once: one message, one Agent call per lens, `subagent_type: general-purpose`. Never use `fork`, which would carry over the writer's context. The prompt is exactly the lens prompt below. Add no summary of the change, no reasoning and no reassurance.
2. **Judge.** Start a fresh `general-purpose` agent with the judge prompt below. Paste the lens reports and the earlier judge decisions verbatim: don't filter, merge or reword them.
3. **Act on the judge's decisions.**
   - **To owner:** bring it to the owner as a design note or a drafted ticket. It may block the merge.
   - **Fix now:** fix each one with the judge's fix, or one at least as simple. Fix nothing else, and don't commit. If a fix turns out to be large (as `reviewer.md` defines it) or would weaken a guardrail, it becomes "to owner" instead.
   - **Rejected, deferred and notes:** these go in the report and are not fixed.
4. **Next.** This is the only stop rule.
   - If the round fixed nothing, or was the review-only round, the loop is done.
   - If it fixed something and either sent a finding to the owner or was round 3, run one review-only round, then stop.
   - Otherwise run the next round on the whole branch. Its reviewers see the fixes along with everything else.

**Review-only round:** fresh lenses and judge with `Round: review-only`. The judge fixes nothing in it (`judge.md`, step 5), so the loop always ends with a review that fixes nothing.

### Lens prompt

```
You are a reviewer for Brigade, the repo in the current folder. The branch under review is checked out.
Read and follow .claude/skills/brigade-review/reviewer.md and .claude/skills/brigade-review/lens-<lens>.md.
Ticket: #<number>. Base: <base>. Round: <N>.
Do not edit any file, and run nothing that changes the repo, its branches or GitHub.
Return your report in the format reviewer.md gives.
```

### Judge prompt

```
You are the judge for a Brigade review round. The repo is in the current folder, with the branch under review checked out.
Read and follow .claude/skills/brigade-review/judge.md.
Ticket: #<number>. Base: <base>. Round: <N, or review-only>. Lenses run: <list>.
Do not edit any file, and run nothing that changes the repo, its branches or GitHub.

Lens reports, verbatim:
<each report>

Earlier judge decisions, verbatim:
<each earlier round's decisions, or "none">
```

## Report

Put this in the PR description, under the ADR-0001 sections (what changed and why, the non-obvious parts, what Claude is unsure about, how it was tested).

```
## Review loop
Lenses: <list>. Rounds: <n> (<n> fixing, review-only: yes/no).

### Round <N>
- Fixed: <judge ID> <level>: <finding> → <fix>
- To owner: <finding>, why
- Rejected: <finding>, reason
- Deferred (should-fix after round 1): <finding>
- Notes: <finding>

Diff growth from fixes: <start shortstat> → <end shortstat>.
Not verified: <merged list from the judges>

## Pre-merge questions
1. ...
```

Use the last judge's pre-merge questions. A round with zero findings is reported as "no findings", which is a normal, good result. The loop's fixes stay uncommitted, so the owner sees them next to the report and decides when to commit.

## Why it works this way

- **Fresh agents with none of the writer's reasoning.** A reviewer from the writer's session shares its blind spots (ADR-0001). The writer passes only file paths, the ticket number and the round, so nothing it believes about the change reaches the reviewers.
- **Lenses read the repo, not just a diff.** They run in the repo with the branch checked out and must read whole files and what depends on them. The diff only tells them where to start.
- **The review never commits.** The diff covers the working tree, committed or not, so it always matches the files on disk. The fixes stay uncommitted, and the owner decides when to commit them. The report's judge IDs map each fix to its finding, so the review needs no commit per round.
- **One editor at a time.** Nothing else may edit files while a review runs, because the lenses read the live working tree.
- **Three levels set by harm, not a 1–5 severity scale.** AI reviewers calibrate a 1–5 scale poorly, and the middle becomes a dumping ground. Blocker, should fix and note are each defined by what goes wrong.
- **No final AI review on the PR in GitHub Actions.** The owner is the independent reviewer here. Revisit if a PR reaches the owner without a real loop report, or a bad change gets through the loop.
- **Not "reject fixes more complex than the risk."** That rule would drop real blockers whenever their fix is big. Instead, harm decides *whether* to fix, and complexity decides *how* and *where*: a blocker with a large fix goes to the owner instead of being dropped or forced into this PR.
- **Stricter rounds, then a review-only round.** Fix loops drift: each round finds something new, and the code piles up guards. Only blockers get fixed after round 1, fixing stops after round 3, and the last review fixes nothing, so every fix is reviewed and the loop can't run away.
