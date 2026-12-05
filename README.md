# FastyGo Laravel starter

> **Development status: raw, pre-release.** This starter is in active development and evolves
> together with [Laravel for Go](https://github.com/laravel/go) (`go.laravel.com`, currently
> v0.2.0), which is itself young and changing. The API, layout and data model may change
> without notice. Not for production use yet. Issues and pull requests are closed for now;
> report vulnerabilities via [SECURITY.md](SECURITY.md).

A website as **one Go binary**: Laravel for Go + SQLite (pure Go, no CGO) + server-rendered
`html/template` views built on the [UI8Kit](https://ui8kit.com) Go kit + a Filament-style admin
panel. Views, CSS, JS and migrations are embedded, so you copy one file to a server and run it.
It is the Go twin of [fastyrusty/starter](https://github.com/fastyrusty/starter): same presets,
routes, seed data and admin.

Five presets share the code. Pick one with `APP_PRESET` or `--preset`:

| Preset | What you get |
|---|---|
| `corporate` | services, cases, team, pages, contact form → leads |
| `blog` | Markdown posts, categories, tags, moderated comments |
| `shop` | catalog, session cart, checkout → orders (no payment) |
| `crm` | companies, contacts, drag-and-drop deals pipeline |
| `kanban` | boards, columns, drag-and-drop tasks |

Every preset includes `/admin` (resources with forms, tables, search, filters, sorting,
pagination, bulk and row actions, dashboard widgets, policies per role), runtime **content
types** (define fields in the admin, records are validated by that schema and published at
`/c/<type>`), a media library, a Markdown editor with live preview, and local admin accounts
with roles (`admin`, `editor`). `/ui8kit` shows the UI8Kit registry blocks.

## Quick start

```sh
make dev PRESET=blog            # or: go run . dev --preset blog --port 8000
open http://localhost:8000      # admin: /admin  (admin@example.com / password)
```

The first start creates `storage/app/database.sqlite`, runs the migrations and seeds demo
content. `GET /healthz` returns 200 when the server is ready.

### PostgreSQL

SQLite is the default. The same binary runs on PostgreSQL (pure-Go driver, no build tag, no CGO):

```sh
DB_CONNECTION=postgres DATABASE_URL=postgres://user:pass@127.0.0.1/site go run . dev --preset blog
```

The URL's scheme selects the driver; `DB_CONNECTION` is optional and must agree with it. The schema
is built by the framework's schema builder on both databases and checked for parity in CI;
see [`docs/contracts.md`](docs/contracts.md). `make postgres` runs the tests, the smoke test of every
preset and the schema parity check on a real PostgreSQL (`PGHOST`, `PGUSER`, `PGPASSWORD`; the user
needs `CREATEDB`).

A built binary works the same without a checkout:

```sh
make build
./site --preset shop --port 8080     # data in the user data dir (…/fastygo-site)
./site admin:user me@example.com     # asks for the password
./site --version
./site list
```

A plain `site serve` runs with `APP_ENV=production`: the default password `password` does
not sign in there, and the app answers only the host in `APP_URL`. Set `ADMIN_PASSWORD`
(12+ characters) before the first start, or read the generated one from
`<data dir>/initial-admin-password`, then change it with `admin:user`.

## Develop

```sh
make check PRESET=shop        # vet one preset (build tag) while editing
make verify       # gofmt check + vet/staticcheck + tests + build + CSS check
make test
make snapshots    # re-record the HTML snapshots after an intended change
make smoke PRESET=corporate   # curl end-to-end check against a fresh binary
make export PRESET=shop OUT=/tmp/shop.zip   # single-preset project (scripts/export-preset.sh)
make postgres     # tests + smoke + schema parity on a real PostgreSQL (see PostgreSQL above)
make css          # rebuild resources/assets/ui8kit.css (standalone Tailwind v4, pinned)
make ui8px        # ui8px 0.5.0 lint of every view
```

Start with [`AGENTS.md`](AGENTS.md): layout, rules and recipes (also for AI agents).
More: [`docs/architecture.md`](docs/architecture.md), [`docs/admin.md`](docs/admin.md),
[`docs/auth.md`](docs/auth.md), [`docs/presets/`](docs/presets/),
[`docs/ui8kit.md`](docs/ui8kit.md) (kit usage, raw tags, ui8px deviations),
[`docs/contracts.md`](docs/contracts.md) (portable SQL, PostgreSQL),
[`docs/parity.md`](docs/parity.md) (the Rust reference and every difference),
[`docs/laravel-go-gaps.md`](docs/laravel-go-gaps.md), [`deploy/README.md`](deploy/README.md).

## Repository

```
main.go             entry point: boot (data dir, env, flags), then laravel.Run
bootstrap/          Laravel options: routes, middleware, view funcs (exactly blocks.Funcs()), assets
internal/boot/      data dir, app key, presets and flags before the framework starts
internal/presets/   one package per preset (handlers, routes, admin resources; build tag per preset), board/
internal/admin/     admin panel: resources, fields, tables, policies, content types, media
internal/site/      shared site code: view rendering and helper funcs, content types, data helpers
internal/ui8kit/    installed UI8Kit Go kit (npx ui8kit add), never edited by hand
database/           migrations and seeders
resources/views/    html/template views (public, admin) on UI8Kit primitives
resources/assets/   built ui8kit.css (embedded, served at /vendor/ui8kit/…)
resources/public/   theme.js, ui.js (embedded, served at /vendor/ui/…)
resources/css/      Tailwind v4 entry
tests/feature/      feature tests (laraveltest), permission matrix, route guard, snapshots
tests/snapshots/    HTML snapshots of key pages
deploy/             systemd, Caddy, backups, deploy guide (Dockerfile at the root, optional)
```

## Deploy

See [`deploy/README.md`](deploy/README.md): binary + systemd (or Incus), Caddy for TLS,
SQLite data directory, backups. Tagging `v*` builds binaries for Linux, macOS and Windows
(`.github/workflows/release.yml`); see [`docs/RELEASING.md`](docs/RELEASING.md).

## License

MIT, see [LICENSE](LICENSE).
