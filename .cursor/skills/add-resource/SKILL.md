---
name: add-resource
description: Add an admin resource (a table with form, list, filters and actions) to a preset. Use when the user wants a new entity managed in /admin.
---

# Add an admin resource

Example: an `events` resource in the `corporate` preset.

1. **Schema.** Create `database/migrations/2026_12_10_120000_create_events_table.go` (timestamp later
   than existing files) with the schema builder, never raw SQL. It carries the preset's build tag:
   ```go
   //go:build corporate || !(crm || kanban || blog || corporate || shop)

   package migrations

   // Preset: corporate. Events.
   func init() { register("2026_12_10_120000_create_events_table", createEventsTable) }

   func createEventsTable(ctx context.Context) error {
   	return schema.Create(ctx, "events", func(t *schema.Blueprint) {
   		key(t)
   		t.Text("title")
   		t.Text("slug").Unique()
   		t.Text("starts_on").Nullable()
   		t.BigInteger("price_cents").Nullable()
   		t.Text("status").Default("draft")
   		stamps(t)
   	})
   }
   ```
   Keep the column conventions of `docs/contracts.md` (text ULID keys and ISO timestamps,
   `BigInteger` counters, numeric defaults as `db.Raw("0")`): not `ID()`, `Timestamps()`,
   `String()`. A foreign key is `ref(t, "x_id", "t")` (NULL on delete) or `owned(t, "x_id", "t")`
   (cascade). Add the table to the expectations in `tests/feature/schema_test.go` and run it on
   SQLite and PostgreSQL (`make postgres`).
2. **Typed input** in `internal/presets/corporate/corporate.go`:
   ```go
   type EventInput struct {
   	Title      string `json:"title"`
   	Slug       string `json:"slug"`
   	StartsOn   string `json:"starts_on"`
   	PriceCents string `json:"price_cents"` // money arrives as text, Coerce stores cents
   	Status     string `json:"status"`
   }

   func (f *EventInput) Rules() validation.Rules {
   	return validation.For(f,
   		rule.Field(&f.Title, rule.Required, rule.Max(160)),
   		rule.Field(&f.Status, rule.Required, rule.In("draft", "published")),
   	)
   }
   ```
3. **Resource** in the preset's `Panel()`:
   ```go
   p.Add(admin.NewResource("events").WithIcon("star").InGroup("Site").Order(5).
   	Public("/events/{slug}").
   	WithInput(admin.TypedInput[EventInput]()).
   	Fields(
   		admin.NewField("title", admin.Text).Req(),
   		admin.SlugField("slug", "title"),
   		admin.NewField("starts_on", admin.Date),
   		admin.NewField("price_cents", admin.Money).WithLabel("Price"),
   		admin.SelectField("status", publish).Req().WithDefault("draft"),
   	).
   	List(admin.NewTable(
   		admin.TextColumn("title").Sort().Search(),
   		admin.DateColumn("starts_on").Sort(),
   		admin.BadgeColumn("status").WithTones("published", "success"),
   	).WithFilters(admin.SelectFilter("status", publish)).
   		WithBulk(admin.SetAction("publish", "Publish", "status", "published"))))
   ```
   Icons: the Lucide names the kit's icon primitive knows (`{{icon "name"}}`).
4. **Seed** (optional): add rows in the preset's `Seed()`; keep it idempotent.
5. **Test** in `tests/feature/corporate_test.go`:
   ```go
   login(client, "admin@example.com", "password")
   client.Post("/admin/r/events", url.Values{"title": {"Launch"}, "status": {"published"}}).AssertRedirectContains("/edit")
   ```
6. Run `make verify` and `make smoke PRESET=corporate`.

Notes: the URL slug is the table name with `_` → `-` (`/admin/r/team-members`); change it
with `.WithSlug("...")`. `.ReadOnlyResource()` makes a list-only resource. Delete is admin-only.
