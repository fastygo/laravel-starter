# AGENTS.md — FastyGo Laravel starter

One Go binary: Laravel for Go (`go.laravel.com` v0.2.0) + SQLite (default) or PostgreSQL + `html/template` views on the
UI8Kit Go kit + a Filament-style admin. Five presets (`corporate`, `blog`, `shop`, `crm`,
`kanban`) share the code. Raw, pre-release: it evolves with laravel/go.

## Layout

- `main.go` — `boot.Prepare` (flags, data dir, app key, preset env), then `laravel.Run`.
- `bootstrap/app.go` — `Options()` (ViewFuncs = exactly `blocks.Funcs()`, assets, web) and
  `Register` (routes per preset, `app.ViewFuncs(site.Funcs)`, middleware, commands).
- `internal/boot/` — everything before the framework starts (`--preset/--port/--host/--data-dir`,
  `dev`, `AUTO_MIGRATE` only for `serve`).
- `internal/presets/<name>/` — public handlers, routes and admin resources of one preset.
- `internal/admin/` — resources, fields, tables, policies, content types, media, users, Markdown.
- `internal/site/` — view rendering, template helpers, content types, boards.
- `internal/ui8kit/` — installed UI8Kit kit. **Never edit by hand**; update with `npx ui8kit@3.7.1`.
- `database/migrations`, `database/seeders` — schema (schema builder) and seed data (same as the Rust twin).
- `resources/views/` — templates; `resources/css/` Tailwind entry; `resources/assets/ui8kit.css`
  built CSS (served at `/vendor/ui8kit/…`); `resources/public/` `theme.js` + `ui.js` (served at
  `/vendor/ui/…`); all embedded. Link them with `asset_path "ui8kit" "ui8kit.css"` / `ui_asset
  "ui.js"` (root-relative `/vendor/…?id=…`). If the app is served under a path prefix, set
  `ASSET_URL` to that prefix with no trailing slash (for example `/p/abc`).
- `tests/feature/` — laraveltest feature tests; unit tests sit next to the code.
- `deploy/` — systemd, Caddy, journald, backup script, guide.

## Commands

```sh
make dev PRESET=shop     # dev server, data in storage/app
make verify              # what CI runs: fmt, vet, staticcheck, race+coverage floors, build, smoke
make test | race | coverage | smoke PRESET=blog | smoke-all | css | ui8px
go run . list            # framework + app commands (migrate, db:seed, admin:user, …)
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
9. Parity: this starter and fastyrusty/starter keep the same features and storage contract. A
   feature, schema or contract change lands in both or is recorded in `docs/parity.md`.
10. Run `gofmt -w` on changed files, then `make verify` before every commit. Commit to `main` only.
11. After changing views or CSS classes run `make css` (Tailwind v4.3.5) and commit the CSS.

## Recipes

- **Page**: handler in the preset package → route in its `Routes` → view in
  `resources/views/<preset>/` → feature test in `tests/feature/presets_test.go`.
- **Admin resource**: build it with `admin.NewResource("slug")…` (fields, columns, filters,
  group, icon) and add it in the preset's `Panel(p *admin.Panel)` with `p.Add(...)` → test create/validate/permissions in
  `tests/feature/admin_test.go`.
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
