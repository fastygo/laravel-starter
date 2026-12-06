//go:build corporate || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"testing"

	"go.laravel.com/db"

	"app/tests"
)

func TestManagedCorporateEntriesAndMenu(t *testing.T) {
	client := tests.NewManaged(t, "corporate")
	client.Seed("database")
	ctx := client.Context()
	for kind, table := range map[string]string{"page": "pages", "service": "services", "case": "cases"} {
		want, err := db.Table(table).WhereEq("status", "published").Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		got := getList(t, client, "/api/v1/entries?per_page=100&kind="+kind, "entry")
		if got.Total != want {
			t.Fatalf("%s: API %d, table %d", kind, got.Total, want)
		}
	}
	nav, err := db.Table("pages").WhereEq("status", "published").WhereEq("show_in_nav", 1).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	menu := client.Get("/api/v1/menus/primary").AssertOK().JSON[map[string]any]()
	assertCodex(t, "menu", menu)
	if items, _ := menu["items"].([]any); len(items) != nav {
		t.Fatalf("menu items %d, nav pages %d", len(items), nav)
	}
}
