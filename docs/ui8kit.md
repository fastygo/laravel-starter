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
- Tailwind v4 builds `resources/public/site.css` from `resources/css/` (`make css`, standalone
  `tailwindcss` v4.3.5 in CI; `scripts/css.sh --check` fails when the committed CSS is stale).
- Dark mode follows the system until toggled; `theme.js` stores the choice and the toggle sets
  `aria-pressed`.

## Raw tags (where no primitive exists)

Allowed by the owner where UI8Kit falls short. The complete list:

| File | Raw tags | Why |
|---|---|---|
| `layout.html` | `<!DOCTYPE>`, `html`, `head`, `meta`, `title`, `link`, `script`, `body` | document shell; the kit has no document primitives |
| `admin/head.html` | `head`, `meta`, `title`, `link`, `script` | admin document head |
| `admin/layout.html`, `admin/login.html` | `<!DOCTYPE>`, `html`, `body` | admin document shell |
| `admin/resources/form.html` | `datalist`, `option` | media path suggestions for image fields; no datalist primitive |
| `admin/types/form.html` | `template` | the field row `ui.js` clones for a new content-type field; no template primitive |

Tables (`table/thead/tbody/tr/th/td`), definition lists (`dl/dt/dd`), lists, `aside` and
`main` are drawn with the `box` primitive's `Tag`, not raw.

## ui8px

`ui8px` v0.5.0 is built from `github.com/ui8kit/ui8px-cli` at the pinned tag (`scripts/ui8px.sh`,
no npm registry needed). The policy in `.ui8px/policy/` comes from `ui8px init --preset ui8kit`.

| Target | Result |
|---|---|
| `resources/views` (all public, admin, layouts) — CI gate, max 0 | **0 violations** |
| rendered HTML of 26 pages (`scripts/ui8px.sh --rendered DIR`, report only) | 1060 findings, 76 unique classes, all from the kit's own recipes in `internal/ui8kit` |

### App-level deviations (`.ui8px/policy/allowed.json`)

Allowed by the owner at the top application level only:

| Class | Where | Why |
|---|---|---|
| `app-table` | admin tables, dashboard | one class in `resources/css/` styles cells, borders and hover of box-drawn tables instead of repeating utilities on every `th`/`td` |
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
