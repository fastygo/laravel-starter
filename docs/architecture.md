# Architecture

A map for people and agents: where things live and how one request becomes HTML. Laravel
Go does the heavy lifting; the starter adds a thin layer in Laravel's own shape
(controller → request → policy → model), with no wrappers around the framework.

## Process start

```
site [flags] [command]
 └─ main.go                --version, then boot.Prepare(args)
     └─ internal/boot      --preset/--port/--host/--data-dir → env; data dir; APP_KEY file;
                           APP_URL default; when serving and AUTO_MIGRATE≠false: runs
                           `migrate --force` and `db:seed --force` in process (app.Call)
     └─ bootstrap.Options()  bootstrap/app.go: users, views, middleware, assets, routes (below)
     └─ Laravel CLI        serve | dev | migrate | migrate:status | db:seed | admin:user | route:list
```

Production with systemd runs migrations as a separate `ExecStartPre` step and serves with
`AUTO_MIGRATE=false` (`deploy/site.service`).

## Wiring (`bootstrap/app.go`)

| Piece | What | Where |
|---|---|---|
| Migrations | one file per migration in `database/migrations/` registered by name; each creates tables with the schema builder (no raw SQL) | `database/` |
| Users | `laravel.Users[models.AdminUser](models.AdminUsers{})`: the auth guard over `admin_users` | `models/` |
| Views | `resources/views/` (embedded); view funcs `markdown`/`money`/`asset_path`/`ui_asset`; `/vendor/ui8kit/` and `/vendor/ui/` assets | `resources/`, `internal/site` |
| Middleware | trusted proxies from `TRUSTED_PROXIES`; Laravel's web stack: cookies, session, CSRF | framework |
| Routes | `admin.Routes` + `presets.Routes(route, preset)` → site routes + the preset's `Routes()`; `/healthz` | `internal/presets/` |

## One request

```
GET /posts/one-binary
 → web middleware: cookies → session → CSRF (writes only)
 → route → handler  internal/presets/blog/blog.go::show   (the "controller")
     input:  r.Validate[T]()                              (the "request": struct with Rules())
     authz:  admin middleware + policies                  (the "policy": internal/admin/policy.go)
     data:   db.Table(..) via internal/site/data.go       (the "model": plain rows as records)
     rules:  multi-row writes in db.Transaction           (shop: internal/presets/shop/checkout.go)
 → site.View(r, "blog/show", "/", title, data)            internal/site/render.go adds layout data
 → Go template resources/views/blog/show.html in layout.html, UI8Kit components
 → HTML
```

Admin requests go the same way through `internal/admin/http.go` (`/admin/...`, behind the
admin middleware), with forms and tables declared per preset in `Panel()` and validated by
`Resource.WithInput(admin.TypedInput[T]())`.

## Where to change what

| I want to… | Touch | Check with |
|---|---|---|
| a public page | handler + route in `internal/presets/<p>/`, template in `resources/views/<p>/` | `tests/feature/<p>_test.go`, `make snapshots` |
| an admin resource | builder migration, input struct, `Panel()` in the preset | `tests/feature/<p>_test.go` |
| who may do what | policies in `internal/admin/policy.go` | `tests/feature/permissions_test.go` (matrix), `tests/feature/routes_test.go` |
| order rules | `internal/presets/shop/checkout.go` only | `internal/presets/shop/shop_test.go` |
| a UI component | UI8Kit component in `internal/ui8kit/` or a template block, token classes, `make css` | snapshots, `make ui8px` |
| a framework gap | one place, listed in `docs/laravel-go-gaps.md` | the test next to it |

## Packages

| Package | Role | Depends on |
|---|---|---|
| `app` (root, `main.go`) | binary `site`, boot, CLI | `go.laravel.com`, `bootstrap` |
| `bootstrap` | wiring: users, views, assets, routes | everything below |
| `internal/presets/<p>` | one preset: panel, routes, handlers, seed (build tag `<p>`) | `internal/site`, `internal/admin` |
| `internal/admin` | panel: resources, forms, tables, policies, content types, media | `go.laravel.com`, `internal/ui8kit` |
| `internal/site` | rendering helpers, data helpers, preset names | `internal/admin` |
| `internal/ui8kit` | the UI8Kit Go components (generated, `ui8kit.lock.json`) | — |
| `resources` | embedded views, CSS and JS, asset URLs | — |

The Go build cache makes an edit rebuild only the changed package and its dependents; one
preset is selected with build tags (`make check PRESET=shop`).

## Build speed

- `make check PRESET=shop` while editing (one preset, `go vet` only); `make test-preset`
  for its tests; `make verify` once before committing.
- CI caches modules and the build cache per job (`actions/setup-go`).
