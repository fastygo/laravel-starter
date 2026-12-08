#!/usr/bin/env bash
# Export a single-preset project (what BuildY hands to a user): copies the tracked files,
# removes the other presets' code, views, migrations, tests, snapshots and docs, and makes the
# chosen preset the default. Optionally zips the result.
#
#   scripts/export-preset.sh blog /tmp/my-blog          # directory
#   scripts/export-preset.sh shop /tmp/shop.zip         # zip (needs `zip`)
set -euo pipefail

PRESET="${1:?usage: scripts/export-preset.sh <crm|kanban|blog|corporate|shop> <out-dir|out.zip>}"
OUT="${2:?usage: scripts/export-preset.sh <preset> <out-dir|out.zip>}"
ALL=(crm kanban blog corporate shop)
[[ " ${ALL[*]} " == *" $PRESET "* ]] || { echo "unknown preset: $PRESET" >&2; exit 2; }

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$(realpath -m "$OUT")"
if [[ "$OUT" == *.zip ]]; then DEST="$(mktemp -d)/site"; else DEST="$OUT"; fi
[[ -e "$DEST" && -n "$(ls -A "$DEST" 2>/dev/null)" ]] && { echo "$DEST is not empty" >&2; exit 2; }
mkdir -p "$DEST"

# Tracked files only: no .git, .tools/, .env, storage data. Forbidden agent files never ship.
(cd "$ROOT" && git ls-files -z --cached --others --exclude-standard) | (cd "$ROOT" && xargs -0 tar -cf - --) | (cd "$DEST" && tar -xf -)
rm -f "$DEST/.cursor/hooks.json" "$DEST/.cursor/sandbox.json" "$DEST/.cursor/mcp.json"

for other in "${ALL[@]}"; do
  [[ "$other" == "$PRESET" ]] && continue
  rm -rf "$DEST/internal/presets/$other.go" "$DEST/internal/presets/$other" "$DEST/docs/presets/$other.md"
  rm -f "$DEST"/database/migrations/*_create_"$other"_tables.go "$DEST"/tests/snapshots/"$other"_*.html
  rm -f "$DEST/tests/feature/${other}_test.go" "$DEST/tests/feature/managed_${other}_test.go" "$DEST"/tests/feature/managed_*_"${other}"_test.go
  case "$other" in
    corporate|blog|shop) rm -rf "$DEST/resources/views/$other" ;;
  esac
done
if [[ "$PRESET" != crm && "$PRESET" != kanban ]]; then
  rm -rf "$DEST/resources/views/app" "$DEST/internal/presets/board" "$DEST/tests/feature/board_test.go"
fi

# The chosen preset becomes the default APP_PRESET (the build tags of the removed presets no
# longer exist, so a plain `go build` compiles only this one).
sed -i.bak -E "s/env\.String\(\"APP_PRESET\", \"[a-z]+\"\)/env.String(\"APP_PRESET\", \"$PRESET\")/" "$DEST/services/services.go"
sed -i.bak -E "s/^APP_PRESET=.*/APP_PRESET=$PRESET/" "$DEST/.env.example"
sed -i.bak -E "s/^PRESET \?= .*/PRESET ?= $PRESET/" "$DEST/Makefile"
sed -i.bak -E "s/\"preset\": \"[a-z]+\"/\"preset\": \"$PRESET\"/" "$DEST/buildy.template.json"
find "$DEST" -name '*.bak' -delete

if [[ "$OUT" == *.zip ]]; then
  rm -f "$OUT"
  (cd "$(dirname "$DEST")" && zip -qr "$OUT" site)
  echo "exported $PRESET -> $OUT ($(du -h "$OUT" | cut -f1))"
else
  echo "exported $PRESET -> $DEST"
fi
