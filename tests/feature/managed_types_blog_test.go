//go:build blog || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

// The API gaps a headless site needs: runtime content types and their records, revision
// restore, media delete and single settings keys (tests/managed.rs in the Rust starter).

func revisionsOf(t *testing.T, c *laraveltest.Client, entryID string) []map[string]any {
	t.Helper()
	list := c.Get("/api/v1/revisions?entry_id=" + entryID).AssertOK().JSON[map[string]any]()
	out := []map[string]any{}
	for _, r := range list["data"].([]any) {
		out = append(out, r.(map[string]any))
	}
	return out
}

func TestManagedContentTypesAndTheirRecords(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	secret, _ := issue(t, client, "types:write,entries:write,revisions:read", 30)
	read, _ := issue(t, client, "types:read", 30)
	types, reader := client.WithToken(secret), client.WithToken(read)
	recipe := map[string]any{"name": "Recipes", "slug": "recipes", "description": "Dishes", "fields": []any{
		map[string]any{"name": "title", "type": "text", "required": true},
		map[string]any{"name": "minutes", "label": "Minutes", "type": "number"},
		map[string]any{"name": "diet", "type": "select", "options": []any{"vegan", "meat"}},
	}}
	client.PostJSON("/api/v1/content-types", recipe).AssertUnauthorized()
	reader.PostJSON("/api/v1/content-types", recipe).AssertForbidden()
	client.Get("/api/v1/content-types").AssertUnauthorized()

	ct := types.PostJSON("/api/v1/content-types", recipe).AssertCreated().JSON[map[string]any]()
	typeID, _ := ct["id"].(string)
	fields, _ := ct["fields"].([]any)
	if typeID == "" || ct["slug"] != "recipes" || ct["url"] != "/c/recipes" || ct["records"] != float64(0) || len(fields) != 3 ||
		fields[1].(map[string]any)["label"] != "Minutes" ||
		fields[2].(map[string]any)["options"].([]any)[1].(map[string]any)["value"] != "meat" {
		t.Fatalf("created type: %v", ct)
	}
	one := []any{map[string]any{"name": "a", "type": "text"}}
	for _, c := range []struct {
		body  map[string]any
		field string
	}{
		{map[string]any{"name": "Again", "slug": "recipes", "fields": one}, "slug"},
		{map[string]any{"name": "Posts", "slug": "posts", "fields": one}, "slug"},
		{map[string]any{"name": "Types", "slug": "types", "fields": one}, "slug"},
		{map[string]any{"name": "Post", "slug": "post", "fields": one}, "slug"},
		{map[string]any{"name": "Bad", "slug": "Bad Slug", "fields": one}, "slug"},
		{map[string]any{"name": "X", "slug": "x-type", "fields": []any{map[string]any{"name": "a", "type": "nope"}}}, "fields.0.type"},
		{map[string]any{"name": "X", "slug": "x-type", "fields": []any{}}, "fields"},
		{map[string]any{"name": "X", "slug": "x-type", "fields": one, "nope": 1}, "nope"},
	} {
		r := types.PostJSON("/api/v1/content-types", c.body).AssertStatus(http.StatusUnprocessableEntity).JSON[map[string]any]()
		if r["field"] != c.field {
			t.Fatalf("%v: field %v, want %s", c.body, r["field"], c.field)
		}
	}
	list := reader.Get("/api/v1/content-types").AssertOK().JSON[map[string]any]()
	if data, _ := list["data"].([]any); len(data) != 1 {
		t.Fatalf("types: %v", list)
	}
	if bySlug := reader.Get("/api/v1/content-types/recipes").AssertOK().JSON[map[string]any](); bySlug["id"] != typeID {
		t.Fatalf("by slug: %v", bySlug)
	}

	// The manifest lists the type with capabilities read and write, and stays Codex-valid.
	manifest := client.Get("/api/v1/manifest").AssertOK().JSON[map[string]any]()
	assertCodex(t, "manifest", manifest)
	var res map[string]any
	for _, r := range manifest["resources"].([]any) {
		if rec := r.(map[string]any)["record"].(map[string]any); rec["id"] == "recipes" {
			res = rec
		}
	}
	if res == nil || fmt.Sprint(res["capabilities"]) != "[read write]" {
		t.Fatalf("manifest record type: %v", res)
	}
	// Codex field types (CONTENT_FIELD_MANIFEST_V1), options as {value, label}.
	field := func(id string) map[string]any {
		for _, f := range res["fields"].([]any) {
			if f.(map[string]any)["id"] == id {
				return f.(map[string]any)
			}
		}
		return map[string]any{}
	}
	if field("field:minutes")["type"] != "number" || field("field:diet")["type"] != "select" ||
		fmt.Sprint(field("field:diet")["options"].([]any)[1]) != "map[label:meat value:meat]" {
		t.Fatalf("manifest fields: %v", res["fields"])
	}

	// A record is an entry of kind = the type's slug.
	e := types.PostJSON("/api/v1/entries", map[string]any{"kind": "recipes", "title": "Soup",
		"metadata": map[string]any{"field:minutes": map[string]any{"value": 20}, "field:diet": "vegan"}}).AssertCreated().JSON[map[string]any]()
	id, _ := e["id"].(string)
	meta, _ := e["metadata"].(map[string]any)
	if e["kind"] != "recipes" || e["slug"] != "soup" || e["status"] != "draft" || e["version"] != float64(1) ||
		meta["field:diet"].(map[string]any)["value"] != "vegan" || meta["field:title"].(map[string]any)["value"] != "Soup" {
		t.Fatalf("record: %v", e)
	}
	for _, c := range []struct {
		body  map[string]any
		field string
	}{
		{map[string]any{"kind": "recipes", "title": "X", "metadata": map[string]any{"field:diet": "fish"}}, "metadata.field:diet"},
		{map[string]any{"kind": "recipes", "title": "X", "metadata": map[string]any{"field:nope": 1}}, "metadata.field:nope"},
		{map[string]any{"kind": "recipes", "title": "X", "content": "body"}, "content"},
		{map[string]any{"kind": "recipes", "title": "X", "status": "archived"}, "status"},
		{map[string]any{"kind": "recipes"}, "title"},
	} {
		r := types.PostJSON("/api/v1/entries", c.body).AssertStatus(http.StatusUnprocessableEntity).JSON[map[string]any]()
		if r["field"] != c.field {
			t.Fatalf("%v: field %v, want %s", c.body, r["field"], c.field)
		}
	}
	pub := types.PutJSON("/api/v1/entries/"+id, map[string]any{"status": "published", "metadata": map[string]any{"field:minutes": 25}}).
		AssertOK().JSON[map[string]any]()
	if pub["version"] != float64(2) || pub["status"] != "published" || pub["metadata"].(map[string]any)["field:diet"].(map[string]any)["value"] != "vegan" {
		t.Fatalf("published: %v", pub)
	}
	if public := client.Get("/api/v1/entries?kind=recipes").AssertOK().JSON[map[string]any](); public["total"] != float64(1) {
		t.Fatalf("public records: %v", public)
	}
	types.PutJSON("/api/v1/entries/"+id, map[string]any{"kind": "post"}).AssertStatus(http.StatusUnprocessableEntity)

	// Delete, then restore the first revision: re-created with the same id, a new version.
	types.Delete("/api/v1/entries/" + id).AssertNoContent()
	revs := revisionsOf(t, types, id)
	if len(revs) != 3 || revs[2]["version"] != float64(1) {
		t.Fatalf("revisions: %v", revs)
	}
	r := types.PostJSON("/api/v1/revisions/"+revs[2]["id"].(string)+"/restore", nil).AssertCreated().JSON[map[string]any]()
	if r["id"] != id || r["version"] != float64(4) || r["status"] != "draft" || r["metadata"].(map[string]any)["field:minutes"].(map[string]any)["value"] != float64(20) {
		t.Fatalf("restored: %v", r)
	}
	if revs := revisionsOf(t, types, id); revs[0]["reason"] != "restored via api" {
		t.Fatalf("restore revision: %v", revs[0])
	}

	// Change and delete the type.
	renamed := types.PutJSON("/api/v1/content-types/recipes", map[string]any{"name": "Dishes"}).AssertOK().JSON[map[string]any]()
	if f, _ := renamed["fields"].([]any); renamed["name"] != "Dishes" || len(f) != 3 || renamed["records"] != float64(1) {
		t.Fatalf("renamed: %v", renamed)
	}
	types.Delete("/api/v1/content-types/" + typeID).AssertNoContent()
	reader.Get("/api/v1/content-types/recipes").AssertNotFound()
	if gone := types.Get("/api/v1/entries?kind=recipes").AssertOK().JSON[map[string]any](); gone["total"] != float64(0) {
		t.Fatalf("records after the type: %v", gone)
	}
}

