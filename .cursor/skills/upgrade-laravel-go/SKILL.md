---
name: upgrade-laravel-go
description: Bump go.laravel.com in this starter to a newer release, apply its upgrade notes and re-check docs/laravel-go-gaps.md. Use when asked to upgrade, update or bump Laravel Go.
---

# Upgrade laravel/go in the starter

1. Note the current version: `go list -m go.laravel.com`. Latest: `go list -m -versions go.laravel.com`.
2. `go get go.laravel.com@vX.Y.Z && go mod tidy` (Dependabot ignores go.laravel.com on purpose).
3. Read the new release's upgrade notes and apply each section between the old and new version.
4. Grep the module source for every API the starter uses that changed; never guess a signature.
   Adapt `bootstrap/`, `internal/boot/`, `services/`, `internal/admin/`, `database/` and `tests/`.
5. If the release touches the schema builder or migrations, rebuild a fresh SQLite file and a fresh
   PostgreSQL database and compare their schemas (`make postgres`, `scripts/schema-parity.py`,
   `docs/parity.md`). `make verify`, then `make smoke PRESET=<p>` for all five presets (also with
   `make release`), and `scripts/export-preset.sh <p> /tmp/x.zip`.
6. Re-check every row of `docs/laravel-go-gaps.md` against the new release: mark fixed ones and
   remove the workaround, keep the status column honest, and update the version in the title,
   `AGENTS.md` and `buildy.template.json`.
7. Commit to `main` only, as `Grok Bot <grokbot@users.noreply.github.com>`; CI (`ci.yml`) must be green. Do not tag a release unless asked.
