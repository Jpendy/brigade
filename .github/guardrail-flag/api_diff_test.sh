#!/usr/bin/env bash
# Self-test for api_diff.sh (#61): across pages it shows each changed pin's added and removed lines,
# not context or hunk headers, marks renamed (also out of api/), new and deleted pins, and leaves
# every other file out.
# Run by `task test`, so a broken comment turns its own PR red.
set -euo pipefail
diff="$(dirname "$0")/api_diff.sh"

input='[{"filename":"internal/archtest/api/orders.txt","status":"modified","changes":2,
  "patch":"@@ -1,3 +1,3 @@\n # header\n-func New(*pgxpool.Pool) *Service\n+func New(*pgxpool.Pool, *catalog.Service) *Service\n method (*Service) Get"},
 {"filename":"cmd/brigade/main.go","status":"modified","changes":1,"patch":"@@ -1 +1 @@\n+x"}]
[{"filename":"internal/archtest/api/menus.txt","previous_filename":"internal/archtest/api/catalog.txt","status":"renamed","changes":0},
 {"filename":"internal/archtest/api/couriers.txt","status":"added","changes":1,"patch":"@@ -0,0 +1 @@\n+func New() *Service"},
 {"filename":"internal/archtest/api/ledger.txt","status":"removed","changes":1,"patch":"@@ -1 +0,0 @@\n-func New() *Service"},
 {"filename":"internal/archtest/api/big.txt","status":"modified","changes":9000},
 {"filename":"internal/archtest/old/x.txt","previous_filename":"internal/archtest/api/x.txt","status":"renamed","changes":0}]'

want='internal/archtest/api/big.txt
(diff too large to show)

internal/archtest/api/couriers.txt (new)
+func New() *Service

internal/archtest/api/ledger.txt (deleted)
-func New() *Service

internal/archtest/api/menus.txt (renamed from internal/archtest/api/catalog.txt)
(no line changed)

internal/archtest/api/orders.txt
-func New(*pgxpool.Pool) *Service
+func New(*pgxpool.Pool, *catalog.Service) *Service

internal/archtest/old/x.txt (renamed from internal/archtest/api/x.txt)
(no line changed)'

got=$(printf '%s' "$input" | bash "$diff")
if [ "$got" != "$want" ]; then
  printf 'api_diff.sh showed the wrong text.\nwant:\n%s\ngot:\n%s\n' "$want" "$got" >&2
  exit 1
fi

got=$(printf '%s' '[{"filename":"cmd/brigade/main.go","status":"modified","changes":1,"patch":"+x"}]' | bash "$diff")
if [ -n "$got" ]; then
  printf 'api_diff.sh showed text for a PR with no pin change:\n%s\n' "$got" >&2
  exit 1
fi
echo "api_diff.sh self-test passed"