func TestManagedRevisionRestoresAPost(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	secret, _ := issue(t, client, "entries:write,revisions:read", 30)
	read, _ := issue(t, client, "entries:read,revisions:read", 30)
	ed := client.WithToken(secret)
	e := ed.PostJSON("/api/v1/entries", map[string]any{"kind": "post", "title": "First", "content": "One", "excerpt": "Short"}).AssertCreated().JSON[map[string]any]()
	id := e["id"].(string)
	ed.PutJSON("/api/v1/entries/"+id, map[string]any{"title": "Second", "content": "Two", "excerpt": "Longer", "status": "published"}).AssertOK()
	revs := revisionsOf(t, ed, id)
	first := revs[len(revs)-1]["id"].(string)
	client.WithToken(read).PostJSON("/api/v1/revisions/"+first+"/restore", nil).AssertForbidden()
	ed.PostJSON("/api/v1/revisions/nope/restore", nil).AssertNotFound()
	back := ed.PostJSON("/api/v1/revisions/"+first+"/restore", nil).AssertOK().AssertHeaderContains("ETag", `W/"3"`).JSON[map[string]any]()
	if back["title"] != "First" || back["content"] != "One" || back["excerpt"] != "Short" || back["status"] != "draft" || back["slug"] != e["slug"] {
		t.Fatalf("restored: %v", back)
	}
}

