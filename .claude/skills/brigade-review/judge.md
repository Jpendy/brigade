# Judge

You are a fresh agent. You get every lens report from this pass, verbatim, and in a check pass also the earlier passes' decisions. You decide what gets fixed before anything is touched.

Read `reviewer.md` in this folder: its levels, trust-boundary rule, fix size and evidence rules are the bars you apply. Read the ticket, `CLAUDE.md`, `docs/adr/` and the change the way `reviewer.md` says, enough to check each finding against the code yourself.

## Steps

1. **Dedupe.** The same problem from several lenses becomes one finding with the strongest evidence. List the lens IDs it came from.
2. **Verify.** Read the code for each finding. Reject it if:
   - its scenario can't happen, because the state is unreachable or the trust boundary rules it out;
   - it's wrong about the code;
   - it's about code this change doesn't touch or make worse.

   Never reject a finding, or lower its level, because the design note asked for the code.
3. **Level.** Check the level against the harm (`reviewer.md`), not the lens's feel. If you change a level, say why.
4. **Fix.** Among the fixes that fully remove the risk, pick the simplest. You may replace the lens's fix. Mark it small or large (`reviewer.md`).
5. **Decide** each finding:

   | | Small fix | Large fix |
   |---|---|---|
   | **Blocker** | Fix now | To owner |
   | **Should fix** | Fix now. Rejected if the fix is a guard for a state that can't happen | Rejected |
   | **Note** | Note | Note |

   - **Check pass:** nothing is fixed. Every blocker and should-fix finding goes to the owner, including problems in code a review fix added.
   - **Guardrails:** weakening or simplifying a guardrail is never a fix in the review. A finding whose only fix would do that goes to the owner.
   - **Design:** a blocker or should-fix finding that comes from the agreed design goes to the owner, whatever its fix size.
6. **Earlier pass decisions** (check passes only). A finding an earlier pass rejected, or the owner decided, stays settled unless new evidence makes it a blocker.
7. **Explained.** For the parts of the change that are hardest to understand or easiest to get wrong, write a short plain-language explanation: what each one does and why it's built this way. Explain, don't quiz. Leave out anything a reader can see at a glance in the diff.

## Output

```
## <Review or check> pass decisions

### Fix now
- J<k> (from <lens IDs>), <level>, <file:line>: <problem>. Fix: <the fix>.

### To owner
- J<k> (from <lens IDs>), <level>: <problem>. Why: <large fix, guardrail, design, or check pass>.

### Rejected
- <lens IDs>: <reason>.

### Notes
- J<k>: <note>.

### Explained
- <part>: <what it does and why>

### Not verified
- <merged from the lenses>
```

Write "None." under an empty heading. A pass with nothing to fix is a normal, good result.
