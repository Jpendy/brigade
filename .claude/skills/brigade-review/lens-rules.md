# Lens: rules and scope

Does the change follow Brigade's written rules, and does it stay inside its ticket? Finding IDs: `rules-<k>`.

- **ADRs and `CLAUDE.md`.** Every rule in them is part of the review. A change that breaks one is a blocker, even if no tool caught it. Name the rule and where it's written.
- **Rules marked not enforced.** An ADR's "Not enforced" rules have no tool behind them, so this lens is their only check. Check that the diff follows each one. Whether the enforced rules' checks exist and fire is the guardrail lens's job.
- **Scope.** Everything in the diff serves the ticket. Unrelated edits, and work the ticket lists as out of scope, are findings. So is an acceptance criterion the change claims to meet but doesn't.
- **Claims vs evidence.** Does a commit message, doc or comment say something the diff doesn't do or prove?
- **Docs drift.** If behavior changed, are `CLAUDE.md`, the ADRs, `docs/roadmap.md` and the comments updated in the same change? A decision that outlives the ticket must land in the repo next to what it governs (the one-home rule in `CLAUDE.md`).
