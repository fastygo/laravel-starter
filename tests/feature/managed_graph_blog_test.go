//go:build blog || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"testing"

	"app/tests"
)

func TestManagedGraphBlog(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	editor, _ := issue(t, client, "entries:write", 30)
	ed := client.WithToken(editor)
	posts := getList(t, client, "/api/v1/entries?kind=post&per_page=100", "entry")
	first := posts.Data[0]
	// An internal link from a new post to an existing one becomes a link edge.
	created := ed.PostJSON("/api/v1/entries", map[string]any{"kind": "post", "title": "Linking", "status": "published",
		"content": "See [the other post](/posts/" + first["slug"].(string) + ")."}).AssertCreated().JSON[map[string]any]()
	g := fetchGraph(t, client)
	types, kinds := nodeTypes(g), edgeKinds(g)
	if types["route"] < 2 || types["type"] < 1 || types["entry"] != posts.Total+1 || types["term"] == 0 {
		t.Fatalf("node types %v (posts %d)", types, posts.Total)
	}
	if kinds["parent"] == 0 || kinds["type"] == 0 || kinds["category"] == 0 || kinds["tag"] == 0 {
		t.Fatalf("edge kinds %v", kinds)
	}
	found := false
	for _, e := range g.Edges {
		if e["kind"] == "link" && e["source"] == created["id"] && e["target"] == first["id"] {
			found = true
		}
	}
	if !found {
		t.Fatalf("no link edge from the new post: %v", kinds)
	}
}
