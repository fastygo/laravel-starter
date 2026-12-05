// Package migrations defines the schema. Every table keeps the portable contract of the starter
// (docs/contracts.md): text ULID ids, ISO-8601 text timestamps, money as BIGINT minor units,
// booleans as BIGINT 0/1 and JSON as text, so the same data moves between SQLite and PostgreSQL.
// Migrations only go forward.
package migrations

import (
	"context"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/session"
)

// All lists the migrations in order. Every preset's tables exist in every database, so one
// data directory can switch presets.
var All = []db.Migration{
	{Name: "2026_12_05_000000_create_framework_tables", Run: createFrameworkTables},
	{Name: "2026_12_05_000001_create_admin_tables", Run: createAdminTables},
	{Name: "2026_12_05_000002_create_crm_tables", Run: createCRMTables},
	{Name: "2026_12_05_000003_create_kanban_tables", Run: createKanbanTables},
	{Name: "2026_12_05_000004_create_blog_tables", Run: createBlogTables},
	{Name: "2026_12_05_000005_create_corporate_tables", Run: createCorporateTables},
	{Name: "2026_12_05_000006_create_shop_tables", Run: createShopTables},
}

// key is the text ULID primary key.
func key(t *schema.Blueprint) { t.String("id").Length(26).Primary() }

// stamps are created_at and updated_at as ISO-8601 text.
func stamps(t *schema.Blueprint) {
	t.String("created_at").Length(20)
	t.String("updated_at").Length(20)
}

// ref is a nullable text foreign key that becomes NULL when the parent goes.
func ref(t *schema.Blueprint, column, table string) {
	t.String(column).Length(26).Nullable().References(table).NullOnDelete()
}

// owned is a required text foreign key deleted with its parent.
func owned(t *schema.Blueprint, column, table string) {
	t.String(column).Length(26).References(table).CascadeOnDelete()
}

func createAll(ctx context.Context, tables ...func(ctx context.Context) error) error {
	for _, create := range tables {
		if err := create(ctx); err != nil {
			return err
		}
	}
	return nil
}

func createFrameworkTables(ctx context.Context) error {
	if err := session.CreateTable(ctx); err != nil {
		return err
	}
	return cache.CreateTables(ctx)
}

