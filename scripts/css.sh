#!/usr/bin/env bash
# Builds resources/public/site.css from resources/css/site.css with the standalone Tailwind v4
# CLI (https://github.com/tailwindlabs/tailwindcss/releases): TAILWIND=/path/to/tailwindcss.
# --check rebuilds into a temporary file and fails when the committed CSS is stale (CI).
set -euo pipefail
cd "$(dirname "$0")/.."
TAILWIND="${TAILWIND:-tailwindcss}"
out=resources/public/site.css
if [[ "${1:-}" == "--check" ]]; then
  tmp="$(mktemp)"
  "$TAILWIND" -i resources/css/site.css -o "$tmp" --minify >/dev/null 2>&1
  if ! cmp -s "$tmp" "$out"; then
    echo "resources/public/site.css is stale: run scripts/css.sh and commit it" >&2
    rm -f "$tmp"; exit 1
  fi
  rm -f "$tmp"; echo "site.css is up to date"; exit 0
fi
"$TAILWIND" -i resources/css/site.css -o "$out" --minify
