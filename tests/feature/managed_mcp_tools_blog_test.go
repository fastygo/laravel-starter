//go:build blog || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"strings"
	"testing"

	"app/internal/managed"
	"app/tests"
)

// The tools of contract 0.3.0: content types, restore_revision, delete_media, one settings key
// (mcp_serves_content_types_restore_media_and_single_settings in tests/managed.rs).
func TestManagedMCPContentTypesRestoreMediaAndSingleSettings(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	secret, _ := issue(t, client, strings.Join(managed.Scopes, ","), 1)
	c := client.WithToken(secret)

	ct := toolJSON(t, c, "create_content_type", map[string]any{"name": "Recipes", "slug": "recipes",
		"fields": []any{map[string]any{"name": "title", "type": "text", "required": true}}}, false)
	if ct["slug"] != "recipes" {
		t.Fatalf("create_content_type: %v", ct)
	}
	if data, _ := toolJSON(t, c, "list_content_types", map[string]any{}, false)["data"].([]any); len(data) != 1 {
		t.Fatalf("list_content_types: %v", data)
	}
	if u := toolJSON(t, c, "update_content_type", map[string]any{"id": "recipes", "name": "Dishes"}, false); u["name"] != "Dishes" {
		t.Fatalf("update_content_type: %v", u)
	}
	if g := toolJSON(t, c, "get_content_type", map[string]any{"id": "recipes"}, false); g["name"] != "Dishes" {
		t.Fatalf("get_content_type: %v", g)
	}
	if d := toolJSON(t, c, "delete_content_type", map[string]any{"id": "recipes"}, false); d["deleted"] != "recipes" {
		t.Fatalf("delete_content_type: %v", d)
	}
	if g := toolJSON(t, c, "get_content_type", map[string]any{"id": "recipes"}, true); g["error"] != "not_found" {
		t.Fatalf("deleted type: %v", g)
	}

	if s := toolJSON(t, c, "set_setting", map[string]any{"key": "tagline", "value": "Fresh"}, false); s["value"] != "Fresh" {
		t.Fatalf("set_setting: %v", s)
	}
	if g := toolJSON(t, c, "get_setting", map[string]any{"key": "tagline"}, false); g["value"] != "Fresh" {
		t.Fatalf("get_setting: %v", g)
	}
	toolJSON(t, c, "set_setting", map[string]any{"key": "title", "value": "x"}, true)
	if g := toolJSON(t, c, "get_setting", map[string]any{"key": "nope"}, true); g["error"] != "not_found" {
		t.Fatalf("missing setting: %v", g)
	}

	e := toolJSON(t, c, "create_entry", map[string]any{"entry": map[string]any{"kind": "post", "title": "Restore me"}}, false)
	id, _ := e["id"].(string)
	revs, _ := toolJSON(t, c, "list_revisions", map[string]any{"entry_id": id}, false)["data"].([]any)
	if len(revs) == 0 {
		t.Fatal("no revision")
	}
	rev, _ := revs[0].(map[string]any)["id"].(string)
	toolJSON(t, c, "delete_entry", map[string]any{"id": id}, false)
	if back := toolJSON(t, c, "restore_revision", map[string]any{"id": rev}, false); back["id"] != id || back["title"] != "Restore me" {
		t.Fatalf("restore_revision: %v", back)
	}

	if m := toolJSON(t, c, "delete_media", map[string]any{"id": "ghost"}, true); m["error"] != "not_found" {
		t.Fatalf("delete_media: %v", m)
	}
}
