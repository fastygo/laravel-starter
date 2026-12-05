package feature_test

import (
	"slices"
	"strings"
	"testing"

	"go.laravel.com/schema"

	"app/tests"
)

// The migrations are written with the schema builder; this pins what they must produce on every
// engine (SQLite, and PostgreSQL with TEST_DATABASE_URL): ULID TEXT keys, ISO-8601 TEXT
// timestamps, integer counters and the foreign key actions the presets rely on. The Rust twin
// pins the same facts in tests/schema.rs. Tables of presets that are not compiled in
// (single-preset exports) are skipped.

// foreignKeys is (table, column, referenced table, action on delete).
var foreignKeys = [][4]string{
	{"content_records", "type_id", "content_types", "cascade"},
	{"contacts", "company_id", "companies", "set null"},
	{"deals", "company_id", "companies", "set null"},
	{"deals", "contact_id", "contacts", "set null"},
	{"board_columns", "board_id", "boards", "cascade"},
	{"tasks", "board_id", "boards", "cascade"},
	{"tasks", "column_id", "board_columns", "cascade"},
	{"posts", "category_id", "categories", "set null"},
	{"comments", "post_id", "posts", "cascade"},
	{"cases", "service_id", "services", "set null"},
	{"products", "category_id", "product_categories", "set null"},
	{"order_items", "order_id", "orders", "cascade"},
	{"order_items", "product_id", "products", "set null"},
}

// uniques is (table, unique column set).
var uniques = [][]string{
	{"admin_users", "email"}, {"admin_users", "external_id"}, {"content_types", "slug"},
	{"content_records", "type_id", "slug"}, {"media", "path"}, {"settings", "name"}, {"posts", "slug"},
	{"products", "slug"}, {"orders", "number"}, {"pages", "slug"},
}

func TestSchemaKeepsTheStorageContract(t *testing.T) {
	client := tests.New(t, "")
	ctx := client.Context()
	tables, err := schema.Tables(ctx)
	if err != nil {
		t.Fatal(err)
	}
	has := func(name string) bool {
		ok, err := schema.HasTable(ctx, name)
		return err == nil && ok
	}
	checked := 0
	for _, table := range tables {
		if slices.Contains([]string{"migrations", "sessions"}, table.Name) {
			continue // owned by the framework
		}
		cols, err := schema.Columns(ctx, table.Name)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cols {
			typ := strings.ToLower(c.Type)
			isText := strings.HasPrefix(typ, "text")
			isInt := strings.Contains(typ, "int")
			switch {
			case c.Name == "id", c.Name == "created_at", c.Name == "updated_at", strings.HasSuffix(c.Name, "_id") && c.Name != "external_id":
				if !isText {
					t.Errorf("%s.%s is %s, want text (ULID keys and ISO timestamps)", table.Name, c.Name, c.Type)
				}
			case strings.HasSuffix(c.Name, "_cents"), c.Name == "position", c.Name == "stock", c.Name == "quantity", c.Name == "size", c.Name == "featured":
				if !isInt {
					t.Errorf("%s.%s is %s, want an integer", table.Name, c.Name, c.Type)
				}
			}
			checked++
		}
	}
	if checked < 35 {
		t.Fatalf("only %d columns checked", checked)
	}
	for _, fk := range foreignKeys {
		if !has(fk[0]) {
			continue // a preset that is not in this build (single-preset export)
		}
		keys, err := schema.ForeignKeys(ctx, fk[0])
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, k := range keys {
			if slices.Equal(k.Columns, []string{fk[1]}) && k.ForeignTable == fk[2] {
				found = true
				if k.OnDelete != fk[3] {
					t.Errorf("%s.%s on delete is %q, want %q", fk[0], fk[1], k.OnDelete, fk[3])
				}
			}
		}
		if !found {
			t.Errorf("%s.%s has no foreign key to %s", fk[0], fk[1], fk[2])
		}
	}
	for _, u := range uniques {
		if !has(u[0]) {
			continue
		}
		ok, err := schema.HasUnique(ctx, u[0], u[1:]...)
		if err != nil || !ok {
			t.Errorf("%s has no unique index on %v (%v)", u[0], u[1:], err)
		}
	}
}