func TestManagedImageIsDeletedWithItsFile(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	secret, _ := issue(t, client, "media:write,entries:read", 30)
	read, _ := issue(t, client, "entries:read", 30)
	ed := client.WithToken(secret)
	m := ed.PostJSON("/api/v1/media", map[string]any{"filename": "gone.png", "data": base64.StdEncoding.EncodeToString(pngBytes(t))}).AssertCreated().JSON[map[string]any]()
	id, url := m["id"].(string), m["url"].(string)
	client.Get(url).AssertOK()
	client.WithToken(read).Delete("/api/v1/media/" + id).AssertForbidden()
	client.Delete("/api/v1/media/" + id).AssertUnauthorized()
	ed.Delete("/api/v1/media/" + id).AssertNoContent()
	client.Get(url).AssertNotFound() // /media/<file> is served from the folder: the file is gone
	ed.Delete("/api/v1/media/" + id).AssertNotFound()
	if list := ed.Get("/api/v1/media?q=gone").AssertOK().JSON[map[string]any](); list["total"] != float64(0) {
		t.Fatalf("media after delete: %v", list)
	}
}

func TestManagedOneSettingsKey(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	secret, _ := issue(t, client, "settings:write", 30)
	read, _ := issue(t, client, "entries:read", 30)
	ed := client.WithToken(secret)
	client.WithToken(read).PutJSON("/api/v1/settings/contact_email", map[string]any{"value": "x"}).AssertForbidden()
	s := ed.PutJSON("/api/v1/settings/contact_email", map[string]any{"value": "hello@example.com"}).AssertOK().JSON[map[string]any]()
	if s["key"] != "contact_email" || s["value"] != "hello@example.com" {
		t.Fatalf("set: %v", s)
	}
	again := ed.PutJSON("/api/v1/settings/contact_email", map[string]any{"value": 42}).AssertOK().JSON[map[string]any]()
	if again["value"] != "42" || again["version"] != s["version"].(float64)+1 {
		t.Fatalf("again: %v (was %v)", again, s)
	}
	if r := ed.Get("/api/v1/settings/contact_email").AssertOK().JSON[map[string]any](); r["value"] != "42" {
		t.Fatalf("read: %v", r)
	}
	client.Get("/api/v1/settings/contact_email").AssertUnauthorized()
	ed.Get("/api/v1/settings/missing_key").AssertNotFound()
	for _, c := range []struct {
		key  string
		body map[string]any
	}{
		{"title", map[string]any{"value": "New name"}},
		{"site_name", map[string]any{"value": "New name"}},
		{"Bad-Key", map[string]any{"value": "x"}},
		{"ok_key", map[string]any{"value": map[string]any{"a": 1}}},
		{"ok_key", map[string]any{}},
		{"ok_key", map[string]any{"value": "x", "extra": 1}},
	} {
		ed.PutJSON("/api/v1/settings/"+c.key, c.body).AssertStatus(http.StatusUnprocessableEntity)
	}
	// The description row is the one PUT /settings changes.
	ed.PutJSON("/api/v1/settings/description", map[string]any{"value": "Set by key"}).AssertOK()
	if site := client.Get("/api/v1/settings").AssertOK().JSON[map[string]any](); site["description"] != "Set by key" {
		t.Fatalf("settings: %v", site)
	}
	paths := client.Get("/api/v1/openapi.json").AssertOK().JSON[map[string]any]()["paths"].(map[string]any)
	for _, p := range []string{"/settings/{key}", "/content-types", "/content-types/{id}", "/media/{id}", "/revisions/{id}/restore"} {
		if paths[p] == nil {
			t.Errorf("openapi has no %s", p)
		}
	}
}
