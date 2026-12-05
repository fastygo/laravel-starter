---
name: build-test-lint
description: Build, test and lint the starter the way CI does.
---
- `make verify` — gofmt, vet, staticcheck, race tests with coverage floors, build, smoke.
- `make css` / `scripts/css.sh --check` — Tailwind v4.3.5 (`TAILWIND=/path/to/tailwindcss`).
- `make ui8px` — ui8px 0.5.0 built from github.com/ui8kit/ui8px-cli into `.tools/`; 0 violations.
- `make postgres` — tests, smoke of every preset and `scripts/schema-parity.py` on a real PostgreSQL (`PGHOST PGPORT PGUSER PGPASSWORD`, `CREATEDB`); run it when you touch SQL or migrations. `TEST_DATABASE_URL=postgres://… go test ./...` runs the tests alone.
- `govulncheck ./...` and `go mod tidy -diff` — as in CI.
- CI: `.github/workflows/ci.yml` (verify, test, smoke per preset, postgres, ui8kit, windows smoke).
  Watch with `gh run watch --repo fastygo/laravel-starter`.
