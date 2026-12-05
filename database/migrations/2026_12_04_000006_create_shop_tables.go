package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// The shop preset's tables. Every preset's tables exist in every database (a single-preset export drops the other files).
func init() { register("2026_12_04_000006_create_shop_tables", createShopTables) }

func createShopTables(ctx context.Context) error {
	if err := schema.Create(ctx, "product_categories", func(t *schema.Blueprint) {
		key(t)
		t.Text("name")
		t.Text("slug").Unique()
		stamps(t)
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "products", func(t *schema.Blueprint) {
		key(t)
		t.Text("name")
		t.Text("slug").Unique()
		t.Text("description_md").Default("")
		t.BigInteger("price_cents").Default(db.Raw("0"))
		t.Text("currency").Default("USD")
		t.BigInteger("stock").Default(db.Raw("0"))
		t.Text("image").Nullable()
		ref(t, "category_id", "product_categories")
		t.Text("status").Default("draft")
		t.Text("attributes_json").Default("{}")
		stamps(t)
		t.Index("status", "category_id")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "orders", func(t *schema.Blueprint) {
		key(t)
		t.Text("number").Unique()
		t.Text("customer_name")
		t.Text("email")
		t.Text("phone").Nullable()
		t.Text("address")
		t.Text("note").Nullable()
		t.Text("status").Default("new")
		t.BigInteger("total_cents").Default(db.Raw("0"))
		t.Text("currency").Default("USD")
		stamps(t)
	}); err != nil {
		return err
	}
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
}
