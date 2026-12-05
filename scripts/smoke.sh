#!/usr/bin/env bash
# Smoke-test one preset end to end with curl: start the binary on a fresh data dir, wait for
# /healthz, fetch the public pages and /ui8kit, sign in to /admin, open every resource, and
# use the preset's public form or board.
#
#   scripts/smoke.sh corporate              # builds ./site first when BIN is unset
#   BIN=dist/site scripts/smoke.sh shop 18805
set -euo pipefail

PRESET="${1:?usage: scripts/smoke.sh <corporate|blog|shop|crm|kanban> [port]}"
PORT="${2:-18700}"
cd "$(dirname "$0")/.."
if [[ -z "${BIN:-}" ]]; then go build -o site . ; BIN=./site; fi
DATA="$(mktemp -d)"
JAR="$DATA/cookies"
BASE="http://localhost:$PORT"
FAILED=0

APP_ENV=local APP_DEBUG=false AUTO_MIGRATE=true "$BIN" --preset "$PRESET" --port "$PORT" --data-dir "$DATA/data" >"$DATA/log" 2>&1 &
PID=$!
cleanup() { kill "$PID" 2>/dev/null || true; wait "$PID" 2>/dev/null || true; rm -rf "$DATA"; }
trap cleanup EXIT
for _ in $(seq 1 150); do curl -fsS "$BASE/healthz" >/dev/null 2>&1 && break; sleep 0.2; done

# check STATUS PATH [TEXT]: GET with the cookie jar; the body stays in $DATA/body.
check() {
  local got
  got="$(curl -sS -b "$JAR" -c "$JAR" -o "$DATA/body" -w '%{http_code}' "$BASE$2")"
  if [[ "$got" != "$1" ]]; then echo "FAIL GET $2 -> $got (want $1)"; FAILED=1; return; fi
  if [[ -n "${3:-}" ]] && ! grep -qF -- "$3" "$DATA/body"; then echo "FAIL GET $2 lacks \"$3\""; FAILED=1; return; fi
  echo "ok   GET $2 -> $got"
}
token() { curl -sS -b "$JAR" -c "$JAR" "$BASE$1" | grep -o 'name="csrf-token" content="[^"]*"' | head -n1 | sed 's/.*content="//;s/"$//'; }
# post PATH WANT-LOCATION-SUBSTRING key=value...: form POST that must redirect to WANT.
post() {
  local path="$1" want="$2"; shift 2
  local args=(--data-urlencode "_token=$TOKEN")
  for kv in "$@"; do args+=(--data-urlencode "$kv"); done
  local loc
  loc="$(curl -sS -b "$JAR" -c "$JAR" -o /dev/null -w '%{redirect_url}' "${args[@]}" "$BASE$path")"
  if [[ "$loc" == *"$want"* ]]; then echo "ok   POST $path -> $loc"; else echo "FAIL POST $path -> '$loc' (want *$want*)"; FAILED=1; fi
}
json() { # json PATH BODY: JSON POST with the page's CSRF token, must answer {"ok":true}
  local out
  out="$(curl -sS -b "$JAR" -c "$JAR" -H 'Content-Type: application/json' -H 'Accept: application/json' -H "X-CSRF-TOKEN: $TOKEN" -d "$2" "$BASE$1")"
  if [[ "$out" == *'"ok":true'* ]]; then echo "ok   POST $1 -> $out"; else echo "FAIL POST $1 -> $out"; FAILED=1; fi
}

check 200 /healthz
check 200 /ui8kit 'data-ui8kit="theme-toggle"'
check 404 /definitely-missing
check 302 /admin

case "$PRESET" in
  corporate)
    check 200 / "Services"; check 200 /services "Web design"; check 200 /cases; check 200 /team; check 200 /p/about
    TOKEN="$(token /contact)"
    post /contact /contact name=Smoke email=smoke@example.com message="Hello from smoke"
    ;;
  blog)
    check 200 / "SQLite"; check 200 /categories; check 200 /posts/sqlite-is-enough "Comments"
    TOKEN="$(token /posts/sqlite-is-enough)"
    post /posts/sqlite-is-enough/comments /posts/sqlite-is-enough author_name=Smoke body="Nice post"
    ;;
  shop)
    check 200 / "Gopher T-shirt"; check 200 /products/gopher-tshirt "Add to cart"
    PRODUCT="$(grep -o 'name="product_id" value="[^"]*"' "$DATA/body" | head -n1 | sed 's/.*value="//;s/"$//')"
    TOKEN="$(token /products/gopher-tshirt)"
    post /cart/add /cart product_id="$PRODUCT" quantity=2
    check 200 /cart '$50.00'
    check 200 /checkout "Place order"
    post /checkout /orders/FG- customer_name=Smoke email=smoke@example.com address="1 Main St"
    ;;
  crm|kanban) check 200 / "Admin panel" ;;
esac

TOKEN="$(token /admin/login)"
post /admin/login /admin email=admin@example.com password=password
check 200 /admin "Dashboard"

case "$PRESET" in
  crm)
    check 200 /app "Deals pipeline"
    TOKEN="$(grep -o 'name="csrf-token" content="[^"]*"' "$DATA/body" | sed 's/.*content="//;s/"$//')"
    DEAL="$(grep -o 'data-id="[^"]*"' "$DATA/body" | head -n1 | sed 's/data-id="//;s/"$//')"
    STAGE="$(grep -o 'data-column="[^"]*"' "$DATA/body" | tail -n1 | sed 's/data-column="//;s/"$//')"
    json /app/deals/move "{\"task\":\"$DEAL\",\"column\":\"$STAGE\",\"position\":0}"
    ;;
  kanban)
    check 200 /app "Product launch"
    check 200 /app/boards/product-launch "SQLite backups"
    TOKEN="$(grep -o 'name="csrf-token" content="[^"]*"' "$DATA/body" | sed 's/.*content="//;s/"$//')"
    COLUMN="$(grep -o 'data-column="[^"]*"' "$DATA/body" | head -n1 | sed 's/data-column="//;s/"$//')"
    post /app/boards/product-launch/tasks /app/boards/product-launch column_id="$COLUMN" title="Smoke card"
    check 200 /app/boards/product-launch "Smoke card"
    TOKEN="$(grep -o 'name="csrf-token" content="[^"]*"' "$DATA/body" | sed 's/.*content="//;s/"$//')"
    TASK="$(grep -o 'data-id="[^"]*"' "$DATA/body" | tail -n1 | sed 's/data-id="//;s/"$//')"
    LAST="$(grep -o 'data-column="[^"]*"' "$DATA/body" | tail -n1 | sed 's/data-column="//;s/"$//')"
    json /app/tasks/move "{\"task\":\"$TASK\",\"column\":\"$LAST\",\"position\":0}"
    ;;
esac

# Every admin resource index and create form renders.
for slug in $(curl -sS -b "$JAR" "$BASE/admin" | grep -o 'href="/admin/r/[a-z_-]*"' | sort -u | sed 's#href="/admin/r/##;s/"$//'); do
  check 200 "/admin/r/$slug"
  want=200; [[ "$slug" == order-items ]] && want=403 # read-only resource
  check "$want" "/admin/r/$slug/create"
done
check 200 /admin/types
check 200 /admin/media

if [[ "$FAILED" != 0 ]]; then tail -n 40 "$DATA/log"; echo "SMOKE FAILED: $PRESET"; exit 1; fi
echo "SMOKE OK: $PRESET"
