#!/usr/bin/env bash
# The guardrail-change flag's matcher (ADR-0001 §2), run by .github/workflows/guardrail-flag.yml.
# Reads changed file paths on stdin, one per line, and prints the ones that are guardrail files.
# With `api`, prints instead the ones that are exported-API pins (ADR-0006 §3), for the api-change flag (#61).
# Pins sit under internal/archtest/ but are only API-flagged: a pin change is a design change made under the
# rules, not a change to them.
# Its self-test is match_test.sh, run by `task test`.
set -euo pipefail

mode=${1:-guardrail}
case "$mode" in guardrail | api) ;; *) echo "match.sh: unknown mode $mode" >&2; exit 2 ;; esac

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
  .vscode/ # the editor layer's lint config (#39)
  tools/claudehook/
  mkdocs.yml
  tools/adrtimeline/
  # ADR-0007's checks that live beside main: the middleware order, the chain on every route, and the lint fixture
  # that proves each forbidigo exclusion lifts only its own ban.
  cmd/brigade/chain_test.go
  cmd/brigade/integration_test.go
  cmd/brigade/testdata/
  # ADR-0002's schema-convention check (#32), which needs the migrated database, and its fixture.
  internal/testdb/schema_test.go
  internal/testdb/testdata/
  # ADR-0010's login rules, checked against a real Keycloak: what access tokens carry and how long they last, PKCE, no
  # password login on the web client, and the role a sign-up gets.
  internal/auth/keycloak_test.go
  # ADR-0011's test that a method without a valid auth decision is refused.
  internal/httpmw/auth_test.go
  # Renovate's config (ADR-0009): its cooldown, grouping and digest pinning are supply-chain controls. Every file
  # name Renovate reads, since it takes the first it finds.
  renovate.json
  renovate.json5
  .github/renovate.json
  .github/renovate.json5
  .gitlab/renovate.json
  .gitlab/renovate.json5
  .renovaterc
  .renovaterc.json
  .renovaterc.json5
)

while IFS= read -r file || [ -n "$file" ]; do
  # [[ == ]] globs, so * here also matches a /: no subfolder of api/ is expected.
  if [[ "$file" == internal/archtest/api/*.txt ]]; then
    [ "$mode" = api ] && printf '%s\n' "$file"
    continue
  fi
  [ "$mode" = api ] && continue
  for path in "${paths[@]}"; do
    if [[ "$file" == "$path" || ( "$path" == */ && "$file" == "$path"* ) ]]; then
      printf '%s\n' "$file"
      break
    fi
  done
done
