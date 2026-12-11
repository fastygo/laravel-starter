# BuildY managed mode (add-on)

The starter is SQLite-first. A BuildY host can switch one project to its own PostgreSQL database
(database and role `p_<project id>` on the host's cluster): it backs up the SQLite file, runs
`site migrate --force` on the new database, copies every row except `sessions`, checks the row
counts and starts the site with

```sh
DB_CONNECTION=postgres DATABASE_URL=postgres://… BUILDY_MANAGED=1 BUILDY_LOCALE=en SEED_DEMO=false
```

in the process environment only (never in `.env` or the repository). Only then does the add-on in
`internal/managed` mount its routes; on SQLite, or without `BUILDY_MANAGED=1`, `/api/v1/...` is a
plain 404.

## Phase 1: read-only contract API

Records follow Codex v0.4.0 (https://schema.buildy.tw/, `github.com/ui8kit/contract`). The
tables stay the storage; the adapter maps them:

| Path | Contract | From |
| --- | --- | --- |
| `GET /api/v1/manifest` | manifest | the entry kinds this site has (tables present) and its content types (`capabilities: ["read", "write"]`; a content type's record id is its slug, `/content-types/{slug}`; no keys beyond Codex `manifest.schema.json`; Codex field types only, below) |
| `GET /api/v1/entries`, `/entries/{id}` | entry | `pages` (`page`), `posts` (`post`), `services` (`service`), `cases` (`case`), published `content_records` (kind = content type slug); `body_md` → `content` + `format: markdown`; post `category_id` / `tag_ids` → `terms`, `featured` → `pinned` |
| `GET /api/v1/terms`, `/terms/{id}` | term | `categories` (`category`), `tags` (`tag`) |
| `GET /api/v1/taxonomies` | taxonomy | `category` and `tag` (flat, assigned to `post`) with their terms |
| `GET /api/v1/comments`, `/comments/{id}` | comment | approved comments of published posts (`body` → `content`, `post_id` → `entry_id`) |
| `GET /api/v1/menus`, `/menus/primary` | menu | published pages with `show_in_nav`, by `position` |
| `GET /api/v1/settings` | settings | `SITE_NAME` (or the preset's name) → `title`, the locale, the `description` setting |
| `GET /api/v1/dictionary` | dictionary | the locale, empty `messages` (UI strings stay in `resources/lang`) |
| `GET /api/v1/openapi.json` | — | the contract's OpenAPI document of these routes (below, "Contract check") |
| `GET /api/v1/mcp-tools.json` | — | the MCP tools `POST /mcp` serves, as the contract lists them |

Lists answer `{"data": [...], "page", "per_page", "total"}` and take `page`, `per_page` (max 100),
`kind`, `status`, `locale`, `q` (title) on entries, `taxonomy` on terms, `entry_id` on comments.

Without a token only published records, approved comments and the public settings fields are
served; asking for drafts, another locale or held comments answers an empty list. Every record has
the site's one locale (`BUILDY_LOCALE`, default `en`).

**Manifest field types.** Every field of the manifest has a Codex field type (`text`, `string`,
`textarea`, `markdown`, `number`, `boolean`, `select`, `datetime`, `json`, `relation`), as
ui8kit/contract `CONTENT_FIELD_MANIFEST_V1` (`x-manifest-projection` of content-type.schema.json)
projects the panel's field types; the panel type survives as a Codex rule or a `ui_hint`:

| Panel type | Manifest field |
|---|---|
| `text`, `textarea`, `markdown`, `number`, `select`, `boolean`, `datetime`, `json`, `relation` | the same type |
| `email`, `date`, `image`, `file`, `slug`, `color` | `string` with `ui_hint` = the panel type |
| `url` | `string`, rule `fastygo.codex/uri` |
| `money` | `number`, rule `fastygo.codex/money` (integer minor units) |
| `relation_many` | `relation`, `ui_hint: "many"` |

A select lists its `options` (`[{value, label}]`) and a required field has `required: true`. The
metadata of the built-in kinds maps the same way: `integer` is `number` with rule
`fastygo.codex/integer`, `media` is `string` with `ui_hint: "image"`, `href` (a path on this
site or an http(s) URL) is `string` with `ui_hint: "href"`, `id` is `relation`, `date` is
`string` with `ui_hint: "date"`. The panel keeps its own widgets (`internal/admin`); only the API
speaks Codex types.

## Phase 2: tokens

Tokens are per site, in the site database (`api_tokens`, an add-on table created only on a
managed project's database: `Register` adds the add-on's migrations). Only the SHA-256 of the
secret is stored, with a 10-character lookup prefix, the scopes, the expiry, `revoked_at` and
`last_used_at` (written at most once a minute). A secret is `bty_<prefix>_<40 characters>` and is
shown once.

`Authorization: Bearer <secret>` on any `/api/v1` route (never a query string). A malformed,
unknown, revoked or expired token is `401` (not the public surface); a missing scope is `403`.

| Scope | Allows |
| --- | --- |
| `entries:read` / `entries:write` | entries of every status (drafts) |
| `terms:read` / `terms:write` | terms and taxonomies |
| `comments:read` / `comments:write` | comments of every status (`hold` = starter `pending`, `spam`) |
| `menus:read` / `menus:write` | menus |
| `settings:read` / `settings:write` | settings and dictionary |
| `media:write` | `upload_media`, `DELETE /media/{id}` |
| `graph:read` | the content graph |
| `revisions:read` | revisions |
| `types:read` / `types:write` | the runtime content types (`/content-types`); not in the buildytech/mcp contract yet, added by this starter |
| `users:read` | users and roles (`/users`, `/users/{id}`, `/roles`): emails and identities are personal data; never a password hash |
| `tokens:write` | issue, list and revoke tokens (operator only) |

A `:write` scope implies the matching `:read`. Default expiry 90 days, at most 365. A token created
without `--scopes` gets every scope but `users:read` and `tokens:write` (ui8kit/contract
`EXPLICIT_SCOPES_V1`): those two are given only by name.

- `GET /api/v1/users`, `GET /api/v1/users/{id}` (filters `role`, `q`): the panel accounts
  (`admin_users`) as `user.schema.json` (`display_name`, `email`, `roles`, `status`, `identities`:
  `password` with the login or `oidc` with the subject); `GET /api/v1/roles`: `admin`, `editor`,
  `viewer` with the API scopes and panel capabilities each grants (`internal/managed/users.go`).
  All three need `users:read`.

- `GET /api/v1/tokens`, `POST /api/v1/tokens` (`{name, scopes, days}` → `{token, record}`, once),
  `DELETE /api/v1/tokens/{id}` (immediate): `tokens:write`.
- The host issues tokens with the console commands (they exist only on a managed project):
  `site managed:token-create --name N --scopes a,b --days 90` (prints `{token, record}` JSON),
  `site managed:token-list` (JSON, no secrets), `site managed:token-revoke ID`.

## Phases 3 and 4: writes, revisions, media and MCP

### Conflicts: last write wins

The Regular license has one author plus agents, and three ways to edit the same rows: the API or
MCP (agents), the BuildY Studio editor (through the host, which calls this API with
`X-Buildy-Source: studio`), and the site admin. The policy is **last write wins**: a save is
never refused for being stale. Every record carries a `version` (a `BIGINT` column added to
`posts`, `pages`, `services`, `cases`, `content_records`, `categories`, `tags`, `comments`,
`settings`), bumped by every save from any of the three, and every save writes a row in
`revisions` (`resource`, `record_id`, `kind`, `version`, the Codex `snapshot`, `author_id`,
`source` = `api` | `mcp` | `studio` | `agent` | `admin`, `reason`, `created_at`). Admin saves go
through the `admin.Revise` hook (author `admin`).

`BUILDY_STRICT_VERSIONS=1` (reserved for the Extended license, off by default) turns on the
check: a write whose `version` (body) or `If-Match: W/"<version>"` is not the current one answers
`409` with `details.current_version`, `details.current` and `details.diff` (field → `{yours,
current}`). Responses say which policy runs in `X-Buildy-Conflict-Policy` and carry
`ETag: W/"<version>"`.

### REST writes

| Route | Scope |
| --- | --- |
| `POST /api/v1/entries`, `PUT/PATCH/DELETE /api/v1/entries/{id}` | `entries:write` |
| `POST /api/v1/terms`, `PUT/DELETE /api/v1/terms/{id}` | `terms:write` |
| `POST /api/v1/comments` (`entry_id`, `content`, `author_name`; published as approved), `PUT/DELETE /api/v1/comments/{id}` (status, content) | `comments:write` |
| `PUT /api/v1/menus/primary` (`{items: [{target: {kind: "page", id}}]}` in order) | `menus:write` |
| `PUT /api/v1/settings` (`description`; the title is `SITE_NAME`) | `settings:write` |
| `GET /api/v1/settings/{key}` (one settings row `{key, value, version, updated_at}`; 404 when missing) | `settings:read` |
| `PUT /api/v1/settings/{key}` (`{value}`: string, number or boolean, `null` clears; creates the row; key `^[a-z][a-z0-9_]{0,79}$`; `title` and `site_name` are a 422, the title is `SITE_NAME`; `description` is the row `PUT /settings` changes) | `settings:write` |
| `GET /api/v1/content-types`, `/content-types/{id}` (the runtime content types of `/admin/types` with their fields and record count; `{id}` is the id or the slug) | `types:read` |
| `POST /api/v1/content-types` (`{name, slug, description, icon, fields: [{name, label, type, required, options, relation, help}]}`; the panel's rules; `options` is `"a:A, b:B"`, a list of strings or of `{value, label}`; the slug starts with a letter and is not a built-in kind, a table or a panel page; 201), `PUT /content-types/{id}` (the keys sent; `fields` replaces the list), `DELETE /content-types/{id}` (the type and its records, each record's last snapshot kept as a `deleted` revision; 204) | `types:write` |
| `POST /api/v1/media` (201 `{id, url, mime, size, alt, width, height, markdown, created_at}`, ui8kit/contract `media.schema.json`; `width` and `height` are pixels read from the file header, absent for files uploaded before they were stored; `GET` lists them, newest first: `entries:read`) | `media:write` |
| `DELETE /api/v1/media/{id}` (the file in `DATA_DIR/media` and its row; links in entries are not changed; 204) | `media:write` |
| `POST /api/v1/revisions/{id}/restore` (the entry back to that snapshot as a new version, reason `restored`: 200, or 201 when the deleted entry is re-created with the same id) | `entries:write` |
| `GET /api/v1/revisions?entry_id=`, `/revisions/{id}` | `revisions:read` |
| `GET /api/v1/graph` | `graph:read` |

Bodies are Codex fields; unknown fields and bad values answer `422` with `field`. A missing slug
is made from the title (unique per table). `published` without `published_at` gets now.

**Runtime content types.** A record of a type made in `/admin/types` (or with
`POST /content-types`) is an entry of `kind` = the type's slug. `POST|PUT|DELETE /entries` write
it with `title`, `slug` (unique within the type), `status` (`draft` or `published`) and
`metadata: {"field:<name>": {value}}` (or the bare value) for the type's fields, validated as the
panel validates them (a select takes its options, a number a number, a required field must be
there). Other entry fields (`content`, `excerpt`, ...) are a 422. Without a top-level `title`
the record's `title` or `name` field is used. Versions and revisions work as for built-in kinds.
Content types themselves have no version or revisions.

**Restore.** `POST /revisions/{id}/restore` sends the snapshot's fields back through the normal
update (so validation, the version bump and strict mode apply; `If-Match` is honoured). A deleted
entry is re-created with its old id and the next version after its last revision; a slug taken
meanwhile gets a suffix. A revision of a kind the site no longer has is a 409.

Media: `multipart/form-data` (`file`, `alt`) or JSON `{filename, data, alt}` with base64 `data`
(a `data:` URL is fine). PNG, JPEG and WebP only (sniffed, not trusted from the name), at most
5 MB (`413`), anything else `415`. Files land in `DATA_DIR/media/<id>.<ext>`, served at
`/media/...`; the answer has `markdown` (`![alt](/media/...)`) ready for `content` or
`metadata.cover_image`.

### MCP

`POST /mcp` is a stateless Streamable HTTP MCP server (JSON-RPC 2.0, single or batch; protocol
`2025-06-18`, `2025-03-26`, `2024-11-05`). It needs the same Bearer token (401 without);
a browser `Origin` other than the site's own is refused (403). `GET`/`DELETE /mcp` answer 405.
`tools/list` shows only what the token's scopes allow; the tools answer the same records as REST
(`structuredContent` plus the JSON as text). It has 37 tools (contract 0.3.0), among them the content
types, `restore_revision`, `delete_media`, `get_setting` and `set_setting`.

The tools, their scopes, the presets (`recommended` is the default Studio preselects) and the
transport come from the shared contract [buildytech/mcp](https://github.com/buildytech/mcp)
(`contract/tools.json`, reference in its `docs/mcp-tools.md`), pinned in `go.mod`
(a pseudo-version of commit `1ffefbd`, contract 0.3.0, until it is tagged). This starter only implements the handlers
(`internal/managed/mcp.go`); the server refuses to start when a contract tool has no handler. CI
runs the contract's conformance suite at the pinned tag or commit against blog and corporate content.

Product metadata of services (`stage`, `action_label`, `action_href`, `secondary_action_label`,
`secondary_action_href`) is writable through `create_entry`/`update_entry` and REST; links must be
relative paths (`/contact`) or `http(s)` URLs. The manifest lists every kind's metadata keys as
fields with `namespace: "metadata"`. `get_dictionary` answers the site's UI strings from
`resources/lang` (read-only; UI copy is edited in code).

### Commerce (optional, off by default)

A build with the `commerce` tag (`go build -tags commerce .`, also with `headless`) adds the
commerce records of ui8kit/contract managed/v1: the migration in `internal/managed/commerce.go`
creates `commerce_orders`, `commerce_order_lines`, `commerce_payments`, `commerce_refunds` and
`commerce_entitlements` (columns of `order.schema.json`, `payment.schema.json`,
`refund.schema.json`, `entitlement.schema.json`, the same as the Rust starter's; money in integer
minor units `*_minor`, one ISO 4217 currency per record; `commerce_*` names because the shop
preset's own `orders` table is a different, panel-edited record). The API serves the orders read
only:

- `GET /api/v1/orders`: scope `orders:read`; newest first, with their lines; filters `status`,
  `customer_email` (exact, case-insensitive), `q` (part of the number), paging.
- `GET /api/v1/orders/{id}`: scope `orders:read`; by id or number; 404 otherwise.

`orders:read` exists only in such a build (customer emails are personal data); a token without a
scope list never gets it: personal data is not given to an agent by default (ui8kit/contract
`EXPLICIT_SCOPES_V1`), so name `orders:read` when creating the token that reads orders. `GET /api/v1/openapi.json`
lists the order routes only in a commerce build. Nothing writes these tables yet: payments, refunds
and entitlements have no route, and orders come from the host (a checkout, an import). A default
build has none of it (`internal/managed/commerce_off.go`; CI job `commerce`).

### Contract check

A commerce build is checked with `EXTRA_SCOPES=orders:read scripts/contract-check.sh <preset>`: the
script loads one paid order with its lines, payment, refund and entitlement
(`scripts/contract-commerce.sql`, amounts that pass the contract's program checks) and validates
`GET /orders` and `/orders/{id}` (by id and by number, 404, 401 without a token).

The API serves the contract's own documents, vendored from ui8kit/contract `public/` at a pinned
commit in ``internal/managed/contract`` (`README.md` there names the commit; `scripts/contract-sync.sh <commit>`
moves the pin):

- `GET /api/v1/openapi.json`: the contract's `openapi.json` (OpenAPI 3.1, every route with its
  scope and its response schema by URL), with `servers` = `/api/v1` and without the order routes
  (only a commerce build, tag `commerce`, serves them);
- `GET /api/v1/mcp-tools.json`: the contract's `mcp-tools.json`, only the tools `POST /mcp`
  implements (the pinned buildytech/mcp tools), without the `proposed` part.

`scripts/contract-check.sh <blog|corporate>` starts a managed build on an empty PostgreSQL
database, issues a token with every scope and runs `scripts/contract-check.py`: each answer
(reads, writes, media upload, content types, tokens, revisions, graph) is validated against the
response schema the contract's `openapi.json` declares for that route and status, with the
vendored record schemas (JSON Schema 2020-12, `jsonschema` 4.26.0, `date-time` checked). It also
checks that every manifest field has a Codex field type, that an upload answers `width` and
`height`, and that the site's `openapi.json` and `mcp-tools.json` stay inside the contract. CI runs
it in the `postgres` job, on the full and the headless build. Both scripts are the same files in
both starters.

```sh
python3 -m venv /tmp/cc && /tmp/cc/bin/pip install jsonschema==4.26.0
DATABASE_URL=postgres://site:site@127.0.0.1:5432/contract_blog PYTHON=/tmp/cc/bin/python scripts/contract-check.sh blog
```

### Graph

`GET /api/v1/graph` (and the `get_graph` tool) answers `{nodes, edges, stats}` for the BuildY
Studio graph view. Nodes are routes (`route:/`, `route:/services`, ...), record types
(`type:post`), entries (with `kind`, `url`, `status`, `title`, `excerpt`, `cover`) and terms
(`category`, `tag`, with their `url`). Edges are `parent` (route tree and entries under their
section), `type`, `menu` (primary navigation), `category`, `tag` and `link` (an internal
`](/path)` or `href="/path"` in an entry's content that points at another node's URL). Drafts
are included only when the token also has `entries:read`.

A local agent's config (Cursor, Claude Code, ...):

```json
{"mcpServers": {"my-site": {"url": "https://<site>/mcp", "headers": {"Authorization": "Bearer <token>"}}}}
```
