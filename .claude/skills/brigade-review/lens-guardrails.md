# Lens: guardrails

Brigade shows hard architecture enforcement: a rule that only review catches isn't enforced. This lens checks that every rule the change sets or touches has a check behind it, and that the checks themselves are sound. Finding IDs: `guardrails-<k>`.

- **Weakened guardrails.** Does the change remove, skip, narrow or loosen any check, CI step, lint rule, hook, test, permission or protected-file rule? Does it add a suppression (`//nolint`, a skipped test) without a reason? Either is a blocker and the top finding, even if the commit message explains it. The owner decides whether a guardrail gets weaker.
- **Coverage.** Every rule the change sets or touches (in an ADR, `CLAUDE.md` or the code's own pattern) is enforced by a check in its cheapest generic form, or is listed in its ADR's "Not enforced" line with a reason (ADR-0001, section 2). Check that each check an ADR's Enforced section lists exists and fires on the code as it is now. A new rule with neither a check nor a "Not enforced" entry is a finding; give the cheapest check that would catch it.
- **Self-tests.** Each new or changed check we wrote ourselves (an archtest detector, a script) has a committed self-test: a fixture or case that breaks the rule and that the check must flag. Without one it could regress to "never flags" and keep CI green. A new or changed third-party tool config (a depguard rule, a squawk setting) needs a break test shown in the PR description instead, proving the config matches the files it should.
- **Speed and one config.** Each check has one config, and every place it runs uses that config: the editor, Claude hooks, git hooks and CI, where those layers exist (ADR-0001, section 2). Only CI enforces. Compare the whole chain: the config, the Taskfile, the CI workflow, and what the ADRs say is enforced. They must match.
- **Redundancy.** No check duplicates another. Two checks that fail on the same violation are a finding: keep the cheaper or more general one.

The rules lens checks that the diff follows each rule, including the ones marked not enforced. This lens checks the checks.
