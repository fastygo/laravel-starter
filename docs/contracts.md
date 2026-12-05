# Storage contracts

These rules keep the data portable between SQLite (default) and PostgreSQL, readable by other
tools (backups, exports, a future API) and identical to the Rust twin
([fastyrusty/starter](https://github.com/fastyrusty/starter), `docs/contracts.md`).

| Kind | Column type | Format | Produced by |
|---|---|---|---|
| Primary key | `TEXT PRIMARY KEY` | ULID, 26 chars, sortable by creation time (`01M8Z2F326RMQZTZ6DK2JQADCG`) | `admin.NewID()` |
| Timestamps | `TEXT NOT NULL` | ISO-8601 UTC, seconds, `Z` suffix: `2026-12-04T10:30:00Z` | `admin.Now()` |
| Date | `TEXT` | `YYYY-MM-DD` | `date` fields |
| Date-time | `TEXT` | `YYYY-MM-DDTHH:MM:SSZ` | `datetime` fields (input without zone is taken as UTC) |
| Integer, boolean | `BIGINT` | booleans are `0`/`1` | `number`, `boolean` fields |
| Money | `BIGINT` | minor units (cents) in a `*_cents` column, currency code in a sibling `currency` column | `money` fields accept `12.50`, `1,250.50`, `1 250,50` |
| JSON | `TEXT` | compact JSON | `json` and `relation_many` fields (`["id1","id2"]`) |
| Foreign key | `TEXT REFERENCES t (id)` | ULID, `ON DELETE CASCADE` for children, `SET NULL` for optional references | `relation` fields |

Every table has `id`, `created_at`, `updated_at`. Text fields left empty are stored as `''`,
other empty fields as `NULL`.

## Migrations: the schema builder, no hand-written DDL

Every table is created with the framework's schema builder (`schema.Create` with a
`*schema.Blueprint`, laravel/go v0.2.0), which emits the DDL of the connected dialect.
`database/migrations/migrations.go` holds all of them; there is no `.sql` file and no `db.Exec`
with DDL. The same migration runs on SQLite and PostgreSQL.

The contract above is not what the builder's typed helpers produce (`ID()`, `ULID()`,
`Timestamps()`, `String()` are `bigint` autoincrement, `char(26)`, `timestamp`, `varchar(255)`),
and the queries bind ULIDs and ISO strings as text. So the migrations use only `Text`,
`BigInteger`, `Default`, `Nullable`, `Unique`, `Index` and explicit foreign keys, through four
small helpers:

| Helper | Column |
|---|---|
| `key(t)` | `text("id").primary()` |
| `stamps(t)` | `text("created_at")`, `text("updated_at")` |
| `ref(t, col, table)` | nullable text foreign key, `NULL` when the parent goes |
| `owned(t, col, table)` | required text foreign key, deleted with the parent |

Do not use the typed helpers; `TestSchemaKeepsTheStorageContract` fails if a key, a timestamp
or a counter has the wrong type, if a foreign key has the wrong delete action, or if a unique
index is missing, on whichever engine the tests run.

Because no release exists yet, the initial migrations were rewritten in place (the schema builder
replaced earlier drafts). From the first release on, migrations only add: new files for changes,
a shipped migration is never edited.

### Exceptions to the builder

| Table | Why | Checked on |
|---|---|---|
| `sessions` | the framework's `session.CreateTable` declares `user_id` as `BIGINT`; SQLite accepts any value there, PostgreSQL rejects the starter's ULID user ids (`invalid input syntax for type bigint`). The starter creates the same table with the builder and a text `user_id` (the database store writes the id as a string). The table is named `sessions` (`SESSION_TABLE` is not supported) | SQLite, PostgreSQL 17 |
| `cache`, `cache_locks` | the framework's own `cache.CreateTables` (a database cache store is not used by default; `CACHE_STORE=memory`). Native `timestamp` columns, owned by the framework | SQLite, PostgreSQL 17 |

There is no hand-written DDL anywhere: the builder covered everything the starter needs.

## Portable queries

The code runs the same on both dialects; these are the rules and how each is kept.

