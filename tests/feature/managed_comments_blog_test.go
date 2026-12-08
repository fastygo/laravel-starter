//go:build blog || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"testing"

	"app/tests"
)

func TestManagedCreateCommentAndDictionary(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	owner, _ := issue(t, client, "comments:write", 30)
	reader, _ := issue(t, client, "entries:read", 30)
	c := client.WithToken(owner)

	posts := getList(t, client, "/api/v1/entries?kind=post", "entry")
	post := posts.Data[0]["id"].(string)

	got := toolJSON(t, c, "create_comment", map[string]any{"entry_id": post, "content": "  Thanks, owner here.  "}, false)
	if got["status"] != "approved" || got["content"] != "Thanks, owner here." || got["author_name"] != "Managed test" || got["entry_id"] != post {
		t.Fatalf("create_comment: %v", got)
	}
	// The public sees it at once (approved), with no token.
	public := getList(t, client, "/api/v1/comments?entry_id="+post, "comment")
	found := false
	for _, cm := range public.Data {
		found = found || cm["id"] == got["id"]
	}
	if !found {
		t.Fatalf("the owner's comment is not public: %v", public.Data)
	}
	if e := toolJSON(t, c, "create_comment", map[string]any{"entry_id": post, "content": "x"}, true); e["error"] != "invalid" {
		t.Fatalf("short comment: %v", e)
	}
	if e := toolJSON(t, c, "create_comment", map[string]any{"entry_id": "nope", "content": "hello"}, true); e["error"] != "invalid" {
		t.Fatalf("unknown post: %v", e)
	}
	if e := toolJSON(t, client.WithToken(reader), "create_comment", map[string]any{"entry_id": post, "content": "hello"}, true); e["error"] != "forbidden" {
		t.Fatalf("without comments:write: %v", e)
	}
	// REST twin.
	client.WithToken(owner).PostJSON("/api/v1/comments", map[string]any{"entry_id": post, "content": "Via REST"}).AssertStatus(201)

	// get_dictionary answers the interface strings of resources/lang.
	d := toolJSON(t, c, "get_dictionary", map[string]any{}, false)
	msgs, _ := d["messages"].(map[string]any)
	if d["locale"] != "en" || len(msgs) == 0 || msgs["admin.actions"] != "Actions" {
		t.Fatalf("dictionary: locale %v, %d messages", d["locale"], len(msgs))
	}
}
