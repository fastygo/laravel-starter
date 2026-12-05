# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html). While the version is `0.x`,
any release may contain breaking changes.

> Pre-release software: the starter evolves together with Laravel for Go (`go.laravel.com`).

## [Unreleased]

### Added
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

### Changed
- Issues, wiki and projects are disabled; only private vulnerability reports are open.
- `site serve --help` no longer migrates or seeds the data directory.

### Fixed
- The default SQLite URL opens on Windows (`sqlite://D:/…`).
- Tailwind no longer scans docs and agent notes, so documentation edits do not change `site.css`.

[Unreleased]: https://github.com/fastygo/laravel-starter/commits/main
