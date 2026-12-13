# Lens: tests

Every test must catch a bug no other test catches. Apply that in both directions: a gap is a finding, and so is a test that adds cost without catching anything new. Finding IDs: `tests-<k>`.

- **Gaps (under-testing).** Each acceptance criterion, behavior and error path the change adds or touches has a test. The finding is a break that would reach `main` with CI green: name the line you would break and show that no test fails.
- **Significance (fake tests).** Each test would fail if the code were wrong. Findings: a test that can't fail, a mock that returns what it was told and then checks it got that back, a "no error" check that ignores the result, an assertion on a value the test itself set up.
- **Level.** Each behavior is tested at the lowest level that can catch it, with no mocked database (ADR-0001, section 3). For a domain's HTTP behavior the default is the HTTP test against real Postgres, which covers handler, service and SQL in one pass. Pure logic (domain rules, state machines, money math) gets unit tests, as section 3 says, because they catch its edge cases much more cheaply. Any other smaller test belongs only where it catches something the HTTP test can't, or catches it much more cheaply: shape checks that return 400 with no database, a forced failure that proves a rollback.
- **Over-testing (flag and remove).** A test that fails only when another one does, or fails when nothing is wrong. Examples: the same behavior tested again at a higher level, tests of generated code (sqlc) or the standard library, and assertions on implementation details that break on a harmless refactor. The fix is deletion.
- **Guardrail self-tests.** The guardrail lens checks that each check we wrote has a self-test (ADR-0001, section 2). This lens checks that the self-test can fail: describe the one-line change that makes the detector stop firing and name the self-test that turns red.

To prove a gap or a fake test, break the code in your head (or describe the one-line change) and say which test should fail and why none does.
