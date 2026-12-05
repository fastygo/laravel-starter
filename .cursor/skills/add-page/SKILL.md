---
name: add-page
description: Add a public page (route, handler, html/template view, test) to a preset. Use when the site needs a new URL.
---

# Add a public page

Example: `/pricing` in the `corporate` preset.

1. Handler in `internal/presets/corporate/corporate.go`:
   ```go
   func pricing(r *web.Request) *web.Response {
   	rows, err := published(r, "services", "position", false)
   	if err != nil {
   		return web.Fail(err)
   	}
   	return site.View(r, "corporate.pricing", "/pricing", text.T("corporate.pricing"), List{Rows: rows})
   }
   ```
   `site.View` adds the site, the navigation and the flash status for the layout. For forms call
   `r.Validate[TypedInput]()` (a struct with `Rules()`); redirect with
   `web.Redirect("/x").With("status", text.T("…"))`.
2. Route in the package's `Routes(route *routing.Router)`: `route.Get("/pricing", pricing).Name("pricing")`
   (POST routes: add `.Middleware(middleware.ThrottlePerMinute(10).WithBucket("pricing"))`; use
   `"/"` for a root, never `"/{$}"`).
3. View `resources/views/corporate/pricing.html`:
   ```gotemplate
   {{template "layout" .}}
   {{define "content"}}{{template "layout.head" (dict "Title" (t "corporate.pricing"))}}
   {{ui8kit_render "box" (ui8kit_dict "Class" "grid gap-6 md:grid-cols-3" "Children" (render "corporate.pricing.cards" .D.Rows))}}{{end}}
   {{define "corporate.pricing.cards"}}{{range .}}{{ui8kit_render "card" (ui8kit_dict "Children" (money .price_from_cents))}}{{end}}{{end}}
   ```
   Only kit primitives, registry blocks and `rc` recipes; words from the dictionary
   (`resources/lang/en.json`, `{{t "key"}}`). Raw tags only where no primitive exists (then add
   them to `docs/ui8kit.md`).
4. Navigation: add `{Label: …, URL: "/pricing"}` to the preset in `Preset.Nav()` (`internal/site/presets.go`).
5. Test in `tests/feature/corporate_test.go`: add `{"/pricing", "Pricing"}` to `pages["corporate"]`,
   or `client.Get("/pricing").AssertOK().AssertSee("Pricing")`.
6. `make css` (new classes), `make verify`; `make smoke PRESET=corporate` (add the path to `PAGES` in `scripts/smoke.sh`).
