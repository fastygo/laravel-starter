# Laravel for Go: gaps and workarounds

The starter targets `go.laravel.com` **v0.2.0** (Go 1.27). Laravel for Go is young; this file
lists where the starter works around the framework or differs from the Rust twin
(fastyrusty/starter). Nothing here uses an invented API: every call is in v0.2.0. Re-check this
list on every framework upgrade.

| Topic | In v0.2.0 | What the starter does |
|---|---|---|
| Exact root route | `"/{$}"` is rejected by the router | routes use `"/"`; the route-guard test checks every registered route |
| Services | `laravel.BuildServices` stores a pointer to the value `New` returns | `services.New` returns a value; read it with `laravel.ServicesOf[*Services]` |
| Shared view partials | the view loader resolves templates by view name; no global partials directory | shared partials are standalone views (`document`, `form.field`, `admin.field`, `admin.types.row`, `errors.page`) |
| Auth password column | `auth.ModelUsers` writes rehashed passwords to a `password` column and remember tokens to `remember_token`; the guard reads the `Password` and `RememberToken` struct fields by name | `models.AdminUsers` embeds `ModelUsers` and overrides `UpdatePassword` (writes `password_hash`) and `UpdateRememberToken` (not stored); the model maps `Password` to `password_hash` and skips `RememberToken` (`db:"-"`), so the columns are the Rust twin's |
| OIDC / OAuth sign-in | no OIDC client package | `ADMIN_AUTH=oidc` answers 501; local accounts only |
| Help flags | `serve --help` still boots the app | `internal/boot` skips auto-migrate when `-h/--help` is present (other commands still create `app.key` and `media/` in the data dir) |
| Test client | `laraveltest` sends `Sec-Fetch-Site: same-origin`, which passes CSRF | CSRF tests send `Sec-Fetch-Site: cross-site` to assert 419 |
| SQLite URL on Windows | the driver strips `//` after `sqlite:`, so `sqlite:///D:/…` becomes `/D:/…` and fails to open | `internal/boot` builds `sqlite://D:/…` on Windows and `sqlite:///var/…` on Unix |
| Databases | SQLite, PostgreSQL and MySQL drivers exist, each a package registered in `Options.Drivers` | SQLite (modernc) and PostgreSQL (`db/postgres`, pgx) are registered and tested in CI; both pure Go, one binary. MySQL/MariaDB are not wired |
| `DB_CONNECTION` | `Database.Default` names an entry of `Database.Connections`; an unknown name stops the start | the starter has no named connections: `internal/boot` checks `DB_CONNECTION` (`sqlite` or `postgres`) against the `DATABASE_URL` scheme, and `Options.Configure` clears `Database.Default` so the URL's scheme alone picks the driver |
| Sessions table | `session.CreateTable` declares `user_id` `BIGINT` | PostgreSQL rejects ULID user ids there, so `database/migrations` creates `sessions` with the schema builder and a text `user_id` (see `docs/contracts.md`) |
| Tests on PostgreSQL | `RefreshDatabase` runs each client in a transaction on a derived `<db>_test_N` copy; a second client in one test blocks on the first one's uncommitted unique rows | `tests.New` honours `TEST_DATABASE_URL`; tests use one client per test (the oversell race is a second cart in the same client) |
| Go toolchain advisories | GO-2026-6859 in `net/http` of Go 1.27.3 | CI uses `check-latest` so govulncheck runs on the newest 1.27.x |

## Differences from the Rust twin

- Order numbers start with `FG-` (Rust: `FR-`).
- No single-preset export script and no Dockerfile yet (deferred).
- HTML snapshot tests are replaced by feature tests that assert on rendered content.
- Coverage floors (scripts/coverage.sh): total 55 %, internal/admin 45 %, presets 60 %,
  site 60 %, boot 60 %.
