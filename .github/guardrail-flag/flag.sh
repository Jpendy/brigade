#!/usr/bin/env bash
# Sets or clears one PR flag: a label, plus one comment found by its marker and edited in place so it
# always shows what the latest push changes. Shared by the guardrail-change flag (ADR-0001 §2) and the
# api-change flag (#61) in .github/workflows/guardrail-flag.yml. Needs GH_TOKEN, REPO and PR.
#
# Usage: flag.sh <label> <marker> <fence language> <headline> <cleared note> < lines
# The lines on stdin come from the PR author and go in the comment's code block; none means the PR no
# longer changes what this flag watches, so the label comes off and the comment says so.
# Prints nothing from stdin, so PR text never reaches the log, where a line could be a workflow command.
set -euo pipefail

label=$1 marker=$2 lang=$3 headline=$4 cleared=$5
lines=$(cat)

ids=$(gh api --paginate "repos/$REPO/issues/$PR/comments" \
  --jq ".[] | select(.user.login == \"github-actions[bot]\" and (.body | startswith(\"$marker\"))) | .id")
id=${ids%%$'\n'*}

if [ -z "$lines" ]; then
  labeled=$(gh api "repos/$REPO/issues/$PR/labels" --jq "any(.[]; .name == \"$label\")")
  if [ "$labeled" = true ]; then
    gh api -X DELETE "repos/$REPO/issues/$PR/labels/$label" > /dev/null
  fi
  if [ -n "$id" ]; then
    gh api -X PATCH "repos/$REPO/issues/comments/$id" -f body="$marker
$(sed 's/^/> /' <<< "$cleared")" > /dev/null
  fi
  exit 0
fi

gh api -X POST "repos/$REPO/issues/$PR/labels" -f "labels[]=$label" > /dev/null

# Backticks are dropped so no line can close the code block, and carriage returns so none can end
# the quote early and start markdown of its own.
lines=${lines//\`/}
lines=${lines//$'\r'/}
body="$marker
$(sed 's/^/> /' <<< "$headline")
>
> \`\`\`$lang
$(sed 's/^/> /' <<< "$lines")
> \`\`\`"
if [ -n "$id" ]; then
  gh api -X PATCH "repos/$REPO/issues/comments/$id" -f body="$body" > /dev/null
else
  gh api -X POST "repos/$REPO/issues/$PR/comments" -f body="$body" > /dev/null
fi
