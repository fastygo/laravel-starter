# Admin panel (`internal/admin`)

A Filament-style panel rendered on the server with Go templates. Everything is declared in Go
in the preset's `Panel()` function.

```go
admin.NewPanel("Fasty Studio").
	Link("View site", "/", "globe").
	Widget(admin.CountWidget("Leads", "leads")).
	Widget(admin.StatWidget("Revenue", func(ctx context.Context) (string, error) { return "$1,200.00", nil })).
	Add(
		admin.NewResource("services").             // SQL table; URL /admin/r/services
			Labels("Service", "Services").
			WithIcon("zap").InGroup("Site").Order(2).
			Public("/services/{slug}").            // "open on site" link per row
			WithInput(admin.TypedInput[ServiceInput]()). // typed input with Rules()
			Fields(
				admin.NewField("title", admin.Text).Req(),
				admin.SlugField("slug", "title"),
				admin.NewField("price_from_cents", admin.Money).WithLabel("Price from"),
			).
			List(admin.NewTable(
				admin.TextColumn("title").Sort().Search(),
				admin.MoneyColumn("price_from_cents"),
			).WithFilters(admin.SelectFilter("status", admin.Choices("draft", "Draft", "published", "Published"))).
				WithBulk(admin.SetAction("publish", "Publish", "status", "published")).
				WithRowActions(admin.SetAction("feature", "Feature", "featured", 1)).
				SortBy("position", false).
				Paginate(20)),
	)
```

The builder methods carry a `With`/short prefix (`WithLabel`, `Req`, `Sort`) where Rust has
`label`, `required`, `sortable`: a Go struct cannot have a field and a method with the same name
(see `docs/parity.md`).

## Fields

`Text`, `Email`, `URL`, `Textarea`, `Markdown` (editor with toolbar and Preview, see below),
`Number` (`AtLeast`, `AtMost`), `Money` (cents), `SelectField(name, choices)`,
`RelationField(name, table, labelColumn)`, `RelationManyField(name, table, labelColumn)` (JSON
array of ids), `Boolean`, `Date`, `Datetime`, `Image` / `File` (a `/media/...` path or an https
URL; pick from the media library), `SlugField(name, source)` (auto-filled, unique), `JSON`
(validated), `Color` (`#rrggbb`). Builders: `.WithLabel()`, `.Req()`, `.WithHelp()`,
`.WithPlaceholder()`, `.MaxLen()`, `.Uniq()`, `.Full()` (full row), `.WithDefault()`.

### Markdown editor

`Markdown` fields render the kit's markdown editor: a monospace textarea; with JS, a toolbar
(bold, italic, heading, link, list, code; Ctrl+B, Ctrl+I, Ctrl+K) and Write/Preview tabs
(ARIA tabs, arrow keys). Preview sends `POST /admin/markdown/preview` (JSON `{"markdown": ".."}`,
`X-CSRF-TOKEN` header, admin session) and shows `{"html": ..}` rendered by
`admin.RenderMarkdown`, the same goldmark + bluemonday pipeline public pages use: raw HTML is
shown as text, unsafe URL schemes (`javascript:`, `data:`, ...) are removed, links get
`rel="nofollow noopener noreferrer"` and absolute `http(s)` links `target="_blank"`. Without JS
the field is a plain textarea. Help and validation errors are tied to every control with
`aria-describedby`.

## Tables

Columns: `TextColumn`, `BadgeColumn` (`.WithTones("won", "success")`, tones: success, info,
warning, danger, outline), `BooleanColumn`, `MoneyColumn`, `NumberColumn`, `DateColumn`,
`ImageColumn`, `RelationColumn(name, table, label)`. Search covers `.Search()` columns; sorting
`.Sort()` columns; `SelectFilter` and `BooleanFilter` add dropdowns; pagination is built in.
Bulk actions default to delete.

## Saving

1. If the resource has `.WithInput(admin.TypedInput[T]())`, the request is validated against
   the struct's `Rules()` (`r.Validate[T]()`; errors go back to the form with old input).
2. `admin.Coerce` checks every form field by kind and normalises it (`docs/contracts.md`);
   unique fields are checked against the table.
3. `internal/admin/store.go` inserts/updates with ULID ids and timestamps.

## Content types and media

`/admin/types` defines runtime types (admins only); records are listed like any resource
under "Content types" and validated by their field schema. `/admin/media` uploads files (10 MB
max; png, jpg, gif, webp, pdf, txt, csv, zip; SVG is refused because it can carry scripts) into
`$APP_DATA_DIR/media`, served at `/media/{file}`.

## Templates

`resources/views/admin/` (`admin/layout.html`, `admin/resources/index.html`,
`admin/resources/form.html`, ...). They use the UI kit (`internal/ui8kit`, see
`docs/ui8kit.md`). Override by editing these files; the panel is part of this repository, not a
dependency.
