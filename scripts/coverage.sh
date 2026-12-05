#!/usr/bin/env bash
# Tests with the race detector and statement coverage of the app's own packages (the installed
# kit in internal/ui8kit is excluded), with floors. Writes coverage.out.
set -euo pipefail
cd "$(dirname "$0")/.."
TOTAL_FLOOR="${TOTAL_FLOOR:-55}"
pkgs="./internal/admin/...,./internal/site/...,./internal/presets/...,./internal/boot/...,./database/...,./services/...,./bootstrap/..."
go test -race -count=1 -coverpkg="$pkgs" -coverprofile=coverage.out ./... >/dev/null
# Per-area coverage from the merged profile: statements covered / statements, by path prefix.
report() {
  awk -v prefix="$1" 'NR > 1 && index($1, "app/" prefix) == 1 {
      n[$1] = $2; if ($3 > 0) hit[$1] = 1
    } END {
      for (k in n) { total += n[k]; if (k in hit) covered += n[k] }
      if (total == 0) print 0; else printf "%.1f", 100 * covered / total
    }' coverage.out
}
fail=0
check() { # check PREFIX FLOOR
  local got; got="$(report "$1")"
  if awk -v g="$got" -v f="$2" 'BEGIN { exit !(g + 0 >= f + 0) }'; then echo "ok   ${1:-total} ${got}% (floor $2%)"; else echo "FAIL ${1:-total} ${got}% < $2%"; fail=1; fi
}
check "" "$TOTAL_FLOOR" # all app packages
check internal/admin 45
check internal/presets 60
check internal/site 60
check internal/boot 60
exit "$fail"
