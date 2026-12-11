# Lens: correctness

High-confidence bugs only. Report a bug only if you can name the input or state and show the wrong result by tracing the code. If you aren't confident, leave it out. Not style, and not states the code can't reach (`reviewer.md`). Finding IDs: `correctness-<k>`.

- **Money.** Floats for amounts, rounding, mixed currencies, ledger entries that don't balance, charging twice.
- **Data.** Lost writes, a missing transaction, races on shared rows, retried requests or messages that aren't idempotent, and migrations that lose data.
- **Logic.** Wrong conditions, off-by-one errors, state changes that should be impossible (an order delivered before it's accepted), swallowed or wrong errors, and leaked resources.
- **Tests.** Does each test check the behavior it names? A test that would still pass with the code broken is a finding.
