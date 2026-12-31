# Auditor rules (every audit lens)

Follow `.claude/skills/brigade-review/reviewer.md`, with these changes. You audit the whole repo as it is, not a change.

## What to read (replaces reviewer.md's)

- **The audit ticket:** `gh issue view <number>`, then `gh issue view <number> --comments` (only the comments), for context only. Unlike a review, the audit has no scope rule: findings anywhere in the repo count.
- **The rules:** `CLAUDE.md`, every file in `docs/adr/`, and `docs/roadmap.md`.
- **The code:** every file your lens covers from `git ls-files --cached --others --exclude-standard` (tracked files plus new ones not yet committed), read in full. Where reviewer.md and your lens file say "the change" or "the diff", read "the repo".
- **History, where your lens needs it:** `git log`, closed issues (`gh issue list --state closed`) and merged PRs (`gh pr list --state merged`), with their comments. Read history to learn why something is the way it is, not to re-review old PRs.

## Changes to the lens files

- **The rules lens skips its scope check.** There is no ticket scope to stay inside.
- **The rules lens leaves docs drift to the drift lens.** It checks that the code follows the written rules; the drift lens checks that the written rules still describe the code.

## Levels and fix size

For fix size, "outside the ticket's scope" becomes "more than one domain or more than one concern": an audit fix lands in a PR that the owner must be able to follow, so a fix that spreads across the repo is large.

## Report

reviewer.md's report format, with finding IDs from your lens file. Order findings by level, blockers first.
