---
name: add-component
description: Add a reusable UI piece (a template partial on UI8Kit Go primitives, kit recipes, token classes, 8+4 spacing). Use when a pattern repeats across templates.
---

# Add a UI component

The Go kit (`internal/ui8kit/`) is generated and never edited. A reusable piece of this starter
is a named template (`{{define}}`) built from kit primitives, or a registry block (`/ui8kit`).

1. Partial in `resources/views/layout.html` (shared) or next to its first user, built only from
   kit primitives (`ui8kit_render "box" | "text" | "link" | "button" | …` with `ui8kit_dict`)
   and recipes (`rc "button" "variant" "outline"`, merged with `ui8kit_cn`):
   ```gotemplate
   {{define "steps"}}{{ui8kit_render "box" (ui8kit_dict "Tag" "ol" "Class" "flex gap-4 text-sm" "Children" (render "steps.items" .))}}{{end}}
   {{define "steps.items"}}{{$current := .Current}}{{range $i, $item := .Items}}{{ui8kit_render "box" (ui8kit_dict "Tag" "li" "Class" (or (and (eq $i $current) "text-foreground font-semibold") "text-muted-foreground") "Children" $item)}}{{end}}{{end}}
   ```
   Rules: no bare HTML and no `style=`; user values reach `Children` as strings (escaped by
   html/template), never as `template.HTML`; fixed words come from the ui dictionary
   (`{{t "key"}}`, `resources/lang/en.json`); a variant name goes through a variable
   (`{{$v := "outline"}}`) so ui8px does not read it as a class.
2. Classes: Tailwind v4 token utilities only (`bg-card`, `border-border`,
   `text-muted-foreground`, ...), spacing on the 8+4 scale (`gap-2` = 8px, `p-4` = 16px,
   `gap-6` = 24px; 4px steps only inside controls), Lucide icons via `{{icon "name"}}`. Brand
   colours only by overriding shadcn variables in `resources/css/brand.css`. Never edit
   `internal/ui8kit/**`.
3. Behaviour (optional) in `resources/public/ui.js`, attribute-driven (`data-steps`), no globals;
   its strings come from data attributes rendered from the dictionary.
4. Use it: `{{template "steps" (dict "Items" $items "Current" 1)}}`.
5. Cover it in a feature test or a snapshot (`make snapshots`), then `make css` (rebuilds
   `resources/assets/ui8kit.css`), `make ui8px` (0 violations) and `make verify`.