func createAdminTables(ctx context.Context) error {
	return createAll(ctx,
		func(ctx context.Context) error {
			return schema.Create(ctx, "admin_users", func(t *schema.Blueprint) {
				key(t)
				t.String("email").Unique()
				t.String("name").Default("")
				t.String("role").Length(20).Default("editor")
				t.String("provider").Length(20).Default("local")
				t.String("external_id").Nullable().Unique()
				t.String("password").Nullable()
				t.RememberToken()
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "content_types", func(t *schema.Blueprint) {
				key(t)
				t.String("slug").Length(64).Unique()
				t.String("name").Length(120)
				t.Text("description").Default("")
				t.String("icon").Length(40).Default("database")
				t.Text("fields_json").Default("[]")
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "content_records", func(t *schema.Blueprint) {
				key(t)
				owned(t, "type_id", "content_types")
				t.Text("title").Default("")
				t.String("slug").Nullable()
				t.String("status").Length(20).Default("draft")
				t.Text("data_json").Default("{}")
				stamps(t)
				t.Index("type_id", "status")
				t.Unique("type_id", "slug")
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "media", func(t *schema.Blueprint) {
				key(t)
				t.String("path").Unique()
				t.String("original_name").Default("")
				t.String("mime").Length(120).Default("")
				t.BigInteger("size").Default(0)
				t.String("alt").Default("")
				t.String("created_at").Length(20)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "settings", func(t *schema.Blueprint) {
				key(t)
				t.String("name").Length(80).Unique()
				t.Text("value").Default("")
				stamps(t)
			})
		},
	)
}

func createCRMTables(ctx context.Context) error {
	return createAll(ctx,
		func(ctx context.Context) error {
			return schema.Create(ctx, "companies", func(t *schema.Blueprint) {
				key(t)
				t.String("name")
				t.String("website").Nullable()
				t.String("industry").Nullable()
				t.Text("notes").Nullable()
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "contacts", func(t *schema.Blueprint) {
				key(t)
				ref(t, "company_id", "companies")
				t.String("first_name")
				t.String("last_name").Default("")
				t.String("email").Nullable()
				t.String("phone").Nullable()
				t.String("status").Length(20).Default("lead")
				t.Text("notes").Nullable()
				stamps(t)
				t.Index("company_id")
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "deals", func(t *schema.Blueprint) {
				key(t)
				t.String("title")
				ref(t, "company_id", "companies")
				ref(t, "contact_id", "contacts")
				t.BigInteger("amount_cents").Default(0)
				t.String("currency").Length(3).Default("USD")
				t.String("stage").Length(20).Default("lead")
				t.BigInteger("position").Default(0)
				t.String("expected_close").Length(10).Nullable()
				stamps(t)
				t.Index("stage", "position")
			})
		},
	)
}

func createKanbanTables(ctx context.Context) error {
	return createAll(ctx,
		func(ctx context.Context) error {
			return schema.Create(ctx, "boards", func(t *schema.Blueprint) {
				key(t)
				t.String("name")
				t.String("slug").Unique()
				t.Text("description").Nullable()
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "board_columns", func(t *schema.Blueprint) {
				key(t)
				owned(t, "board_id", "boards")
				t.String("name")
				t.BigInteger("position").Default(0)
				stamps(t)
				t.Index("board_id", "position")
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "tasks", func(t *schema.Blueprint) {
				key(t)
				owned(t, "board_id", "boards")
				owned(t, "column_id", "board_columns")
				t.String("title")
				t.Text("description").Nullable()
				t.String("priority").Length(20).Default("normal")
				t.String("assignee").Nullable()
				t.String("due_date").Length(10).Nullable()
				t.BigInteger("position").Default(0)
				stamps(t)
				t.Index("column_id", "position")
			})
		},
	)
}

func createBlogTables(ctx context.Context) error {
	return createAll(ctx,
		func(ctx context.Context) error {
			return schema.Create(ctx, "categories", func(t *schema.Blueprint) {
				key(t)
				t.String("name")
				t.String("slug").Unique()
				t.Text("description").Nullable()
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "tags", func(t *schema.Blueprint) {
				key(t)
				t.String("name")
				t.String("slug").Unique()
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "posts", func(t *schema.Blueprint) {
				key(t)
				t.String("title")
				t.String("slug").Unique()
				t.Text("excerpt").Nullable()
				t.Text("body_md").Default("")
				t.String("cover_image").Nullable()
				ref(t, "category_id", "categories")
				t.Text("tag_ids").Default("[]")
				t.String("author").Nullable()
				t.String("status").Length(20).Default("draft")
				t.BigInteger("featured").Default(0)
				t.String("published_at").Length(20).Nullable()
				stamps(t)
				t.Index("status", "published_at")
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "comments", func(t *schema.Blueprint) {
				key(t)
				owned(t, "post_id", "posts")
				t.String("author_name")
				t.String("author_email").Nullable()
				t.Text("body")
				t.String("status").Length(20).Default("pending")
				stamps(t)
				t.Index("post_id", "status")
			})
		},
	)
}

func createCorporateTables(ctx context.Context) error {
	return createAll(ctx,
		func(ctx context.Context) error {
			return schema.Create(ctx, "pages", func(t *schema.Blueprint) {
				key(t)
				t.String("title")
				t.String("slug").Unique()
				t.Text("body_md").Default("")
				t.String("status").Length(20).Default("draft")
				t.BigInteger("show_in_nav").Default(0)
				t.BigInteger("position").Default(0)
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "services", func(t *schema.Blueprint) {
				key(t)
				t.String("title")
				t.String("slug").Unique()
				t.Text("summary").Nullable()
				t.Text("body_md").Default("")
				t.String("icon").Length(40).Nullable()
				t.BigInteger("price_from_cents").Nullable()
				t.BigInteger("position").Default(0)
				t.String("status").Length(20).Default("published")
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "team_members", func(t *schema.Blueprint) {
				key(t)
				t.String("name")
				t.String("role").Nullable()
				t.Text("bio").Nullable()
				t.String("photo").Nullable()
				t.String("email").Nullable()
				t.BigInteger("position").Default(0)
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "cases", func(t *schema.Blueprint) {
				key(t)
				t.String("title")
				t.String("slug").Unique()
				t.String("client").Nullable()
				t.Text("summary").Nullable()
				t.Text("body_md").Default("")
				t.String("cover_image").Nullable()
				ref(t, "service_id", "services")
				t.String("status").Length(20).Default("draft")
				t.String("completed_on").Length(10).Nullable()
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "leads", func(t *schema.Blueprint) {
				key(t)
				t.String("name")
				t.String("email")
				t.String("phone").Nullable()
				t.String("company").Nullable()
				t.Text("message")
				t.String("status").Length(20).Default("new")
				stamps(t)
				t.Index("status", "created_at")
			})
		},
	)
}

func createShopTables(ctx context.Context) error {
	return createAll(ctx,
		func(ctx context.Context) error {
			return schema.Create(ctx, "product_categories", func(t *schema.Blueprint) {
				key(t)
				t.String("name")
				t.String("slug").Unique()
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "products", func(t *schema.Blueprint) {
				key(t)
				t.String("name")
				t.String("slug").Unique()
				t.Text("description_md").Default("")
				t.BigInteger("price_cents").Default(0)
				t.String("currency").Length(3).Default("USD")
				t.BigInteger("stock").Default(0)
				t.String("image").Nullable()
				ref(t, "category_id", "product_categories")
				t.String("status").Length(20).Default("draft")
				t.Text("attributes_json").Default("{}")
				stamps(t)
				t.Index("status", "category_id")
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "orders", func(t *schema.Blueprint) {
				key(t)
				t.String("number").Length(40).Unique()
				t.String("customer_name")
				t.String("email")
				t.String("phone").Nullable()
				t.Text("address")
				t.Text("note").Nullable()
				t.String("status").Length(20).Default("new")
				t.BigInteger("total_cents").Default(0)
				t.String("currency").Length(3).Default("USD")
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "order_items", func(t *schema.Blueprint) {
				key(t)
				owned(t, "order_id", "orders")
				ref(t, "product_id", "products")
				t.String("name")
				t.BigInteger("unit_price_cents")
				t.BigInteger("quantity")
				stamps(t)
				t.Index("order_id")
			})
		},
	)
}
