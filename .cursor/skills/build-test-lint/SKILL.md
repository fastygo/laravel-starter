---
name: build-test-lint
description: Build, run, test, lint and smoke-test the starter; fix common failures. Use before finishing any change and when a build or test fails.
---

# Build, test, lint

| Goal | Command |
|---|---|
| Fast loop while editing | `make check PRESET=shop`, then `make test-preset PRESET=shop` |
| Everything required | `make verify` (gofmt check, vet, tests, build, CSS check) |
| HTML snapshots changed on purpose | `make snapshots`, then read `git diff tests/snapshots` |
| Route protection / permissions | `go test ./tests/feature -run 'TestRouteGuard|TestRolesMatch'` |
| Coverage with floors | `make coverage` |
| Format | `make fmt` |
| Lint only | `make lint` (vet + staticcheck) |
| Tests | `make test`, one test: `go test ./tests/feature -run TestBlog` |
| One preset alone | `go build -tags blog -o site .` |
| Dev server | `make dev PRESET=shop PORT=8000` → http://localhost:8000, `/admin` (admin@example.com / password) |
| End-to-end curl | `make smoke PRESET=shop` |
| PostgreSQL | `make postgres` (tests, smoke, schema parity; `PGHOST PGPORT PGUSER PGPASSWORD`, `CREATEDB`) |
| Release binary | `make release` → `./site` |
| Fresh local data | `make clean-data` |

Offline: `go mod download` first. CI also runs `govulncheck ./...` and `go mod tidy -diff`.

Common failures:

- `snapshot … differs`: the page HTML changed. If intended, `make snapshots` and commit the
  `.html` diff; if not, fix the template. Random order in a list means a query without `OrderBy`.
- `TestRouteGuard` lists a route: add the admin middleware / a throttle to it.
- `func … is unused (U1000)` only in a preset export: move the helper into the preset's tagged
  file, or keep it with a `//lint:ignore U1000 reason`.
- *template: … no such template* — the view name uses dots (`corporate.pricing`) and the file
  must `{{define}}` every block it renders.
- *NOT NULL constraint failed* — give the field a `WithDefault`, or make the column nullable in a new migration.
- *400 Bad Request* in production — the request host differs from `APP_URL`.
- *419 / CSRF* — the form lacks `{{csrfField}}` or JS lacks the `X-CSRF-TOKEN` header.
- *address already in use* — another process holds the port; pick another `PORT`.
