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
func key(t *schema.Blueprint) { t.Text("id").Primary() }

// stamps are created_at and updated_at as ISO-8601 text.
func stamps(t *schema.Blueprint) {
	t.Text("created_at")
	t.Text("updated_at")
}

// ref is a nullable text foreign key that becomes NULL when the parent goes.
func ref(t *schema.Blueprint, column, table string) {
	t.Text(column).Nullable().References(table).NullOnDelete()
}

// owned is a required text foreign key deleted with its parent.
func owned(t *schema.Blueprint, column, table string) {
	t.Text(column).References(table).CascadeOnDelete()
}

func createAll(ctx context.Context, tables ...func(ctx context.Context) error) error {
	for _, create := range tables {
		if err := create(ctx); err != nil {
			return err
		}
	}
	return nil
}

// createFrameworkTables creates the sessions and cache tables with the schema builder. The
// framework's session.CreateTable types user_id as BIGINT, which SQLite accepts for any value but
// PostgreSQL rejects for the starter's ULID user ids, so the sessions table is declared here with
// the same columns and a text user_id (the database store writes the id as a string). The table
// is "sessions" (the framework default; SESSION_TABLE is not supported). The cache tables are the
// framework's own.
func createFrameworkTables(ctx context.Context) error {
	err := schema.Create(ctx, "sessions", func(t *schema.Blueprint) {
		t.Text("id").Primary()
		t.Text("user_id").Nullable().Index()
		t.Text("ip_address").Nullable()
		t.Text("user_agent").Nullable()
		t.LongText("payload")
		t.Timestamp("last_activity").Index()
	})
	if err != nil {
		return err
	}
	return cache.CreateTables(ctx)
}

