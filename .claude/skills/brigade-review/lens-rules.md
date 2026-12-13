# Lens: rules and scope

Does the change follow Brigade's written rules, and does it stay inside its ticket? Finding IDs: `rules-<k>`.

- **ADRs and `CLAUDE.md`.** Every rule in them is part of the review. A change that breaks one is a blocker, even if no tool caught it. Name the rule and where it's written.
- **Weakened guardrails.** Does the change remove, skip, narrow or loosen any check, CI step, lint rule, hook, test, permission or protected-file rule? Does it add a suppression (`//nolint`, a skipped test) without a reason? Either is a blocker and the top finding, even if the commit message explains it. The owner decides whether a guardrail gets weaker.
- **Architecture rules (ADR-0003 and any ADR with an Enforced section).** Check that each check the ADR lists exists and fires, and that the diff follows the rules it marks not enforced. Those rules have no tool behind them, so this lens is their only check. Revisit: if an architecture violation gets past review and is found later, split this into its own lens.
- **One config per check.** For a change to checks, CI, hooks or tool configs, compare the whole chain: the config, every place the check runs, and what the docs say is enforced. They must match (ADR-0001, section 2).
- **Scope.** Everything in the diff serves the ticket. Unrelated edits, and work the ticket lists as out of scope, are findings. So is an acceptance criterion the change claims to meet but doesn't.
- **Claims vs evidence.** Does a commit message, doc or comment say something the diff doesn't do or prove?
- **Docs drift.** If behavior changed, are `CLAUDE.md`, the ADRs, `docs/roadmap.md` and the comments updated in the same change? A decision that outlives the ticket must land in the repo next to what it governs (the one-home rule in `CLAUDE.md`).
- **Test placement.** Is each behavior tested at the lowest level that can catch it, with no mocked database (ADR-0001, section 3)?
