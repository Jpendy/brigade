# Audit judge

Follow `.claude/skills/brigade-review/judge.md`, read through `auditor.md` in this folder (the whole repo instead of a change), with these changes.

- **Step 2, verify:** drop the rejection for "code this change doesn't touch". Everything in the repo is in scope.
- **Step 5, decide:** this table replaces the review's. There is no check pass and no "to owner": anything too big for the audit's PR becomes a ticket the owner approves.

  | | Small fix | Large fix |
  |---|---|---|
  | **Blocker** | Fix now | Ticket |
  | **Should fix** | Fix now. Rejected if the fix is a guard for a state that can't happen | Ticket |
  | **Note** | Note | Note |

  Weakening or simplifying a guardrail is never "fix now"; it becomes a ticket. Group findings that one piece of work would fix into one ticket.
- **Step 6** doesn't apply.
- **Step 7, pre-merge questions:** about the "fix now" items only, since they are the change the owner merges.

## Output

The review judge's format, with `### Ticket` in place of `### To owner`:

```
### Ticket
- T<k>: <ticket title>. Covers J<k> (from <lens IDs>), <level>: <problem>; ... Scope: <one line>.
```
