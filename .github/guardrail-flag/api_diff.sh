#!/usr/bin/env bash
# The api-change flag's comment text (#61), run by .github/workflows/guardrail-flag.yml.
# Reads the PR files API's output on stdin (`gh api --paginate` prints one array per page) and prints, for each changed
# exported-API pin (ADR-0006 §3), its name and the lines added (+) and removed (-). Prints nothing if
# no pin changed. The diff is the API's `patch` text, so no PR code is checked out.
# Its self-test is api_diff_test.sh, run by `task test`.
set -euo pipefail

# -b: on Windows jq would end lines with CRLF, so a pin's name would not match. A no-op elsewhere.
files=$(jq -b -s 'flatten(1)')
# Old names too, so moving a pin away is shown.
pins=$(jq -b -r '.[] | .filename, (.previous_filename // empty)' <<< "$files" |
  bash "$(dirname "$0")/match.sh" api)
[ -z "$pins" ] && exit 0

jq -b -r --arg pins "$pins" '
  ($pins | split("\n")) as $p
  | map(. as $f | select(any($p[]; . == $f.filename or . == $f.previous_filename)))
  | sort_by(.filename)
  | map(.filename
      + (if .status == "renamed" then " (renamed from \(.previous_filename))"
         elif .status == "removed" then " (deleted)"
         elif .status == "added" then " (new)"
         else "" end)
      + "\n"
      # GitHub leaves out the patch of a very large diff, and of a rename that changes no line.
      + (if .patch == null and .changes > 0 then "(diff too large to show)"
         else [(.patch // "") | split("\n")[] | select(test("^[+-]"))]
           | if length == 0 then "(no line changed)" else join("\n") end
         end))
  | join("\n\n")' <<< "$files"
