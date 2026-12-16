# Lens: rules and scope

Does the change follow Brigade's written rules, and does it stay inside its ticket? Finding IDs: `rules-<k>`.

- **ADRs and `CLAUDE.md`.** Every rule in them is part of the review. A change that breaks one is a blocker, even if no tool caught it. Name the rule and where it's written.
- **Rules without a check.** The rules listed in `docs/guardrails.md` have no tool behind them, so this lens is their only check. Check that the diff follows each one. Whether the enforced rules' checks exist and fire is the guardrail lens's job.
- **Scope.** Everything in the diff serves the ticket. Unrelated edits, and work the ticket lists as out of scope, are findings. So is an acceptance criterion the change claims to meet but doesn't.
- **Claims vs evidence.** Does a commit message, doc or comment say something the diff doesn't do or prove?
- **Accepted ADRs stay as written** (ADR-0004). A diff that edits an accepted ADR's body (anything above `## Amendments` other than its status line) is a blocker: a changed decision needs a new ADR, and a small correction is a dated amendment. So is an amendment that changes a decision. An ADR is accepted once it is on `main`.
- **Docs site** (#23). If the change alters something `docs/architecture/` describes (a domain's routes, service API, rules or data, a container, a flow), its pages and diagrams change in the same PR. archtest checks only that each domain has its page, row and diagram box, and that diagram links resolve; whether the content is still true is this lens's.
- **A new ADR lists its options.** It has an `## Options considered` section: each option weighed, and why it was picked or rejected. The docs site shows every ADR's options (#23).
- **Public voice.** The repo and docs site are public. New docs, ADRs, comments, commit messages and PR descriptions give engineering reasons, never interviews, studying, a showcase, or what the owner knows or hasn't used. Accepted ADRs keep their wording (ADR-0004).
- **Docs drift.** If behavior changed, are `CLAUDE.md`, the ADRs (by a new ADR or amendment), `docs/guardrails.md`, `docs/roadmap.md` and the comments updated in the same change? A decision that outlives the ticket must land in the repo next to what it governs (the one-home rule in `CLAUDE.md`).
