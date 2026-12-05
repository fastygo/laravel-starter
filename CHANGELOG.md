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
- UI dictionary `resources/lang/en.json` (contract `DictionaryV04`) with the `t` view helper and
  `text.T` in Go; UI strings in views, handlers, flash messages, `render.go` and `ui.js`
  come from it; `ui.js` reads its strings from `data-*` attributes. Admin chrome (nav group
  labels, Yes/No, Delete, default type fields) uses `text.T` too. Resource definitions in
  Panel funcs, CLI output and seed data are not migrated. A test fails on literal text in
  views and unknown keys.
- Branded error pages (`errors/4xx`, `errors/5xx`) on kit primitives, tokens and the dictionary,
  sharing the `errors.page` partial.
- UI8Kit contract v0.6.0 rules and skills vendored into `.cursor/` with provenance
  (`.cursor/UI8KIT-CONTRACT.md`).

### Changed
- One document shell (`resources/views/document.html`) replaces three copies of the raw
  `<html>`/`<head>`.
- ARIA through primitive props: pagination and pagers are `link` with `AriaCurrent`/`Rel`,
  editor tabs use `AriaControls`, external links use `External`. `aria-sort`, `aria-selected`,
  `aria-busy` and toolbar `aria-controls` stay in `Attrs` as an app-level deviation (the kit is
  not changed), recorded in `docs/ui8kit.md`.
- Datalist options render through `select_option`; the Markdown toolbar uses Lucide icons and
  `rc button layout icon`; classes go only through `Class`.
- Layout through `rc` recipes (`stack`, `group`, `grid`, `title`), including the admin field
  panel; admin tables use the kit `table`, `table-cell` and `table-head-cell` recipes;
  `app-table`, `app-rule` and `app-rule-top` CSS removed.
- ui8px is built from the pinned commit `7e5eb9a` (tag v0.5.0); the script refuses another tree.
- `docs/ui8kit.md` quotes the owner's permission verbatim in Russian (2026-12-05 00:46
  Europe/Moscow) with an English translation, and lists the exceptions pending contract
  confirmation (`template data-repeat`, `template.HTML` after bluemonday, the sanitized
  preview `innerHTML` in `ui.js`).
- Issues, wiki and projects are disabled; only private vulnerability reports are open.
- `site serve --help` no longer migrates or seeds the data directory.

### Fixed
- The default SQLite URL opens on Windows (`sqlite://D:/…`).
- Tailwind no longer scans docs and agent notes, so documentation edits do not change `site.css`.

[Unreleased]: https://github.com/fastygo/laravel-starter/commits/main
