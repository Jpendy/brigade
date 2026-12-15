# Lens: process

Does the written process match how we actually work? Finding IDs: `process-<k>`.

The written process:

- ADR-0005 §1, which replaces ADR-0001 §1: the ticket, design note, review, merge and audit principles. ADR-0001's tier table.
- The brigade-review skill, `.claude/skills/brigade-review/`.
- The ticket template, `.github/ISSUE_TEMPLATE/ticket.yml`.
- The session routine and working rules in `CLAUDE.md`.

The evidence of how we work: the last ten closed issues and the last ten merged PRs (`gh issue list --state closed`, `gh pr list --state merged`), read with their comments, plus `git log`.

Look for:

- **Steps skipped in practice.** A step the evidence shows we don't do: a PR without the brigade-review PR sections or a review report, a ticket without a tier, decisions that never got an issue comment. Either the step should be dropped or something should make it happen; say which, and why.
- **Steps done but not written.** A habit the evidence shows that no written rule asks for.
- **Contradictions.** Two written rules that disagree, or a skill that asks for something the ADR forbids.
- **Cost without benefit.** A step that the evidence shows never changed an outcome: no review report where a lens found something, no design walkthrough that changed the code. Name the step and the evidence.
- **Template fit.** Fields the tickets leave empty or fill with the same text every time, and things the tickets keep adding outside the template.

The fix for a process finding is a change to the written process or a guardrail that makes it happen. Process changes are owner decisions, so mark every fix large unless it only corrects a wording mistake.
