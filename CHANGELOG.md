# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html). While the version is `0.x`,
any release may contain breaking changes.

> Pre-release software: the starter evolves together with Laravel for Go (`go.laravel.com`).

## [Unreleased]

### Changed
- Managed mode, `/mcp` (mirror of Rust 9f242ab): `github.com/buildytech/mcp` is pinned to `v0.3.0` again (the same contract 0.3.0 as commit `1ffefbd`); contract re-vendored at ui8kit/contract `a929cbc`.
- Managed mode, commerce (mirror of Rust b396011): `orders:read` is never given to a token created without a scope list (`AgentScopes`, `managed:token-create` without `--scopes`), so an agent token cannot read customer emails over REST or MCP; name `orders:read` to read orders (ui8kit/contract `EXPLICIT_SCOPES_V1`).
- Deps: `golang.org/x/net` 0.62.0 -> 0.64.0 (GO-2026-7051, IDNA CPU use; govulncheck failed) and `golang.org/x/crypto` 0.59.0 -> 0.60.0 with it.
- Managed mode: `GET /api/v1/manifest` gives every field a Codex field type, as ui8kit/contract `CONTENT_FIELD_MANIFEST_V1` projects the panel types (`url` is `string` + rule `fastygo.codex/uri`, `money` is `number` + rule `fastygo.codex/money`, `email`/`date`/`image`/`file`/`slug`/`color` are `string` + `ui_hint`, `relation_many` is `relation` + `ui_hint: "many"`); a select lists its `options` and a required field says so. The built-in kinds' metadata follows (`integer`, `media`, `href`, `id`, `date` were not Codex types). **Breaking for API readers** that matched the old panel type names in the manifest; the panel is unchanged (from the Rust starter).
- `internal/admin`: `GET /media/{file}`, `MediaDir`, `Currency` and `FieldView` moved to `support.go` (`admin.SupportRoutes`, registered in every build); `FieldRow`, `BuildFields` and `ReservedSlugs` moved to `contenttypes.go`. The presets' `Panel` functions and option lists moved to `internal/presets/<p>/panel.go`, registered by `internal/presets/<p>_panel.go`; `presets.Preset` has no `Panel` field. The corporate panel tests moved to `tests/feature/corporate_admin_test.go`.
- `docs/managed.md`: the primary menu body is `{items: [{target: {kind: "page", id}}]}` (it said `items[].entry_id`).
- `docs/parity.md` (same file in both starters): the managed-mode row no longer says the starters are updated "independently, Go first"; it states the Rust-first rule. Admin-save revisions and the content of `get_dictionary`, which only this starter has, are in the single **Pending in Rust** row.
- From the Rust starter (laravel-rust 0.3.0): `deploy/Caddyfile.example` sets Caddy's upstream
  `transport http { keepalive 60s }`, below the app server's idle timeout (laravel/go 0.2.0: fixed
  2 minutes), and `deploy/README.md` explains it. `docs/parity.md` (same file in both starters)
  records the framework differences in the CSRF failure status (Rust 403 + `X-CSRF-Error`, Go 419),
  the server idle timeout and unknown-URI non-GET requests. No Go code changed; laravel/go stays 0.2.0.
- Managed mode: the MCP server comes from the shared contract `github.com/buildytech/mcp` v0.1.0
  (tools, scopes, presets, transport); the tool names, arguments and scopes are unchanged. CI runs
  the contract's conformance suite at the pinned version.
- Managed mode: entry `content` and `excerpt` written through the API or MCP are trimmed like the
  admin form trims them, so a save from either side keeps the same bytes.

