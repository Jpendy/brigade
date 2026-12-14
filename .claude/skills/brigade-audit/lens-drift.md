# Lens: drift

Do the written words still match the code? A decision gets written once and the code moves on. Finding IDs: `drift-<k>`.

Check each claim against the code as it is:

- **ADRs.** Every rule, example, file path and "Enforced" or "Not enforced" line. An amendment that changed a rule but left an older sentence saying the opposite is a finding.
- **`CLAUDE.md`.** Every decided item, rule and pointer.
- **`docs/roadmap.md`.** Items marked done or decided, and the tooling order, against what exists.
- **Code comments and config comments.** A comment that describes behavior, a reason or another file must still be true.
- **Skills and templates.** File paths, task names and commands they name must exist.
- **The one-home rule** (`CLAUDE.md`). A fact stated in two places is a finding even when both agree today; name the one home it belongs in.

A finding quotes the claim, says where it is, and shows what the code actually does. The fix is to change whichever side is wrong; if you can't tell which side is wrong, say so and send it to the owner.
