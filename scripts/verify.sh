#!/usr/bin/env bash
# The one check to run before you finish (CI runs the same steps): format, vet, staticcheck,
# tests with the race detector and coverage floors, CSS freshness, the ui8px gate and a smoke
# test of every preset. Tools: go, staticcheck, govulncheck, node, the Tailwind v4 standalone CLI.
set -euo pipefail
cd "$(dirname "$0")/.."
ours="$(go list ./... | grep -v /internal/ui8kit)"
dirs="$(go list -f '{{.Dir}}' ./... | grep -v /internal/ui8kit)"
bad="$(gofmt -l $dirs)"; [[ -z "$bad" ]] || { echo "gofmt needed: $bad"; exit 1; }
go vet ./...
staticcheck $ours
govulncheck ./...
scripts/coverage.sh
scripts/css.sh --check
scripts/ui8px.sh
go build -o site .
for p in corporate blog shop crm kanban; do BIN=./site scripts/smoke.sh "$p"; done
echo "verify: OK"
