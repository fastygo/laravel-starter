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
| `GET /api/v1/manifest` | manifest | the entry kinds this site has (tables present) and its content types |
| `GET /api/v1/entries`, `/entries/{id}` | entry | `pages` (`page`), `posts` (`post`), `services` (`service`), `cases` (`case`), published `content_records` (kind = content type slug); `body_md` → `content` + `format: markdown`; post `category_id` / `tag_ids` → `terms`, `featured` → `pinned` |
| `GET /api/v1/terms`, `/terms/{id}` | term | `categories` (`category`), `tags` (`tag`) |
| `GET /api/v1/taxonomies` | taxonomy | `category` and `tag` (flat, assigned to `post`) with their terms |
| `GET /api/v1/comments`, `/comments/{id}` | comment | approved comments of published posts (`body` → `content`, `post_id` → `entry_id`) |
| `GET /api/v1/menus`, `/menus/primary` | menu | published pages with `show_in_nav`, by `position` |
| `GET /api/v1/settings` | settings | `SITE_NAME` (or the preset's name) → `title`, the locale, the `description` setting |
| `GET /api/v1/dictionary` | dictionary | the locale, empty `messages` (UI strings stay in `resources/lang`) |
| `GET /api/v1/openapi.json` | — | self-description |

Lists answer `{"data": [...], "page", "per_page", "total"}` and take `page`, `per_page` (max 100),
`kind`, `status`, `locale`, `q` (title) on entries, `taxonomy` on terms, `entry_id` on comments.

Phase 1 has no tokens: only published records, approved comments and the public settings fields
are served; asking for drafts, another locale or held comments answers an empty list. Every record
has the site's one locale (`BUILDY_LOCALE`, default `en`) and `version: 1` until the writes phase
adds a real column. Writes, tokens, `/mcp` and the graph come in later phases.
