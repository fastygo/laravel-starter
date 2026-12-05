package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// The corporate preset's tables. Every preset's tables exist in every database (a single-preset export drops the other files).
func init() { register("2026_12_04_000005_create_corporate_tables", createCorporateTables) }

func createCorporateTables(ctx context.Context) error {
	if err := schema.Create(ctx, "pages", func(t *schema.Blueprint) {
		key(t)
		t.Text("title")
		t.Text("slug").Unique()
		t.Text("body_md").Default("")
		t.Text("status").Default("draft")
		t.BigInteger("show_in_nav").Default(db.Raw("0"))
		t.BigInteger("position").Default(db.Raw("0"))
		stamps(t)
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "services", func(t *schema.Blueprint) {
		key(t)
		t.Text("title")
		t.Text("slug").Unique()
		t.Text("summary").Nullable()
		t.Text("body_md").Default("")
		t.Text("icon").Nullable()
		t.BigInteger("price_from_cents").Nullable()
		t.BigInteger("position").Default(db.Raw("0"))
		t.Text("status").Default("published")
		stamps(t)
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "team_members", func(t *schema.Blueprint) {
		key(t)
		t.Text("name")
		t.Text("role").Nullable()
		t.Text("bio").Nullable()
		t.Text("photo").Nullable()
		t.Text("email").Nullable()
		t.BigInteger("position").Default(db.Raw("0"))
		stamps(t)
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "cases", func(t *schema.Blueprint) {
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
	}); err != nil {
		return err
	}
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
}
