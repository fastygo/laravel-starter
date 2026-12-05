package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// The crm preset's tables. Every preset's tables exist in every database (a single-preset export drops the other files).
func init() { register("2026_12_04_000002_create_crm_tables", createCRMTables) }

func createCRMTables(ctx context.Context) error {
	if err := schema.Create(ctx, "companies", func(t *schema.Blueprint) {
		key(t)
		t.Text("name")
		t.Text("website").Nullable()
		t.Text("industry").Nullable()
		t.Text("notes").Nullable()
		stamps(t)
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "contacts", func(t *schema.Blueprint) {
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
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "deals", func(t *schema.Blueprint) {
		key(t)
		t.Text("title")
		ref(t, "company_id", "companies")
		ref(t, "contact_id", "contacts")
		t.BigInteger("amount_cents").Default(db.Raw("0"))
		t.Text("currency").Default("USD")
		t.Text("stage").Default("lead")
		t.BigInteger("position").Default(db.Raw("0"))
		t.Text("expected_close").Nullable()
		stamps(t)
		t.Index("stage", "position")
	})
}
