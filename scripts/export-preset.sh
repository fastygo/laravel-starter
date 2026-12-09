#!/usr/bin/env bash
# Export a single-preset project (what BuildY hands to a user): copies the tracked files,
# removes the other presets' code, views, migrations, tests, snapshots and docs, and makes the
# chosen preset the default. Optionally zips the result.
#
#   scripts/export-preset.sh blog /tmp/my-blog          # directory
#   scripts/export-preset.sh shop /tmp/shop.zip         # zip (needs `zip`)
#   HEADLESS=1 scripts/export-preset.sh blog /tmp/blog  # no admin panel: corporate, blog, shop
#
# HEADLESS=1 makes the export headless without a build tag (BuildY builds with a plain `go build`):
# the panel's files (//go:build !headless) and resources/views/admin are deleted and the headless
# files lose their tag, so no /admin route, view or handler is compiled; the managed API, /media and
# the tables stay. buildy.template.json gets "mode": "headless" and "admin": null, and the
# panel-only HTML snapshots are dropped.
set -euo pipefail

PRESET="${1:?usage: scripts/export-preset.sh <crm|kanban|blog|corporate|shop> <out-dir|out.zip>}"
OUT="${2:?usage: scripts/export-preset.sh <preset> <out-dir|out.zip>}"
ALL=(crm kanban blog corporate shop)
[[ " ${ALL[*]} " == *" $PRESET "* ]] || { echo "unknown preset: $PRESET" >&2; exit 2; }
HEADLESS="${HEADLESS:-}"
if [[ -n "$HEADLESS" && ( "$PRESET" == crm || "$PRESET" == kanban ) ]]; then
  echo "$PRESET needs the admin panel (its /app screens sign in through /admin/login): no headless export" >&2
  exit 2
fi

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
  rm -rf "$DEST/internal/presets/$other.go" "$DEST/internal/presets/${other}_panel.go" "$DEST/internal/presets/$other" "$DEST/docs/presets/$other.md"
  rm -f "$DEST"/database/migrations/*_create_"$other"_tables.go "$DEST"/tests/snapshots/"$other"_*.html
  rm -f "$DEST/tests/feature/${other}_test.go" "$DEST/tests/feature/${other}_admin_test.go" "$DEST/tests/feature/managed_${other}_test.go" "$DEST"/tests/feature/managed_*_"${other}"_test.go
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
if [[ -n "$HEADLESS" ]]; then
  rm -rf "$DEST/resources/views/admin" "$DEST/tests/snapshots"
  # The guard against headless crm/kanban, and the headless embed list (with admin/ gone,
  # resources/views.go embeds exactly the public views).
  rm -f "$DEST/internal/admin/headless_guard.go" "$DEST/resources/views_headless.go"
  sed -i.bak '1{/^\/\/go:build !headless$/d}' "$DEST/resources/views.go"
  sed -i.bak '1{/^$/d}' "$DEST/resources/views.go"
  while IFS= read -r -d '' f; do
    first="$(head -n1 "$f")"
    case "$first" in
      "//go:build !headless"*) rm -f "$f" ;;
      "//go:build headless") sed -i.bak '1,2d' "$f" ;;
      "//go:build headless && ("*")") sed -i.bak -E '1s/^\/\/go:build headless && \((.*)\)$/\/\/go:build \1/' "$f" ;;
      "//go:build"*headless*) echo "export: unexpected build line in $f: $first" >&2; exit 1 ;;
    esac
  done < <(find "$DEST" -name '*.go' -print0)
  sed -i.bak -E 's/^HEADLESS \?=.*/HEADLESS ?= 1/' "$DEST/Makefile"
  sed -i.bak -E 's/"mode": "full"/"mode": "headless"/; s/^  "admin": \{.*\},$/  "admin": null,/' "$DEST/buildy.template.json"
fi
find "$DEST" -name '*.bak' -delete

if [[ "$OUT" == *.zip ]]; then
  rm -f "$OUT"
  (cd "$(dirname "$DEST")" && zip -qr "$OUT" site)
  echo "exported $PRESET -> $OUT ($(du -h "$OUT" | cut -f1))"
else
  echo "exported $PRESET -> $DEST"
fi
