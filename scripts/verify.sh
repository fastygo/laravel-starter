#!/usr/bin/env bash
# Same as `make verify`, for environments without make.
# internal/ui8kit is generated (npx ui8kit add): it is not formatted or linted here.
set -euo pipefail
cd "$(dirname "$0")/.."
ours="$(go list ./... | grep -v /internal/ui8kit)"
dirs="$(go list -f '{{.Dir}}' ./... | grep -v /internal/ui8kit)"
bad="$(gofmt -l $dirs)"; [[ -z "$bad" ]] || { echo "gofmt needed: $bad"; exit 1; }
go vet ./...
staticcheck $ours
go test -count=1 ./...
go build -o site .
scripts/css.sh --check
echo "verify: OK"
