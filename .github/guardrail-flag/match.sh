#!/usr/bin/env bash
# The guardrail-change flag's matcher (ADR-0001 §2), run by .github/workflows/guardrail-flag.yml.
# Reads changed file paths on stdin, one per line, and prints the ones that are guardrail files.
# Its self-test is match_test.sh, run by `task test`.
set -euo pipefail

# The one list of guardrail paths. A trailing / matches everything under it.
# mise.toml comes with the other config files mise merges into it (mise.local.toml overrides it).
paths=(
  .golangci.yml
  .squawk.toml
  sqlc.yaml
  buf.yaml
  buf.gen.yaml
  Taskfile.yml
  mise.toml
  mise.local.toml
  .mise.toml
  .mise.local.toml
  .tool-versions
  mise/
  .mise/
  .config/mise.toml
  .config/mise/
  .github/workflows/
  .github/guardrail-flag/
  internal/archtest/
  .claude/
  tools/claudehook/
  mkdocs.yml
  tools/adrtimeline/
  # ADR-0007's checks that live beside main: the middleware order, the chain on every route, and the lint fixture
  # that proves each forbidigo exclusion lifts only its own ban.
  cmd/brigade/chain_test.go
  cmd/brigade/integration_test.go
  cmd/brigade/testdata/
)

while IFS= read -r file || [ -n "$file" ]; do
  for path in "${paths[@]}"; do
    if [[ "$file" == "$path" || ( "$path" == */ && "$file" == "$path"* ) ]]; then
      printf '%s\n' "$file"
      break
    fi
  done
done