### Added
- Managed mode, `/mcp` (mirror of Rust 2d4274f): the nine tools of buildytech/mcp contract 0.3.0 for routes the API already served: `list_content_types`, `get_content_type` (`types:read`), `create_content_type`, `update_content_type`, `delete_content_type` (`types:write`), `restore_revision` (`entries:write`), `delete_media` (`media:write`), `get_setting` (`settings:read`), `set_setting` (`settings:write`); 37 tools. `github.com/buildytech/mcp` is pinned to commit `1ffefbd` (pseudo-version; the contract is not tagged yet); the CI conformance job checks out the tag or the pseudo-version's commit. Contract re-vendored at ui8kit/contract `da743d4`; `/api/v1/mcp-tools.json` lists only the tools `/mcp` serves.
- Managed mode, build tag `commerce` (off by default; `go build -tags commerce .`, also with `headless`): the ui8kit/contract commerce records in `commerce_orders`, `commerce_order_lines`, `commerce_payments`, `commerce_refunds`, `commerce_entitlements` (the Rust starter's columns, integer `*_minor` money, one currency per record) and the read-only `GET /api/v1/orders` (newest first with lines; filters `status`, `customer_email`, `q`; paging) and `GET /api/v1/orders/{id}` (id or number), scope `orders:read`, which exists only in such a build. Its `openapi.json` keeps the order routes; a default build has no commerce tables, routes or scope. CI job `commerce`: vet, staticcheck and tests with the tag, then the contract check of the full and the headless commerce build on PostgreSQL with `EXTRA_SCOPES=orders:read`, which loads `scripts/contract-commerce.sql` (from the Rust starter).
- Managed mode: `GET /api/v1/users`, `GET /api/v1/users/{id}` and `GET /api/v1/roles`, read only, scope `users:read` (ui8kit/contract `d865cf6`: `user.schema.json`, `role.schema.json`). Users are the panel accounts (`admin_users`): display name, email, role, status and the sign-in identity (`password` with the login, `oidc` with the subject); never a password hash. Roles are `admin`, `editor` and `viewer` with the API scopes and panel capabilities each grants. A token created without `--scopes` does not get `users:read` (`AgentScopes`: every scope but `users:read` and `tokens:write`). Vendored contract moved to `d865cf6`; `scripts/contract-check.py` checks the three routes, a 404 against the shared `NotFound` response, and that no hash or secret is in the answers; `contract-check.sh` adds `users:read` and `$EXTRA_SCOPES` (from the Rust starter).
- Managed mode: `GET /api/v1/openapi.json` serves the ui8kit/contract `openapi.json` (every route with scope and response schema; `servers` `/api/v1`, no order routes) instead of the starter's short self-description, and the new `GET /api/v1/mcp-tools.json` the contract's `mcp-tools.json` (the tools `POST /mcp` implements, no `proposed` part); both vendored in ``internal/managed/contract`` at ui8kit/contract `1d1ee48` (`scripts/contract-sync.sh <commit>` moves the pin) (from the Rust starter).
- `scripts/contract-check.sh` + `scripts/contract-check.py` (the same files in both starters): start a managed build on PostgreSQL and validate its real answers against the contract's response schemas (JSON Schema 2020-12), the manifest's Codex field types and media width/height; CI `postgres` runs it on the full and the headless build.
- Media: uploads store the image's pixel size (`media.width`, `media.height`, nullable `BIGINT`, new migration `0001_01_01_000101_add_media_dimensions` in `database/migrations`), read from the PNG, JPEG or WebP header without decoding (`admin.ImageSize`), from the panel and from `POST /api/v1/media`. `GET|POST /api/v1/media` answer ui8kit/contract `media.schema.json` records with `width`, `height` and `created_at`. (from the Rust starter)
- Managed API, so a headless site can do everything the panel does (from the Rust starter): `GET|POST /api/v1/content-types`, `GET|PUT|DELETE /api/v1/content-types/{id}` (new scopes `types:read`, `types:write`, kept in this starter next to the `buildytech/mcp` contract's; the panel's field rules, shared through `admin.BuildFields`, `admin.SaveContentType`, `admin.DeleteContentType`); entries of a runtime content type (kind = its slug) are written through `POST|PUT|DELETE /api/v1/entries` with `metadata["field:<name>"]`; `POST /api/v1/revisions/{id}/restore` (`entries:write`; a deleted entry is re-created with its id); `DELETE /api/v1/media/{id}` (`media:write`; the file and the row); `GET|PUT /api/v1/settings/{key}` (`settings:read|write`; `title`/`site_name` refused, the title is `SITE_NAME`). All in `openapi.json`. The manifest says `capabilities: ["read", "write"]` and gives runtime types the slug field (it keeps to Codex `manifest.schema.json`). `AGENT_SCOPES` includes the two new scopes. MCP tools are unchanged (the contract is buildytech/mcp).
- Headless builds: the build tag `headless` leaves the admin panel out (no `/admin` routes, views or handlers, no first-admin seed, no Admin button); the public site, `/media/{file}`, the managed API and the tables stay. Corporate, blog and shop only: `headless` with `crm` or `kanban` (or with no preset tag) is a build error (`internal/admin/headless_guard.go`). `HEADLESS=1` for `scripts/export-preset.sh` (the export is headless without a tag), `scripts/smoke.sh` and the Makefile; a headless export has `"mode": "headless"` and `"admin": null` in `buildy.template.json` (the repository's template says `"mode": "full"` and describes the headless variant). CI: job `headless` (vet, staticcheck, tests, smoke, and a check that `headless,crm` and `headless,kanban` do not build), `preset <p> alone (full|headless)`, and a headless managed smoke in `postgres`. `tests/feature/headless_test.go`.
- `ADMIN_ENABLED` (default `true`): `false` turns the panel off at run time in a full build (`/admin` answers 404, no Admin button; the API stays).
- `TestManagedRouteGuard`: with the managed add-on mounted, `/api/v1…` and `/mcp` have no session or CSRF middleware (Bearer tokens instead), and every write there answers 401 without a token.
- Managed mode: `create_comment` (MCP, `comments:write`) and `POST /api/v1/comments`: a comment on
  a post, published as approved, sanitized like a visitor's comment.
- Managed mode: services take product metadata (`stage`, `action_label`, `action_href`,
  `secondary_action_label`, `secondary_action_href`) through the API and MCP; the manifest lists
  every kind's metadata keys (fields with `namespace: "metadata"`).
- Managed mode: `get_dictionary` answers the UI strings of `resources/lang`.
- Managed mode, phase 5: `GET /api/v1/graph` and the MCP tool `get_graph` (`graph:read`): routes,
  record types, entries and terms as nodes; parent, type, menu, category, tag and internal-link
  edges, for the BuildY Studio graph view.
- Managed mode, phases 3 and 4: REST writes for entries, terms, comments, menus and settings,
  `version` columns and a `revisions` table (a revision on every save, from the API, MCP, the
  BuildY Studio or the site admin), last-write-wins by default and `409` with a diff under
  `BUILDY_STRICT_VERSIONS=1`, image upload (`POST /api/v1/media`, PNG/JPEG/WebP up to 5 MB) and a
  stateless MCP server at `POST /mcp` with scope-filtered tools.
- Managed mode, phase 2: per-site API tokens (`api_tokens`, SHA-256 hashes only; scopes, expiry,
  immediate revoke, `last_used_at`), Bearer auth on `/api/v1` (bad token 401, missing scope 403),
  `entries:read` sees drafts and `comments:read` held comments, `/api/v1/tokens` and the
  `managed:token-create|list|revoke` commands. The add-on's migrations and commands are registered
  only on a managed project.
- BuildY managed-mode add-on, phase 1 (`internal/managed`, `docs/managed.md`): the read-only
  Codex v0.4.0 contract API under `/api/v1` (manifest, entries, terms, taxonomies, comments,
  menus, settings, dictionary, openapi.json), published content only, mounted only with
  `BUILDY_MANAGED=1` and a PostgreSQL `DATABASE_URL` (404 otherwise). Answers are validated
  against the schema.buildy.tw schemas in `tests/feature/managed_*_test.go`. This phase was built
  in the Go starter before the rule that the Rust starter is the reference (`docs/parity.md`).
- The Rust starter is the reference: rule in `AGENTS.md`; `docs/parity.md` is one file shared by
  both repositories (what is the same, and every difference with its reason).
- Presets as build tags (`-tags blog`), `make check PRESET=…`, `make test-preset`; single-preset
  export `scripts/export-preset.sh <preset> <dir|.zip>` / `make export`, `buildy.template.json`,
  CI job `preset <p> alone` (all as in Rust).
- HTML snapshots of the same 11 pages as Rust (`tests/snapshots/*.html`, `make snapshots`).
- Permission matrix test (`tests/feature/permissions_test.go`), asset URL tests
  (`tests/feature/assets_test.go`).
- `ASSET_URL` path prefix for CSS/JS; assets at `/vendor/ui8kit/ui8kit.css` and `/vendor/ui/*.js`
  with `?id=` hashes, as in Rust.
- Optional `Dockerfile` and `.dockerignore`, deploy guide section 7 "Docker (optional)".
- Docs: `docs/admin.md`, `docs/architecture.md`, `docs/auth.md`, `docs/presets/*.md`.
- Skills: `skills/fastygo-laravel-starter/SKILL.md`, `.cursor/skills/add-component`,
  `add-content-type`, `add-field-type`; `.editorconfig`.
- Tailwind CLI 4.3.5 pinned with its official SHA256 and downloaded by `scripts/css.sh` into
  `.tools/` (CI uses the script); `make css-check`, part of `make verify`.
- Go port of fastyrusty/starter on Laravel for Go v0.2.0: one binary with embedded views, CSS,
  JS and migrations; pure-Go SQLite.
- Five presets (`corporate`, `blog`, `shop`, `crm`, `kanban`) with the same routes and seed data
  as the Rust starter.
- Filament-style admin: resources with forms, tables, search, filters, sorting, pagination,
  bulk and row actions; dashboard widgets; policies (`admin`, `editor`); content types published
  at `/c/<slug>`; media library; Markdown editor with server-rendered preview; `admin:user`.
- Production safety: generated `initial-admin-password` (0600) when no strong `ADMIN_PASSWORD`,
  the default password never signs in, only the `APP_URL` host is answered, CSRF on every POST,
  throttled login and public forms, security headers.
- Views on the UI8Kit Go kit (`internal/ui8kit`, ui8kit CLI 3.7.1) through `html/template`
  with `ViewFuncs` = `blocks.Funcs()`, Tailwind v4 CSS, theme toggle, `/ui8kit` showcase.
- ui8px 0.5.0 gate (`make ui8px`, 0 violations) with documented app-level deviations.
- Unit and feature tests (presets, admin, shop checkout and oversell race, boards, CRM,
  comments, route guard), race detector, coverage floors.
- CI: gofmt, vet, staticcheck, govulncheck, `go mod tidy -diff`, race tests with coverage,
  smoke test per preset, kit/CSS/ui8px checks, Windows smoke. Release workflow for Linux, macOS
  and Windows with a tag == version check. Dependabot with PRs off, CODEOWNERS.
- Deploy guide and files: systemd unit, Caddyfile, env example, journald drop-in, backup script.
- README with development-status notice, AGENTS.md, `.cursor/rules` and `.cursor/skills`,
  SECURITY, CONTRIBUTING, `docs/RELEASING.md`, `docs/ui8kit.md`, `docs/laravel-go-gaps.md`.
- PostgreSQL support next to SQLite (the default): `DB_CONNECTION=postgres` with
  `DATABASE_URL=postgres://…`. Both drivers are pure Go and compiled into the one binary (no build
  tag, no CGO). `DB_CONNECTION` is checked against the URL scheme at start.
- `docs/contracts.md` (storage contract, schema-builder migrations, portable SQL rules,
  PostgreSQL) and `docs/parity.md` (the Go starter and fastyrusty/starter keep the same features
  and storage contract; known differences).
- CI job `postgres` (service `postgres:17`, `scripts/postgres.sh`): all tests on PostgreSQL
  (`TEST_DATABASE_URL`), the smoke test of every preset, and `scripts/schema-parity.py`, which
  compares the schemas built on SQLite and PostgreSQL. `make postgres` runs it locally.
- Tests: CRUD, content type and storage-contract (`TestSchemaKeepsTheStorageContract`) tests that
  run on either engine; `deploy/backup.sh` dumps PostgreSQL with `pg_dump` when `DATABASE_URL` is a
  postgres URL.
- UI dictionary `resources/lang/en.json` (contract `DictionaryV04`) with the `t` view helper and
  `text.T` in Go; UI strings in views, handlers, flash messages, `render.go` and `ui.js`
  come from it; `ui.js` reads its strings from `data-*` attributes. Admin chrome (nav group
  labels, Yes/No, Delete, default type fields) uses `text.T` too. Resource definitions in
  Panel funcs, CLI output and seed data are not migrated. A test fails on literal text in
  views and unknown keys.
- Branded error pages (`errors/4xx`, `errors/5xx`) on kit primitives, tokens and the dictionary,
  sharing the `errors.page` partial.
- UI8Kit contract v0.6.0 rules and skills vendored into `.cursor/` with provenance
  (`.cursor/UI8KIT-CONTRACT.md`).

### Changed
- Migrations: one file per migration with the Rust names; `admin_users.password_hash`, no
  `remember_token` column (remember-me removed), no cache tables, unquoted numeric defaults: the
  schema is now identical to Rust's. `scripts/schema-parity.py` is Rust's file unchanged.
- `scripts/smoke.sh` is Rust's script (admin record create, markdown preview, generated
  first-admin password); `make smoke` uses `./site`.
- Money shows thousands separators (`$1,250.50`) and `₽` like Rust's `ui::money`.
- Makefile targets, `scripts/verify.sh` and CI job names follow Rust (`verify`, `ui8kit`, `deny`,
  `msrv`, `coverage`, `windows`, `presets`, `postgres`); `.env.example` and
  `deploy/site.env.example` mirror Rust's.
- `resources/css/site.css` → `resources/css/index.css`, built CSS at `resources/assets/ui8kit.css`.
- Migrations: string columns are `text` (keys, timestamps, slugs…) like the Rust twin instead of
  sized `varchar`; the `sessions` table is created by the starter with a text `user_id` (the
  framework's `BIGINT` rejects ULID ids on PostgreSQL). Still the schema builder only, no
  hand-written DDL. The initial migrations were rewritten in place (no release yet).
- Queries: every `ORDER BY` ends with `id` (stable pages on both engines), the blog orders by
  `coalesce(published_at, created_at)`, the admin account is one `Upsert`, `MoveTo` locks its
  rows with `LockForUpdate`.
- One document shell (`resources/views/document.html`) replaces three copies of the raw
  `<html>`/`<head>`.
- ARIA through primitive props: pagination and pagers are `link` with `AriaCurrent`/`Rel`,
  editor tabs use `AriaControls`, external links use `External`. `aria-sort`, `aria-selected`,
  `aria-busy` and toolbar `aria-controls` stay in `Attrs` as an app-level deviation (the kit is
  not changed), recorded in `docs/ui8kit.md`.
- Datalist options render through `select_option`; the Markdown toolbar uses Lucide icons and
  `rc button layout icon`; classes go only through `Class`.
- Layout through `rc` recipes (`stack`, `group`, `grid`, `title`), including the admin field
  panel; admin tables use the kit `table`, `table-cell` and `table-head-cell` recipes;
  `app-table`, `app-rule` and `app-rule-top` CSS removed.
- ui8px is built from the pinned commit `7e5eb9a` (tag v0.5.0); the script refuses another tree.
- `docs/ui8kit.md` quotes the owner's permission verbatim in Russian (2026-12-05 00:46
  Europe/Moscow) with an English translation, and lists the exceptions pending contract
  confirmation (`template data-repeat`, `template.HTML` after bluemonday, the sanitized
  preview `innerHTML` in `ui.js`).
- Issues, wiki and projects are disabled; only private vulnerability reports are open.
- `site serve --help` no longer migrates or seeds the data directory.

### Fixed
- Managed mode: a 404 of the API answers the contract body `{error: "not_found", message: "not found"}` (`components/responses/NotFound`), as the Rust starter does; it was the framework's bare 404. Found by the contract check on `GET /users/{id}`.
- Managed mode: the API serves the running preset's entry kinds only, as the Rust starter does (`managed.Site.Kinds`: blog `post`; corporate `page`, `service`, `case`). Every preset's tables exist in every database, so a blog site listed services and cases in its manifest and entries, pages in its primary menu; a corporate site served blog taxonomies and comments. Test: `tests/feature/managed_kinds_blog_test.go`.
- The default SQLite URL opens on Windows (`sqlite://D:/…`).
- Tailwind no longer scans docs and agent notes, so documentation edits do not change `site.css`.

[Unreleased]: https://github.com/fastygo/laravel-starter/commits/main
