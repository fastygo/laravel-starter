# AGENTS.md — fastygo/laravel-starter

- **Single source of truth:** `entity/starter-cms.entity.json` conforming to `smarty-cab/entity` v3 (`urn:smarty-cab:entity:3`).
- **Parity rule:** `fastyrusty/starter` (Rust) is the reference; this repo mirrors it 1:1 over the exact same SQLite/PostgreSQL schema. Keep `docs/parity.md` byte-identical.
- **Branching:** Work on `main` only; never open PRs. Keep `.github/dependabot.yml` at `open-pull-requests-limit: 0`.
- **Security:** Never expose `password_hash`. Keep `orders:read`, `users:read`, and `tokens:write` explicit-only (never in default agent scopes).
- **UI:** `html/template` + UI8Kit (8+4 spacing). Raw HTML is allowed where UI8Kit primitives are missing.
- **Verification before commit:**
  - `go test -v ./...`
  - `go vet ./...`
  - `go build .` and `go build -tags headless .`
