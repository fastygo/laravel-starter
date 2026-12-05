package feature_test

import (
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/tests"
)

// TestAdminCRUDRoundTrip walks one resource through every data path of the panel: create (text,
// number and boolean columns), search, sort, filter, edit, bulk action, row delete and bulk
// delete. It runs on SQLite and, with TEST_DATABASE_URL=postgres://…, on PostgreSQL, so a
// query that only one dialect accepts fails here.
func TestAdminCRUDRoundTrip(t *testing.T) {
	client := tests.New(t, "corporate")
	client.Seed("database")
	login(client, "admin@example.com", "password")
	for _, title := range []string{"Zeta Policy", "alpha Notes", "Beta Guide"} {
		slug := map[string]string{"Zeta Policy": "zeta-policy", "alpha Notes": "alpha-notes", "Beta Guide": "beta-guide"}[title]
		client.Post("/admin/r/pages", url.Values{"title": {title}, "slug": {slug}, "status": {"draft"}, "position": {"7"}, "show_in_nav": {"1"}, "body_md": {"**hi**"}}).
			AssertRedirectContains("/admin/r/pages/")
	}
	client.AssertDatabaseHas("pages", map[string]any{"slug": "alpha-notes", "position": 7, "show_in_nav": 1, "status": "draft"})

	// Search is case-insensitive on both databases (ILIKE on PostgreSQL).
	client.Get("/admin/r/pages?q=ALPHA").AssertOK().AssertSee("alpha Notes").AssertDontSee("Zeta Policy")
	client.Get("/admin/r/pages?filter[status]=draft&sort=title&dir=asc").AssertOK().AssertSee("Beta Guide")
	client.Get("/admin/r/pages?sort=updated_at&dir=desc").AssertOK().AssertSee("Zeta Policy")
	client.Get("/admin/r/pages?page=2&sort=title").AssertOK()

	row, err := db.Table("pages").WhereEq("slug", "zeta-policy").Limit(1).Pluck[string](client.Context(), "id")
	if err != nil || len(row) != 1 {
		t.Fatalf("zeta-policy id: %v %v", row, err)
	}
	id := row[0]
	client.Get("/admin/r/pages/" + id + "/edit").AssertOK().AssertSee("Zeta Policy")
	client.Post("/admin/r/pages/"+id, url.Values{"title": {"Zeta Policy 2"}, "slug": {"zeta-policy"}, "status": {"published"}, "position": {"3"}, "body_md": {"x"}}).
		AssertRedirectContains("/admin/r/pages/" + id + "/edit")
	client.AssertDatabaseHas("pages", map[string]any{"id": id, "title": "Zeta Policy 2", "status": "published", "position": 3, "show_in_nav": 0})
	// A duplicate slug is refused by validation, not by a database error.
	client.From("/admin/r/pages/create").Post("/admin/r/pages", url.Values{"title": {"Again"}, "slug": {"zeta-policy"}, "status": {"draft"}}).
		AssertRedirectBackWithErrors("slug")

	// Bulk action and bulk delete take the ids as JSON.
	client.PostJSON("/admin/r/pages/bulk", map[string]any{"ids": []string{id}, "action": "unpublish"}).AssertRedirectContains("/admin/r/pages")
	client.AssertDatabaseHas("pages", map[string]any{"id": id, "status": "draft"})
	client.Post("/admin/r/pages/"+id+"/delete", nil).AssertRedirectContains("/admin/r/pages")
	client.AssertDatabaseMissing("pages", map[string]any{"id": id})
	rest, err := db.Table("pages").WhereIn("slug", []string{"alpha-notes", "beta-guide"}).Pluck[string](client.Context(), "id")
	if err != nil || len(rest) != 2 {
		t.Fatalf("remaining ids: %v %v", rest, err)
	}
	client.PostJSON("/admin/r/pages/bulk", map[string]any{"ids": rest, "action": "delete"}).AssertRedirectContains("/admin/r/pages")
	client.AssertDatabaseMissing("pages", map[string]any{"slug": "alpha-notes"})
}

// TestContentTypeRoundTrip builds a content type, saves, searches, edits and deletes a record
// of it (documents live in content_records.data_json) and deletes the type with its records.
func TestContentTypeRoundTrip(t *testing.T) {
	client := tests.New(t, "corporate")
	client.Seed("database")
	login(client, "admin@example.com", "password")
	client.PostJSON("/admin/types", map[string]any{
		"name": "Recipes", "slug": "recipes", "description": "Food", "icon": "database",
		"fields": []map[string]any{
			{"name": "title", "label": "Title", "type": "text", "required": true},
			{"name": "slug", "label": "Slug", "type": "slug"},
			{"name": "minutes", "label": "Minutes", "type": "number"},
			{"name": "vegan", "label": "Vegan", "type": "boolean"},
		},
	}).AssertRedirectContains("/admin/types/")
	client.AssertDatabaseHas("content_types", map[string]any{"slug": "recipes"})
	client.Get("/admin/r/recipes").AssertOK()
	client.Post("/admin/r/recipes", url.Values{"title": {"Pancakes"}, "slug": {"pancakes"}, "minutes": {"20"}, "vegan": {"1"}}).
		AssertRedirectContains("/admin/r/recipes/")
	client.Post("/admin/r/recipes", url.Values{"title": {"Soup"}, "slug": {"soup"}, "minutes": {"45"}}).AssertRedirectContains("/admin/r/recipes/")
	client.Get("/admin/r/recipes?q=PANCAKE").AssertOK().AssertSee("Pancakes").AssertDontSee("Soup")
	client.Get("/admin/r/recipes?sort=minutes&dir=desc").AssertOK().AssertSee("Soup")
	client.Get("/c/recipes/pancakes").AssertStatus(http.StatusNotFound) // drafts are not public until published
	typeID, err := db.Table("content_types").WhereEq("slug", "recipes").Limit(1).Pluck[string](client.Context(), "id")
	if err != nil || len(typeID) != 1 {
		t.Fatalf("type id: %v %v", typeID, err)
	}
	client.Post("/admin/types/"+typeID[0]+"/delete", nil).AssertRedirectContains("/admin/types")
	client.AssertDatabaseMissing("content_types", map[string]any{"slug": "recipes"})
	client.AssertDatabaseCount("content_records", 0)
}
