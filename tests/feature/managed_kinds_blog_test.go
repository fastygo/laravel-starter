//go:build blog || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"testing"

	"app/tests"
)

// Every preset's tables exist in every database; the blog serves posts only (crates: managed_site
// kinds), so the corporate kinds stay out of its manifest, entries and menu.
func TestManagedBlogServesPostsOnly(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	m := client.Get("/api/v1/manifest").AssertOK().JSON[map[string]any]()
	for _, r := range m["resources"].([]any) {
		id := r.(map[string]any)["record"].(map[string]any)["id"]
		if id == "page" || id == "service" || id == "case" {
			t.Fatalf("blog manifest lists %v", id)
		}
	}
	for _, kind := range []string{"page", "service", "case"} {
		list := client.Get("/api/v1/entries?kind=" + kind).AssertOK().JSON[map[string]any]()
		if data, _ := list["data"].([]any); len(data) != 0 {
			t.Fatalf("blog entries of %s: %v", kind, data)
		}
	}
	menu := client.Get("/api/v1/menus/primary").AssertOK().JSON[map[string]any]()
	if items, _ := menu["items"].([]any); len(items) != 0 {
		t.Fatalf("blog menu: %v", items)
	}
}
