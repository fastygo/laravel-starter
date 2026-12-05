# Parity with the Rust twin

[fastyrusty/starter](https://github.com/fastyrusty/starter) is this starter on Laravel for Rust.
**Both starters keep the same features and the same storage contract**; a change that lands in
one is either made in the other or recorded below as a difference. The framework gaps of each side
live in `docs/laravel-go-gaps.md` and the Rust repository's `docs/laravel-rust-gaps.md`.

## What stays the same

| Area | Contract |
|---|---|
| Presets | `corporate`, `blog`, `shop`, `crm`, `kanban`, same data model and demo seeds |
| Admin | Filament-style panel with resources, forms, tables, runtime content types, media library, roles `admin` and `editor` |
| Storage | ULID `TEXT` keys, ISO-8601 UTC `TEXT` timestamps, integer money in `*_cents`, JSON as `TEXT` (`docs/contracts.md`) |
| Schema | The **schema builder** of each framework, never hand-written DDL: `tx.schema().create(..)` in Rust (laravel-rust 0.2.0), `schema.Create(..)` with `schema.Blueprint` in Go (laravel/go v0.2.0). Same tables, columns, defaults, uniques, indexes and foreign keys (cascade for children, set null for optional references) on SQLite and PostgreSQL |
| Databases | SQLite by default, PostgreSQL by `DB_CONNECTION=postgres` and `DATABASE_URL`; every preset smoke-tested on both in CI |
| UI | UI8Kit primitives, shadcn tokens, Tailwind v4, ui8px gate |
| Repository | CHANGELOG, security policy, releasing notes, agent rules and skills |

## How the schema is kept equal

- Column conventions are the same names in both: `id` (text primary key), `created_at`,
  `updated_at` (text), counters `BigInteger`. In Go they are two helpers
  (`database/migrations`: `key`, `stamps`, plus `ref` and `owned` for foreign keys); do not use
  the builder's typed `ULID`/`Timestamps`/`ID`/`String`, which would change the types.
- A schema change is a new migration in both repositories, in the same commit window.
- `scripts/schema-parity.py` (the same script as the Rust twin, adapted to skip the Go
  framework's `cache` tables) compares a fresh SQLite file with a fresh PostgreSQL database; the
  `postgres` CI job runs it. `tests/feature/schema_test.go` pins the same facts as Rust's
  `tests/schema.rs` (types, foreign key actions, unique indexes) on whichever engine the tests run.
- The Go and Rust schemas were compared directly (same migrations run by both binaries on
  PostgreSQL 17 and on SQLite): identical tables, column order, types, NOT NULL, primary keys,
  uniques, indexes and foreign keys, apart from the rows in the table below.

## Known differences

| Topic | Go | Rust |
|---|---|---|
| Admin password column | `password` (the Go auth guard reads that name) | `password_hash` |
| Remember-me token | `admin_users.remember_token` (the Go auth guard writes it) | no column |
| Session and cache tables | `sessions` (text `user_id`, created by the starter) and the framework's `cache`, `cache_locks` | `sessions` from the framework migration |
| Numeric default literal | the builder writes `DEFAULT '0'` | `DEFAULT 0` (same value, PostgreSQL casts it) |
| Order number prefix | `FG-` | `FR-` |
| Single-preset export, Dockerfile, HTML snapshot tests | not yet | yes |
| OIDC sign-in | not yet (`ADMIN_AUTH=oidc` answers 501) | not yet (501) |
| PostgreSQL switch | one binary: both drivers compiled in, no build tag | opt-in Cargo feature (`database-postgres`, `fasty-admin/postgres`) |

Update this file whenever one of these changes.
