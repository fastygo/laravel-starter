---
name: add-page
description: Add a public page to a preset (handler, route, view, test).
---
1. Handler in `internal/presets/<preset>/` returning the view with its data.
2. Route in that package's `Routes(route *routing.Router)`; use `"/"` for a root, never `"/{$}"`.
3. View `resources/views/<preset>/<page>.html` that `{{template "layout" …}}`s and uses
   `ui8kit_render` primitives/blocks and `rc` recipes only. Raw tags only where no primitive
   exists (then add them to `docs/ui8kit.md`).
4. `make css` if new classes, `make ui8px` (0 violations).
5. Feature test in `tests/feature/presets_test.go` (status 200 + key content); the route-guard
   test in `routes_test.go` must still pass.
6. `make verify`, commit to `main`.
