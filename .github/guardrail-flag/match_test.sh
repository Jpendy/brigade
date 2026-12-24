#!/usr/bin/env bash
# Self-test for match.sh (ADR-0001 §2): it flags every entry on its list, by exact name
# and by folder, and nothing else; in `api` mode it flags only the exported-API pins, which the
# default mode leaves out (#61). Run by `task test`, so a broken matcher turns its own PR red.
set -euo pipefail

input='.golangci.yml
.squawk.toml
sqlc.yaml
buf.yaml
buf.gen.yaml
Taskfile.yml
mise.toml
.mise.toml
.mise.local.toml
.tool-versions
mise/config.toml
.mise/config.toml
.config/mise.toml
.config/mise/config.toml
mise.local.toml
.github/workflows/ci.yml
.github/guardrail-flag/match.sh
.claude/settings.json
.vscode/settings.json
internal/archtest/arch_test.go
internal/archtest/api/orders.txt
internal/archtest/api/catalog.txt
internal/archtest/api/README.md
internal/archtest/apix/orders.txt
internal/archtest/testdata/api/pins/orders.txt
tools/claudehook/main.go
mkdocs.yml
tools/adrtimeline/main.go
cmd/brigade/chain_test.go
cmd/brigade/integration_test.go
cmd/brigade/testdata/lintbans/allowed.go
internal/testdb/schema_test.go
internal/testdb/testdata/schema_breaks.sql
internal/auth/keycloak_test.go
internal/httpmw/auth_test.go
renovate.json
renovate.json5
.github/renovate.json
.github/renovate.json5
.gitlab/renovate.json
.gitlab/renovate.json5
.renovaterc
.renovaterc.json
.renovaterc.json5
internal/testdb/testdb.go
internal/auth/auth.go
.github/renovate.yml
sub/renovate.json
.golangci.yml.bak
sub/mise.toml
internal/archtestx/a.go
tools/adrtimelinex/a.go
.claudex
.vscodex
docs/guardrails.md
proto/brigade/orders/v1/orders.proto
cmd/brigade/main.go
cmd/brigade/health_test.go
api/orders.txt
'

want='.golangci.yml
.squawk.toml
sqlc.yaml
buf.yaml
buf.gen.yaml
Taskfile.yml
mise.toml
.mise.toml
.mise.local.toml
.tool-versions
mise/config.toml
.mise/config.toml
.config/mise.toml
.config/mise/config.toml
mise.local.toml
.github/workflows/ci.yml
.github/guardrail-flag/match.sh
.claude/settings.json
.vscode/settings.json
internal/archtest/arch_test.go
internal/archtest/api/README.md
internal/archtest/apix/orders.txt
internal/archtest/testdata/api/pins/orders.txt
tools/claudehook/main.go
mkdocs.yml
tools/adrtimeline/main.go
cmd/brigade/chain_test.go
cmd/brigade/integration_test.go
cmd/brigade/testdata/lintbans/allowed.go
internal/testdb/schema_test.go
internal/testdb/testdata/schema_breaks.sql
internal/auth/keycloak_test.go
internal/httpmw/auth_test.go
renovate.json
renovate.json5
.github/renovate.json
.github/renovate.json5
.gitlab/renovate.json
.gitlab/renovate.json5
.renovaterc
.renovaterc.json
.renovaterc.json5'

want_api='internal/archtest/api/orders.txt
internal/archtest/api/catalog.txt'

check() { # mode, want
  local got
  got=$(printf '%s' "$input" | bash "$(dirname "$0")/match.sh" "$1")
  if [ "$got" != "$2" ]; then
    printf 'match.sh %s flagged the wrong files.\nwant:\n%s\ngot:\n%s\n' "$1" "$2" "$got" >&2
    exit 1
  fi
}
check guardrail "$want"
check api "$want_api"

echo "match.sh self-test passed"
