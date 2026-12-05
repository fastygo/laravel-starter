#!/usr/bin/env bash
# The ui8px gate (ui8kit preset, max 0) on the app's templates: resources/views. The policy is
# .ui8px/policy (extends ui8kit; allowed.json lists the app-level deltas, docs/ui8kit.md says why).
# internal/ui8kit is the installed kit (never edited) and is not linted here.
#
# ui8px 0.5.0 is built from github.com/ui8kit/ui8px-cli at a pinned tag (no npm registry package
# needed); set UI8PX="node /path/to/dist/index.js" to use another build.
#   scripts/ui8px.sh                 lint resources/views
#   scripts/ui8px.sh --rendered DIR  also lint rendered HTML saved in DIR (report only)
set -euo pipefail
TAG="${UI8PX_TAG:-v0.5.0}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
if [[ -z "${UI8PX:-}" ]]; then
  DIR=".tools/ui8px-cli-$TAG"
  if [[ ! -f "$DIR/dist/index.js" ]]; then
    rm -rf "$DIR"
    git clone -q --depth 1 --branch "$TAG" https://github.com/ui8kit/ui8px-cli "$DIR"
    (cd "$DIR" && npm ci --silent --no-audit --no-fund && npm run --silent build)
  fi
  UI8PX="node $DIR/dist/index.js"
fi
$UI8PX lint resources/views
if [[ "${1:-}" == "--rendered" && -n "${2:-}" ]]; then
  # Rendered pages carry the kit's own recipe classes (internal/ui8kit), which the app cannot
  # change: report, do not fail.
  $UI8PX lint "$2" || true
fi
