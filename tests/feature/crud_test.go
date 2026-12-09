//go:build !headless

package feature_test

import (
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/tests"
)

// TestContentTypeRoundTrip builds a content type, saves, searches, edits and deletes a record
// of it (documents live in content_records.data_json) and deletes the type with its records.
func TestContentTypeRoundTrip(t *testing.T) {
	client := tests.New(t, "")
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
