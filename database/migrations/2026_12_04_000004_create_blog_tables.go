package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// The blog preset's tables. Every preset's tables exist in every database (a single-preset export drops the other files).
func init() { register("2026_12_04_000004_create_blog_tables", createBlogTables) }

func createBlogTables(ctx context.Context) error {
	if err := schema.Create(ctx, "categories", func(t *schema.Blueprint) {
		key(t)
		t.Text("name")
		t.Text("slug").Unique()
		t.Text("description").Nullable()
		stamps(t)
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "tags", func(t *schema.Blueprint) {
		key(t)
		t.Text("name")
		t.Text("slug").Unique()
		stamps(t)
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "posts", func(t *schema.Blueprint) {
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
		t.BigInteger("featured").Default(db.Raw("0"))
		t.Text("published_at").Nullable()
		stamps(t)
		t.Index("status", "published_at")
	}); err != nil {
		return err
	}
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
}