| Concern | Rule |
|---|---|
| Placeholders | write `?`; the framework rewrites it to `$1…` on PostgreSQL. No string-built SQL |
| `RETURNING` / generated ids | none needed: ids are ULIDs made in Go (`admin.NewID()`), never `AUTOINCREMENT` or `InsertGetID` |
| Booleans | `BIGINT` `0`/`1`, compared with integers (`WhereEq("show_in_nav", 1)`); no `BOOLEAN` column |
| Timestamps | ISO text produced by `admin.Now()`; no `datetime('now')`, `now()` or `CURRENT_TIMESTAMP` in app tables. Only the framework's `sessions.last_activity` and `cache` columns are native timestamps |
| Search | `WhereLike(col, pattern, false)`: the builder emits `LIKE` on SQLite (case-insensitive for ASCII) and `ILIKE` on PostgreSQL, so `q=ALPHA` finds `alpha`. Case-sensitive: pass `true` |
| Upserts | `Query.Upsert` (`INSERT … ON CONFLICT (cols) DO UPDATE`), used for the admin account (`admin.UpsertLocalUser`); no `INSERT OR REPLACE` |
| `ORDER BY` | every list ends with `id` as a tie-break, so pages are stable on both engines; "newest first" lists are `created_at DESC, id DESC`. The blog uses `coalesce(published_at, created_at) desc, id desc` because `NULL` sorts first on PostgreSQL and last on SQLite when descending |
| Text collation | `ORDER BY name` follows the database collation (SQLite: binary, PostgreSQL: the database default), so mixed-case names can order differently; the demo data is consistent. Sorting in the admin by a content-type field happens in Go (`compareValues`, lowercase) |
| Transactions | `db.Transaction`. Checkout: the stock decrement is conditional (`stock >= quantity`) and rolls the order back when it loses the race (409), which holds under PostgreSQL's read committed isolation. `site.MoveTo` renumbers a group inside one transaction and reads it with `LockForUpdate` (`FOR UPDATE` on PostgreSQL, a no-op on SQLite) so two moves at once cannot interleave |
| Sessions | `SESSION_DRIVER=database` on both; the same `sessions` table (see exceptions) |
| Types in conditions | compare text columns with strings and counters with integers; a text value is never bound to a `BIGINT` column |
| `JSON` | stored as `TEXT` and decoded in Go; no `json_extract`, `->` or `jsonb` |

Avoid: `AUTOINCREMENT`, `INTEGER PRIMARY KEY` rowids, `datetime('now')`, `json_extract`,
`BOOLEAN`, `REAL` for money, SQLite-only `INSERT OR …`, PostgreSQL-only casts (`::text`) and any
raw SQL string in handlers.

## Content types

`content_types.fields_json` is a JSON array of field definitions (`name`, `label`, `type`,
`required`, `options`, `relation`, …). `content_records` stores one row per record: `type_id`,
`title`, `slug`, `status` (mirrored for listing and lookup) and the full document in `data_json`.

## PostgreSQL

SQLite is the default (`storage/app/database.sqlite`, or `APP_DATA_DIR`). Switch with the same two
variables as the Rust twin:

```sh
DB_CONNECTION=postgres DATABASE_URL=postgres://user:pass@127.0.0.1/site ./site
```

- Both drivers are pure Go (`modernc.org/sqlite`, `pgx`) and registered in `bootstrap.Options`,
  so one binary serves either database: no build tag, no CGO.
- The URL's scheme (`postgres://` or `postgresql://`) selects the driver. `DB_CONNECTION` is
  optional and, when set, must agree with the URL: `postgres` without a `postgres://` URL, or
  `sqlite` with a postgres URL, stops the start with a message (`internal/boot`). `pgsql` and
  `postgresql` are accepted for `postgres`. Driver options go in the URL (`?sslmode=require`).
- Migrations and seeds run at start like on SQLite (`AUTO_MIGRATE=false` skips them).
- The `postgres` CI job (`scripts/postgres.sh`, service `postgres:17`) runs all tests on
  PostgreSQL (`TEST_DATABASE_URL`), the smoke test of every preset (`DB_CONNECTION=postgres`) and
  `scripts/schema-parity.py`, which compares the schemas built on a fresh SQLite file and a fresh
  PostgreSQL database (columns, types, NOT NULL, defaults, primary keys, unique and plain indexes,
  foreign keys with their delete actions). Known harmless differences: SQLite declares integers
  `integer` and keeps no `varchar` length; the builder names unique indexes
  `{table}_{column}_unique`; the framework owns `sessions`, `cache`, `cache_locks`.
- Locally: `PGHOST=… PGUSER=… PGPASSWORD=… make postgres` (the user needs `CREATEDB`), or
  `TEST_DATABASE_URL=postgres://user:pass@127.0.0.1/site_test go test ./...` for the tests alone;
  the framework derives numbered `site_test_N` databases beside it.
- Backups use `pg_dump` (see `deploy/README.md`).
