# Guardrail matrix

Build the enforcement matrix for the repo as it is. ADR-0001, section 2 sets the bar: every ADR rule has a check in its cheapest generic form or an entry with a reason in `docs/guardrails.md` (ADR-0004); every check we wrote has a committed self-test; each check has one config and runs at every layer that exists, with CI the only one that enforces.

## Steps

1. **Rules.** List every rule in `docs/adr/` and `CLAUDE.md`: anything that says must, only, never, every, or describes a required pattern. One row per rule, with where it's written.
2. **Check.** For each rule, find the check that enforces it (a compiler error, a lint rule, an archtest detector, a migration lint, a CI step) by reading the config and the code, not the ADR's claim. Or find its entry in `docs/guardrails.md`.
3. **Self-test.** For a check we wrote, the committed fixture or case that breaks the rule and that the check must flag. Read it and confirm it would turn red if the check stopped firing. For a third-party tool's config, the committed self-test if it has one, or else "maintainers" (its config changes get a break test in their PR, ADR-0005 §3).
4. **Speeds.** Where the check runs: editor, Claude hooks, git hooks, CI. Trace each from the actual config (`.vscode/settings.json`, `.claude/settings.json`, git hooks, `Taskfile.yml`, `.github/workflows/`), and confirm every layer uses the same config.
5. **Orphans.** Checks no rule asks for. Either a rule is missing from an ADR or the check is extra.

## Gaps

Mark a row as a gap when the rule has neither a check nor an entry, it has both (the entry is stale), a config or code comment says a check exists that doesn't fire, a check we wrote has no self-test or one that can't fail, a layer uses a different config, or the check doesn't run in CI. A layer that doesn't exist yet in the repo (no git hooks, no Claude hooks) is not a gap; list it once under "Layers not yet built".

## Output

```
## Guardrail matrix

| Rule | Written in | Check | Self-test | Editor | Claude hooks | Git hooks | CI | Gap |
|---|---|---|---|---|---|---|---|---|

### Gaps
- <rule>: <what's missing>. Cheapest fix: <the check or entry to add>.

### Orphan checks
- <check>: <what it enforces that no rule states>.

### Layers not yet built
- <layer>

### Not verified
- <what you couldn't check from the repo, such as branch protection>
```
