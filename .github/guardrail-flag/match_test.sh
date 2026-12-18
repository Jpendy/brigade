#!/usr/bin/env bash
# Self-test for match.sh (ADR-0001 §2): it flags every entry on its list, by exact name
# and by folder, and nothing else. Run by `task test`, so a broken matcher turns its own PR red.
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
internal/archtest/arch_test.go
tools/claudehook/main.go
mkdocs.yml
tools/adrtimeline/main.go
cmd/brigade/chain_test.go
cmd/brigade/integration_test.go
cmd/brigade/testdata/lintbans/allowed.go
.golangci.yml.bak
sub/mise.toml
internal/archtestx/a.go
tools/adrtimelinex/a.go
.claudex
docs/guardrails.md
proto/brigade/orders/v1/orders.proto
cmd/brigade/main.go
cmd/brigade/health_test.go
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
internal/archtest/arch_test.go
tools/claudehook/main.go
mkdocs.yml
tools/adrtimeline/main.go
cmd/brigade/chain_test.go
cmd/brigade/integration_test.go
cmd/brigade/testdata/lintbans/allowed.go'

got=$(printf '%s' "$input" | bash "$(dirname "$0")/match.sh")

if [ "$got" != "$want" ]; then
  printf 'match.sh flagged the wrong files.\nwant:\n%s\ngot:\n%s\n' "$want" "$got" >&2
  exit 1
fi
echo "match.sh self-test passed"
