#!/usr/bin/env bash
# Run the starter on a real PostgreSQL: all tests (TEST_DATABASE_URL), the smoke test of every
# preset (DB_CONNECTION=postgres) and the SQLite-vs-PostgreSQL schema parity check. CI's `postgres`
# job runs exactly this against its postgres:17 service.
#
#   PGHOST=127.0.0.1 PGPORT=5432 PGUSER=site PGPASSWORD=site scripts/postgres.sh
#
# The user needs CREATEDB (the framework derives site_test_N from the test URL, and the script
# creates site_<preset> and site_parity). psql and python3 must be installed. Pass presets to
# limit the smoke run: scripts/postgres.sh shop blog
set -euo pipefail
cd "$(dirname "$0")/.."
HOST="${PGHOST:-127.0.0.1}"; PORT="${PGPORT:-5432}"; USER_="${PGUSER:-site}"; PASS="${PGPASSWORD:-site}"
export PGHOST="$HOST" PGPORT="$PORT" PGUSER="$USER_" PGPASSWORD="$PASS"
URL() { echo "postgres://$USER_:$PASS@$HOST:$PORT/$1"; }
PRESETS=("$@"); [[ ${#PRESETS[@]} -gt 0 ]] || PRESETS=(crm kanban blog corporate shop)

CGO_ENABLED=0 go build -o site .
echo "== tests on PostgreSQL"
TEST_DATABASE_URL="$(URL site_test)" go test -count=1 ./...
for p in "${PRESETS[@]}"; do
  echo "== smoke $p on PostgreSQL"
  psql -d postgres -q -c "DROP DATABASE IF EXISTS site_$p" -c "CREATE DATABASE site_$p"
  DB_CONNECTION=postgres DATABASE_URL="$(URL "site_$p")" BIN=./site scripts/smoke.sh "$p"
done
echo "== schema parity"
psql -d postgres -q -c "DROP DATABASE IF EXISTS site_parity" -c "CREATE DATABASE site_parity"
data="$(mktemp -d)"
trap 'rm -rf "$data"' EXIT
DB_CONNECTION=sqlite ./site migrate --force --data-dir "$data"
DB_CONNECTION=postgres DATABASE_URL="$(URL site_parity)" ./site migrate --force --data-dir "$data"
python3 scripts/schema-parity.py "$data/database.sqlite" site_parity
