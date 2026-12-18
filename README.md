# fastygo/laravel-starter

Single-binary CMS & API starter built on **Laravel Go** (`go.laravel.com v0.2.0`) and **`smarty-cab/entity` v3** (`urn:smarty-cab:entity:3`).

`fastygo/laravel-starter` is the **1:1 Go mirror** of `fastyrusty/starter` (Rust reference) and operates over the **exact same SQLite or PostgreSQL database** without migration. See [`docs/parity.md`](docs/parity.md).

## Highlights

- **Real SQL tables & columns:** Driven by embedded `entity/starter-cms.entity.json` (14 collections + 1 join table `post_tags`, 98 fields).
- **Canonical Fingerprint v3:** `3:ce34d2f6db625210ab7b8acc4fdfc582e0b1d0e87eef3dd11f999340be3c8b7f`
- **`bind()` & Drift Detection:** Checks `_entity_meta` and live SQL tables/columns on `/healthz`, `/api/v1/entity/status`, `/admin`, and `entity:bind`.
- **Unified System Schema:** `users`, `sessions` (`user_id TEXT NULL`), and `api_tokens` shared 1:1 with Rust.
- **Explicit-Only PII Scopes:** Default agent tokens get `collections:read,collections:write`. `orders:read`, `users:read`, `tokens:write`, `leads:read`/`leads:write`, and `orders:write` must be explicitly granted. Password hashes are never exposed.
- **Native JSON-RPC 2.0 MCP:** `POST /mcp` exposes Entity v3 model, drift status, and scoped collection CRUD.
- **Optional Headless Mode:** `go build -tags headless` strips `/admin` while keeping public SSR, REST API, and `/mcp`.

## Quick Start

```bash
go run . migrate
go run . db:seed
go run . entity:fingerprint
go run . entity:bind
go run . serve
```

## Builds & Checks

```bash
go test -v ./...
go vet ./...
go build -o site .
go build -tags headless -o site-headless .
```
