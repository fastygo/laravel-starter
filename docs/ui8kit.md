# UI8Kit in this starter

Views are plain `html/template` files in `resources/views/` that call the installed UI8Kit Go
kit. The kit lives in `internal/ui8kit/` (installed with `npx ui8kit@3.7.1 add`, recorded in
`ui8kit.lock.json`) and is **never edited by hand**: re-run the CLI to update it, and CI runs
`npx ui8kit@3.7.1 check` to catch drift.

## Rules

- `bootstrap.Options().ViewFuncs` is exactly `blocks.Funcs()`. The app adds only small helpers
  through `app.ViewFuncs(site.Funcs)` in `bootstrap/app.go` (`asset`, `icon`, `rc`, `themeToggle`,
  `badgeClass`, `money`, `day`, `markdown`, `field`, `inputType`, string and number helpers). There are no custom
  `ui-*` macros: every element is a kit primitive (`ui8kit_render "box" | "text" | "button" |
  "link" | "input" | "select" | "select_option" | "textarea" | "card" | "badge" | "alert" |
  "image" | "icon" …`) or a registry block (`/ui8kit`).
- Class strings use the kit's recipes: `rc "button" "variant" "outline"` (compose.Rc), merged with
  `ui8kit_cn`. Utilities outside the ui8kit preset need a reason and an entry below.
- Never pass user input as `template.HTML`, `template.URL` or `template.JS`. The only HTML the
  app emits from data is Markdown rendered and sanitised on the server (`internal/admin/markdown.go`).
- Tailwind v4 builds `resources/assets/ui8kit.css` from `resources/css/index.css` (`make css`, standalone
  `tailwindcss` v4.3.5 in CI; `scripts/css.sh --check` fails when the committed CSS is stale).
- Dark mode follows the system until toggled; `theme.js` stores the choice and the toggle sets
  `aria-pressed`.

## Owner permission (scope)

On 2026-12-05 00:46 Europe/Moscow the owner wrote, verbatim:

> Допустимо использовать raw теги где будет не хватать ui8kit. Разрешаю. Также разрешаю кастомные отступления от ui8px на самом верхнем уровне приложений

English: "Raw tags may be used where UI8Kit falls short. I allow it. I also allow custom
deviations from ui8px at the very top level of the apps."

That is the whole permission: raw tags only where a primitive is missing, and ui8px deviations
only at the top application level. It does not cover blocks or layouts, and it is not a
contract rule: the contract (ui8kit/contract rule 02) still asks for a primitive in the kit
instead of a raw tag, so each exception below is listed explicitly.

## Raw tags (where no primitive exists)

| File | Raw tags | Why | Status |
|---|---|---|---|
| `document.html` | `<!DOCTYPE>`, `html`, `head`, `meta`, `title`, `link`, `script`, `body` | the one document shell of the public site, the admin panel and the sign-in page; the kit has no document primitives | owner permission |
| `admin/resources/form.html` | `datalist` | media path suggestions for image fields; no datalist primitive (its options are the kit's `select_option`) | owner permission |
| `admin/types/form.html` | `template data-repeat` | the content-type field row `ui.js` clones; no template primitive | **pending contract confirmation** |

Tables (`table/thead/tbody/tr/th/td`), definition lists (`dl/dt/dd`), lists, `aside` and
`main` are drawn with the `box` primitive's `Tag`, not raw.

## Other exceptions pending contract confirmation

| Exception | Where | Why |
|---|---|---|
| `template.HTML` after bluemonday | `internal/admin/markdown.go` (`RenderMarkdown`), used by the `markdown` view helper | Markdown is rendered by goldmark and sanitised by bluemonday (raw HTML shown as text, unsafe URLs dropped); contract rule 02 forbids `template.HTML(` outside kit helpers |
| `innerHTML` in `ui.js` | the Markdown preview (`preview.innerHTML = data.html`) | inserts the same server-sanitised HTML from `POST …/markdown/preview`; every other string `ui.js` shows is set as text |
| `<template data-repeat>` | `admin/types/form.html` | see above; `ui.js` clones `template.content` and sets the row index in attributes (no HTML strings) |

## ARIA state via Attrs (app-level deviation)

State goes through primitive props where they exist (`link` `AriaCurrent` for the current nav
item and page number, `button` `AriaControls`, `AriaInvalid`/`AriaDescribedBy` on inputs,
`link` `External` for new-tab links). The owner decided that the four attributes below stay
in `Attrs` as an app-level deviation; the kit is not changed to add props for them:

| Attribute | Where | Why it stays in Attrs |
|---|---|---|
| `aria-sort` | admin table header cells (`box` `th`) | no `AriaSort` on `box`; set only on the sorted column |
| `aria-selected` | Markdown editor tabs (`button` with `role="tab"`), toggled by `ui.js` | no `AriaSelected` on `button` |
| `aria-busy` | Markdown preview panel, set by `ui.js` while loading | runtime state, no prop on the preview `box` |
| `aria-controls` | Markdown toolbar (`box` `role="toolbar"`) | no `AriaControls` on `box` (buttons use the prop) |

## Texts

Every interface string comes from the ui dictionary `resources/lang/en.json`, a `DictionaryV04`
of `@ui8kit/contract` (`{ locale, source_locale, messages }`), through `{{t "key" args…}}` in
views and `text.T` in Go. `ui.js` reads its strings from data attributes rendered from the
dictionary (`data-md-empty`, `data-md-loading`, `data-md-error`, `data-kanban-moved`,
`data-confirm`). `internal/text` tests fail on literal text in views and on unknown keys.
Records (posts, products, settings, seed data) are content, not dictionary entries.

## ui8px

`ui8px` v0.5.0 is built from `github.com/ui8kit/ui8px-cli` at the pinned commit `7e5eb9a` (tag v0.5.0; `scripts/ui8px.sh` checks the SHA,
no npm registry needed). The policy in `.ui8px/policy/` comes from `ui8px init --preset ui8kit`.

| Target | Result |
|---|---|
| `resources/views` (all public, admin, layouts) — CI gate, max 0 | **0 violations** |
| rendered HTML (`scripts/ui8px.sh --rendered DIR`, report only) | findings come from the kit's own recipes in `internal/ui8kit`, not from app class lists |

### App-level deviations (`.ui8px/policy/allowed.json`)

Under the owner permission above (top application level only):

| Class | Where | Why |
|---|---|---|
| `border-b` | admin table rows | row dividers; the kit's `table`, `table-cell` and `table-head-cell` recipes have no row border |
| `overflow-x-auto` | table wrappers | wide admin tables scroll on phones |
| `font-mono` | slugs, codes, Markdown editor | monospace for code-like values |
| `kanban`, `kanban__col`, `kanban__head`, `kanban__list`, `kanban__card`, `kanban__move` | CRM pipeline, kanban board | hooks for the drag-and-drop board in `ui.js` and its layout CSS |

### Rendered-HTML findings (not fixable in the app)

They come from recipes inside `internal/ui8kit` (which the app must not edit): for example
`disabled:pointer-events-none`, `underline-offset-4`, `[&>svg]:size-4`,
`placeholder:text-muted-foreground`, `outline-none`, `px-3`, prose variants such as
`[&_th]:text-left`. One UI8PX004 is a false positive: `font-medium font-mono` (weight + family)
on the Markdown textarea is reported as a font-weight conflict. These belong upstream in the kit
or the ui8px preset.