func createAdminTables(ctx context.Context) error {
	return createAll(ctx,
		func(ctx context.Context) error {
			return schema.Create(ctx, "admin_users", func(t *schema.Blueprint) {
				key(t)
				t.Text("email").Unique()
				t.Text("name").Default("")
				t.Text("role").Default("editor")
				t.Text("provider").Default("local")
				t.Text("external_id").Nullable().Unique()
				t.Text("password").Nullable()
				t.RememberToken()
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "content_types", func(t *schema.Blueprint) {
				key(t)
				t.Text("slug").Unique()
				t.Text("name")
				t.Text("description").Default("")
				t.Text("icon").Default("database")
				t.Text("fields_json").Default("[]")
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "content_records", func(t *schema.Blueprint) {
				key(t)
				owned(t, "type_id", "content_types")
				t.Text("title").Default("")
				t.Text("slug").Nullable()
				t.Text("status").Default("draft")
				t.Text("data_json").Default("{}")
				stamps(t)
				t.Index("type_id", "status")
				t.Unique("type_id", "slug")
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "media", func(t *schema.Blueprint) {
				key(t)
				t.Text("path").Unique()
				t.Text("original_name").Default("")
				t.Text("mime").Default("")
				t.BigInteger("size").Default(0)
				t.Text("alt").Default("")
				t.Text("created_at")
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "settings", func(t *schema.Blueprint) {
				key(t)
				t.Text("name").Unique()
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
				t.Text("name")
				t.Text("website").Nullable()
				t.Text("industry").Nullable()
				t.Text("notes").Nullable()
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "contacts", func(t *schema.Blueprint) {
				key(t)
				ref(t, "company_id", "companies")
				t.Text("first_name")
				t.Text("last_name").Default("")
				t.Text("email").Nullable()
				t.Text("phone").Nullable()
				t.Text("status").Default("lead")
				t.Text("notes").Nullable()
				stamps(t)
				t.Index("company_id")
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "deals", func(t *schema.Blueprint) {
				key(t)
				t.Text("title")
				ref(t, "company_id", "companies")
				ref(t, "contact_id", "contacts")
				t.BigInteger("amount_cents").Default(0)
				t.Text("currency").Default("USD")
				t.Text("stage").Default("lead")
				t.BigInteger("position").Default(0)
				t.Text("expected_close").Nullable()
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
				t.Text("name")
				t.Text("slug").Unique()
				t.Text("description").Nullable()
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "board_columns", func(t *schema.Blueprint) {
				key(t)
				owned(t, "board_id", "boards")
				t.Text("name")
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
				t.Text("title")
				t.Text("description").Nullable()
				t.Text("priority").Default("normal")
				t.Text("assignee").Nullable()
				t.Text("due_date").Nullable()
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
				t.Text("name")
				t.Text("slug").Unique()
				t.Text("description").Nullable()
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "tags", func(t *schema.Blueprint) {
				key(t)
				t.Text("name")
				t.Text("slug").Unique()
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "posts", func(t *schema.Blueprint) {
				key(t)
				t.Text("title")
				t.Text("slug").Unique()
				t.Text("excerpt").Nullable()
				t.Text("body_md").Default("")
				t.Text("cover_image").Nullable()
				ref(t, "category_id", "categories")
				t.Text("tag_ids").Default("[]")
				t.Text("author").Nullable()
				t.Text("status").Default("draft")
				t.BigInteger("featured").Default(0)
				t.Text("published_at").Nullable()
				stamps(t)
				t.Index("status", "published_at")
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "comments", func(t *schema.Blueprint) {
				key(t)
				owned(t, "post_id", "posts")
				t.Text("author_name")
				t.Text("author_email").Nullable()
				t.Text("body")
				t.Text("status").Default("pending")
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
				t.Text("title")
				t.Text("slug").Unique()
				t.Text("body_md").Default("")
				t.Text("status").Default("draft")
				t.BigInteger("show_in_nav").Default(0)
				t.BigInteger("position").Default(0)
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "services", func(t *schema.Blueprint) {
				key(t)
				t.Text("title")
				t.Text("slug").Unique()
				t.Text("summary").Nullable()
				t.Text("body_md").Default("")
				t.Text("icon").Nullable()
				t.BigInteger("price_from_cents").Nullable()
				t.BigInteger("position").Default(0)
				t.Text("status").Default("published")
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "team_members", func(t *schema.Blueprint) {
				key(t)
				t.Text("name")
				t.Text("role").Nullable()
				t.Text("bio").Nullable()
				t.Text("photo").Nullable()
				t.Text("email").Nullable()
				t.BigInteger("position").Default(0)
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "cases", func(t *schema.Blueprint) {
				key(t)
				t.Text("title")
				t.Text("slug").Unique()
				t.Text("client").Nullable()
				t.Text("summary").Nullable()
				t.Text("body_md").Default("")
				t.Text("cover_image").Nullable()
				ref(t, "service_id", "services")
				t.Text("status").Default("draft")
				t.Text("completed_on").Nullable()
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "leads", func(t *schema.Blueprint) {
				key(t)
				t.Text("name")
				t.Text("email")
				t.Text("phone").Nullable()
				t.Text("company").Nullable()
				t.Text("message")
				t.Text("status").Default("new")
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
				t.Text("name")
				t.Text("slug").Unique()
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "products", func(t *schema.Blueprint) {
				key(t)
				t.Text("name")
				t.Text("slug").Unique()
				t.Text("description_md").Default("")
				t.BigInteger("price_cents").Default(0)
				t.Text("currency").Default("USD")
				t.BigInteger("stock").Default(0)
				t.Text("image").Nullable()
				ref(t, "category_id", "product_categories")
				t.Text("status").Default("draft")
				t.Text("attributes_json").Default("{}")
				stamps(t)
				t.Index("status", "category_id")
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "orders", func(t *schema.Blueprint) {
				key(t)
				t.Text("number").Unique()
				t.Text("customer_name")
				t.Text("email")
				t.Text("phone").Nullable()
				t.Text("address")
				t.Text("note").Nullable()
				t.Text("status").Default("new")
				t.BigInteger("total_cents").Default(0)
				t.Text("currency").Default("USD")
				stamps(t)
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "order_items", func(t *schema.Blueprint) {
				key(t)
				owned(t, "order_id", "orders")
				ref(t, "product_id", "products")
				t.Text("name")
				t.BigInteger("unit_price_cents")
				t.BigInteger("quantity")
				stamps(t)
				t.Index("order_id")
			})
		},
	)
}
