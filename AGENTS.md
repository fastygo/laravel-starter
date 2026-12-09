# AGENTS.md — FastyGo Laravel starter

One Go binary: Laravel for Go (`go.laravel.com` v0.2.0) + SQLite (default) or PostgreSQL + `html/template` views on the
UI8Kit Go kit + a Filament-style admin. Five presets (`corporate`, `blog`, `shop`, `crm`,
`kanban`) share the code. Raw, pre-release: it evolves with laravel/go.

## Go repeats the Rust reference

This starter repeats [fastyrusty/starter](https://github.com/fastyrusty/starter), the reference.
Every change lands in the Rust starter first and is mirrored here in the same session, with the
same names (paths, scripts, Makefile targets, env vars, docs, CI job names, snapshot pages, commit
messages). `docs/parity.md` is identical in both repositories and is updated in the same commit
as the change. A difference is allowed only when the language or the framework forces it, and
then it gets a row with the reason in `docs/parity.md`; what laravel/go cannot do goes into
`docs/laravel-go-gaps.md` too. Never develop a feature here on its own.

## Commands

```sh
make check PRESET=shop         # fast loop while editing: vet one preset (build tag)
make test-preset PRESET=shop   # that preset's tests only
make verify                    # REQUIRED before you finish: gofmt check + vet/staticcheck + tests + build + CSS check
make snapshots                 # re-record HTML snapshots after an intended change, then read the diff
make coverage                  # race tests with coverage floors (scripts/coverage.sh), as CI runs it
make dev PRESET=blog PORT=8000 # dev server on 127.0.0.1:8000; GET /healthz = 200 when ready
make test                      # go test ./...
make smoke PRESET=shop         # curl end-to-end check (starts the binary on a temp data dir)
make release                   # ./site, single binary (CGO off)
make css                       # rebuild resources/assets/ui8kit.css after class changes (CI checks it)
make ui8px                     # ui8px 0.5.0 lint of every view, must be 0 violations
make postgres                  # tests, smoke and schema parity on a real PostgreSQL
make vet test HEADLESS=1 PRESET=blog  # the headless build (no admin panel) of one preset
scripts/verify.sh              # same as make verify, without make
```

`go run . dev --preset blog --port 4000` is the preview contract: binds `127.0.0.1`, port from
`--port` or `PORT`, migrates and seeds automatically, ready when `GET /healthz` returns 200.
Admin login on a fresh database: `admin@example.com` / `password` (`ADMIN_EMAIL`,
`ADMIN_PASSWORD`) in `dev`/local only. With `APP_ENV=production` (also the default of a plain
`site serve`) the password `password` never signs in, and `db:seed` gives the first admin a
random password in `$APP_DATA_DIR/initial-admin-password` (0600) unless `ADMIN_PASSWORD` is
12+ characters. Other commands: `site migrate`, `site db:seed`, `site admin:user <email>
[--role admin|editor]` (password asked in a terminal or read from stdin, never argv),
`site --help`, `site --version`.

**Headless** (build tag `headless`, corporate/blog/shop only): no `/admin` routes, views or
handlers; the public site, `/media/{file}`, the managed API and the tables stay. Build with
`go build -tags headless,blog -o site .` or `make build HEADLESS=1 PRESET=blog`; export with
`HEADLESS=1 scripts/export-preset.sh blog <out>` (a plain `go build` of the export is headless). A
full build turns the panel off at run time with `ADMIN_ENABLED=false`. Panel-only code lives in
files with `//go:build !headless`; details in `docs/admin.md` ("Without the panel").

## Layout

```
main.go                binary entry; boot.Prepare (flags → env), migrate+seed, Laravel's CLI
internal/boot/         --preset/--port/--host/--data-dir, data dir, APP_KEY file, DB_CONNECTION check
bootstrap/app.go       users, views, assets (/vendor/ui8kit, /vendor/ui), view funcs, routes, /healthz
services/              Services (APP_PRESET, SITE_NAME, ADMIN_*, ASSET_URL, TRUSTED_PROXIES, ...)
internal/presets/presets.go   registry: compiled presets, panel(), routes(), seed() dispatch, Settings resource
internal/presets/<p>.go       registers one preset (build tag <p>)
internal/presets/<p>/         one preset: typed inputs, admin resources, public handlers, seed data
internal/presets/shop/checkout.go  the shop's order rules (cart items, stock check, total, PlaceOrder)
internal/presets/board/       shared drag-and-drop board (crm, kanban; build tags crm || kanban)
internal/site/         View() with layout data, view helpers, /c/{type} content pages, data helpers
database/migrations/   schema builder migrations, one file per migration (same names as Rust); add new files, never edit shipped ones
database/migrations/migrations.go  key/stamps/ref/owned column conventions
database/seeders/      db:seed: first admin + preset demo data (idempotent)
resources/views/       templates (`<dir>.<name>`), html/template on the UI8Kit Go kit
resources/css/         Tailwind entry index.css (+ theme, kit, brand, app) -> resources/assets/ui8kit.css (`make css`)
resources/public/      theme.js, ui.js;  resources/lang/en.json: the ui dictionary (DictionaryV04)
internal/ui8kit/       GENERATED by `npx ui8kit@3.7.1 add`: never edit by hand
.ui8px/policy/         ui8px class policy (preset ui8kit + app-level deltas); `make ui8px`
internal/admin/        admin panel: schema.go (Field/Column/Table), resource.go, http.go, policy.go
                       (POST /admin/markdown/preview renders the editor's Preview tab)
tests/feature/<p>_test.go   feature tests per preset (build tag <p>), plus admin, crud, presets
tests/feature/routes_test.go       walks the route table: admin middleware, CSRF (419), throttle on public writes
tests/feature/permissions_test.go  role × action matrix over HTTP (the spec of the policies)
tests/feature/snapshots_test.go    HTML snapshots of key pages (tests/snapshots/*.html)
tests/feature/assets_test.go       UI asset URLs are root-relative; ASSET_URL prefix
scripts/smoke.sh       curl smoke test; scripts/export-preset.sh single-preset export
docs/                  architecture (request flow map), per-preset docs, admin, contracts, auth, gaps, parity
deploy/                systemd unit, Caddyfile, env example, deploy README; Dockerfile (optional image)
```

## Rules

1. Never invent APIs. Use only what `go.laravel.com` v0.2.0 and the installed kit export; read
   the module source under `$(go env GOMODCACHE)/go.laravel.com@v0.2.0`. Record framework gaps in
   `docs/laravel-go-gaps.md`.
2. Views: kit primitives and blocks through `ui8kit_render`, classes through `rc` recipes and
   `ui8kit_cn`; classes only through the `Class` key. State through primitive props
   (`AriaCurrent`, `AriaControls`, …). No custom `ui-*` macros. Raw tags only where no primitive
   exists (the document shell lives once, in `resources/views/document.html`); add each to the
   table in `docs/ui8kit.md`.
3. Texts: no literal interface text in views or handlers; add the message to
   `resources/lang/en.json` (DictionaryV04) and use `{{t "area.key" args…}}` / `text.T`. ui.js gets
   strings through data attributes. `go test ./internal/text` fails on literal text.
4. ui8px: `make ui8px` must stay at 0 violations. App-level deviations go into
   `.ui8px/policy/allowed.json` and `docs/ui8kit.md` with a reason; never in blocks or layouts.
5. Security: never turn user input into `template.HTML`, `template.URL` or `template.JS`.
   Markdown is rendered and sanitised in `internal/admin/markdown.go`. Every POST is CSRF
   protected; public forms and login are throttled. Production answers only the `APP_URL` host
   and never accepts the default password.
6. Admin access goes through policies (`internal/admin/policy.go`): `admin` everything,
   `editor` content only. Add a test when you add a resource or an action.
7. Migrations only add (tables, columns), so a rolled-back binary keeps working. They use the
   schema builder, never hand-written DDL, and keep the storage contract (`docs/contracts.md`).
8. Portable SQL: every query and migration must run on SQLite and PostgreSQL. Use the query
   builder with `?` placeholders; ids are ULIDs made in Go, booleans are `0`/`1`, timestamps are
   ISO text, search is `WhereLike(…, false)`, upserts are `Upsert`, every `ORDER BY` ends with `id`,
   multi-row writes sit in `db.Transaction` (lock with `LockForUpdate`). No raw SQL strings, no
   `datetime('now')`, `json_extract`, `AUTOINCREMENT` or `::casts`. Run `make postgres` (or at
   least `TEST_DATABASE_URL=postgres://… go test ./...`) when you touch SQL; CI runs it.
9. Parity: see "Go repeats the Rust reference" above; `docs/parity.md` changes in the same commit.
10. Run `gofmt -w` on changed files, then `make verify` before every commit. Commit to `main` only.
11. After changing views or CSS classes run `make css` (Tailwind v4.3.5) and commit the CSS.

## Recipes

- **Page**: handler in the preset package → route in its `Routes` → view in
  `resources/views/<preset>/` → feature test in `tests/feature/<preset>_test.go`.
- **Admin resource**: build it with `admin.NewResource("slug")…` (fields, columns, filters,
  group, icon) and add it in the preset's `Panel(p *admin.Panel)` with `p.Add(...)` → test create/validate/permissions in
  `tests/feature/<preset>_test.go`.
- **Field type**: add it to `internal/admin/schema.go` (`FieldType`, `ParseFieldType`) and its
  validation/storage in `internal/admin/values.go` and
  `resources/views/admin/field.html` (input) → unit test in `internal/admin/admin_test.go`.
- **Content type**: no code; define it in `/admin/types`. Records publish at `/c/<slug>`.
- **Upgrade laravel/go**: bump `go.mod`, `go mod tidy`, read the framework changelog, run
  `make verify`, update `docs/laravel-go-gaps.md` and `CHANGELOG.md`.

More: `.cursor/rules/`, `.cursor/skills/` (starter recipes, plus the UI8Kit contract v0.6.0 rules
`00-ui8kit-core`…`05-checks-baselines` and `ui8kit-*` skills, vendored unchanged; provenance and
starter deviations in `.cursor/UI8KIT-CONTRACT.md` and `docs/ui8kit.md`), `.agents/skills/` (generic laravel/go
skills from the skeleton: this app renders `html/template` views, not Inertia), `docs/`.
