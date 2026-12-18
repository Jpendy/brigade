#!/usr/bin/env bash
# Self-test for flag.sh (#61). A stub gh logs every call and answers flag.sh's own --jq queries from
# sample comments and labels, so nothing reaches GitHub. It checks that the api-change flag:
# - finds only its own comment: the bot's, with its marker, never the guardrail flag's or a user's;
# - when set, adds the label and posts its comment, or edits the one it has, and keeps PR text with
#   a code fence and carriage returns inside the comment's code block;
# - when cleared, takes the label off and edits its comment, and does nothing on a PR it never flagged.
# The workflow's trigger and wiring are break-tested by hand (docs/guardrails.md).
# Run by `task test`, so a broken flag turns its own PR red.
set -euo pipefail

stub=$(mktemp -d)
trap 'rm -rf "$stub"' EXIT
cat > "$stub/gh" <<'GH'
#!/usr/bin/env bash
# One line per call. The comment body, which spans lines, is saved on its own.
printf '%s\n' "${*%%body=*}" >> "$LOG"
filter= path=
while [ $# -gt 0 ]; do
  case "$1" in
    --jq) filter=$2; shift ;;
    body=*) printf '%s' "${1#body=}" > "$BODY" ;;
    repos/*) path=$1 ;;
  esac
  shift
done
# -b: on Windows jq would end lines with CRLF. A no-op elsewhere.
case "$filter:$path" in
  :*) ;;
  *comments) jq -b -r "$filter" "$COMMENTS" ;;
  *labels) jq -b -r "$filter" "$LABELS" ;;
esac
GH
chmod +x "$stub/gh"

bot='"user":{"login":"github-actions[bot]"}'
printf '[{"id":7,%s,"body":"<!-- guardrail-flag -->\\n> x"},{"id":9,"user":{"login":"someone"},"body":"<!-- api-change -->"}]' \
  "$bot" > "$stub/others"
printf '[{"id":7,%s,"body":"<!-- guardrail-flag -->\\n> x"},{"id":42,%s,"body":"<!-- api-change -->\\n> old"},{"id":9,"user":{"login":"someone"},"body":"<!-- api-change -->"}]' \
  "$bot" "$bot" > "$stub/own"
echo '[{"name":"guardrail-change"}]' > "$stub/unlabeled"
echo '[{"name":"guardrail-change"},{"name":"api-change"}]' > "$stub/labeled"

run() { # stdin, comments, labels
  : > "$stub/log"; rm -f "$stub/body"
  PATH="$stub:$PATH" LOG="$stub/log" BODY="$stub/body" COMMENTS="$stub/$2" LABELS="$stub/$3" REPO=o/r PR=1 \
    bash "$(dirname "$0")/flag.sh" api-change '<!-- api-change -->' diff 'headline' 'cleared' <<< "$1"
}
fail() { printf 'flag.sh: %s\ncalls:\n%s\n' "$1" "$(cat "$stub/log")" >&2; exit 1; }
called() { grep -q "^$1\$" "$stub/log"; }
# The other flag's comment and a user's comment with this marker are never touched.
others_untouched() { ! grep -q 'comments/7\|comments/9' "$stub/log" || fail "$1: touched another comment"; }

# Set, no comment of its own yet. A bare CR mid-line too, since some sed builds drop only the CR of a CRLF.
diff=$'+func New() *Service\n+```\r\n+a\rb'
run "$diff" others unlabeled
called 'api -X POST repos/o/r/issues/1/labels -f labels\[\]=api-change' || fail 'set: no label added'
called 'api -X POST repos/o/r/issues/1/comments -f ' || fail 'set: no comment posted'
others_untouched set
body=$(cat "$stub/body")
if [ "$(grep -c '```' <<< "$body")" != 2 ] || [[ "$body" == *$'\r'* ]] || grep -qv '^<!-- api-change -->$\|^>' <<< "$body"; then
  fail "set: PR text got out of the code block:
$body"
fi

# Set again on a later push: its comment is edited in place, not duplicated.
run "$diff" own labeled
called 'api -X PATCH repos/o/r/issues/comments/42 -f ' || fail 'set again: comment not edited'
grep -q 'POST repos/o/r/issues/1/comments' "$stub/log" && fail 'set again: comment duplicated'
others_untouched 'set again'

# Clear: the label comes off and its comment says so.
run '' own labeled
called 'api -X DELETE repos/o/r/issues/1/labels/api-change' || fail 'clear: label not removed'
called 'api -X PATCH repos/o/r/issues/comments/42 -f ' || fail 'clear: comment not edited'
grep -q 'POST' "$stub/log" && fail 'clear: something was added'
others_untouched clear
[ "$(cat "$stub/body")" = $'<!-- api-change -->\n> cleared' ] || fail "clear: wrong comment: $(cat "$stub/body")"

# A PR this flag never marked, which is most PRs: no change at all.
run '' others unlabeled
grep -q -- '-X' "$stub/log" && fail 'unflagged PR: something was changed'

echo "flag.sh self-test passed"
