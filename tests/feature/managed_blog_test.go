//go:build blog || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"slices"
	"testing"

	"go.laravel.com/db"

	"app/internal/site"
	"app/tests"
)

func TestManagedPostsAreContractEntries(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	ctx := client.Context()
	draftID, err := site.Insert(ctx, "posts", site.Record{"title": "Secret draft", "slug": "secret-draft", "body_md": "not yet", "status": "draft"})
	if err != nil {
		t.Fatal(err)
	}
	post, err := site.FindBy(ctx, "posts", "slug", "sqlite-is-enough")
	if err != nil || post == nil {
		t.Fatalf("seeded post: %v %v", post, err)
	}
	if _, err := site.Insert(ctx, "comments", site.Record{"post_id": site.Text(post, "id"), "author_name": "Bot", "body": "Hidden pending", "status": "pending"}); err != nil {
		t.Fatal(err)
	}

	published, err := db.Table("posts").WhereEq("status", "published").Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	list := getList(t, client, "/api/v1/entries?kind=post&per_page=100", "entry")
	if list.Total != published || len(list.Data) != published {
		t.Fatalf("published posts: API %d (total %d), table %d", len(list.Data), list.Total, published)
	}
	var found map[string]any
	for _, e := range list.Data {
		if e["kind"] != "post" || e["id"] == draftID || e["slug"] == "secret-draft" {
			t.Fatalf("not a published post: %v", e)
		}
		if e["slug"] == "sqlite-is-enough" {
			found = e
		}
	}
	if found == nil {
		t.Fatal("the seeded post is missing")
	}
	if found["content"] != site.Text(post, "body_md") || found["format"] != "markdown" || found["locale"] != "en" || found["version"] != float64(1) {
		t.Fatalf("post mapping: %v", found)
	}
	client.Get("/api/v1/entries/" + draftID).AssertNotFound()
	assertCodex(t, "entry", client.Get("/api/v1/entries/" + site.Text(post, "id")).AssertOK().JSON[map[string]any]())

	terms := getList(t, client, "/api/v1/terms?per_page=100", "term")
	ids := []string{}
	for _, term := range terms.Data {
		ids = append(ids, term["id"].(string))
	}
	refs, _ := found["terms"].([]any)
	if len(refs) == 0 {
		t.Fatalf("the seeded post has no terms: %v", found)
	}
	for _, ref := range refs {
		if id := ref.(map[string]any)["term_id"].(string); !slices.Contains(ids, id) {
			t.Fatalf("term %s of the post is not in /terms", id)
		}
	}
	if got := getList(t, client, "/api/v1/terms?taxonomy=tag", "term"); len(got.Data) == 0 {
		t.Fatal("no tags")
	}

	comments := getList(t, client, "/api/v1/comments?per_page=100", "comment")
	for _, c := range comments.Data {
		if c["status"] != "approved" || c["content"] == "Hidden pending" || c["content"] == "Buy now!!!" {
			t.Fatalf("a comment that is not approved is public: %v", c)
		}
		if _, ok := c["author_email"]; ok {
			t.Fatalf("author e-mail is public: %v", c)
		}
	}
	if got := getList(t, client, "/api/v1/comments?status=hold", "comment"); len(got.Data) != 0 {
		t.Fatalf("held comments without a token: %v", got.Data)
	}
	if got := getList(t, client, "/api/v1/entries?kind=post&q=sqlite", "entry"); len(got.Data) == 0 {
		t.Fatal("q=sqlite found nothing")
	}
}

func TestManagedTokenWithEntriesReadSeesDrafts(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	ctx := client.Context()
	draftID, err := site.Insert(ctx, "posts", site.Record{"title": "Secret draft", "slug": "secret-draft", "body_md": "not yet", "status": "draft"})
	if err != nil {
		t.Fatal(err)
	}
	post, err := site.FindBy(ctx, "posts", "slug", "sqlite-is-enough")
	if err != nil || post == nil {
		t.Fatalf("seeded post: %v %v", post, err)
	}
	if _, err := site.Insert(ctx, "comments", site.Record{"post_id": site.Text(post, "id"), "author_name": "Bot", "body": "Held one", "status": "pending"}); err != nil {
		t.Fatal(err)
	}
	reader, _ := issue(t, client, "entries:read", 30)
	writer, _ := issue(t, client, "entries:write", 30)
	terms, _ := issue(t, client, "terms:read,comments:read", 30)

	for _, secret := range []string{reader, writer} {
		c := client.WithToken(secret)
		drafts := getList(t, c, "/api/v1/entries?kind=post&status=draft&per_page=100", "entry")
		if !slices.ContainsFunc(drafts.Data, func(e map[string]any) bool { return e["id"] == draftID && e["status"] == "draft" }) {
			t.Fatalf("entries:read (or :write) does not see the draft: %v", drafts.Data)
		}
		assertCodex(t, "entry", c.Get("/api/v1/entries/" + draftID).AssertOK().JSON[map[string]any]())
	}
	other := client.WithToken(terms)
	other.Get("/api/v1/entries/" + draftID).AssertNotFound()
	if got := getList(t, other, "/api/v1/entries?status=draft", "entry"); len(got.Data) != 0 {
		t.Fatalf("a token without entries:read sees drafts: %v", got.Data)
	}
	client.Get("/api/v1/entries/" + draftID).AssertNotFound()

	held := getList(t, other, "/api/v1/comments?status=hold&per_page=100", "comment")
	if !slices.ContainsFunc(held.Data, func(c map[string]any) bool { return c["content"] == "Held one" }) {
		t.Fatalf("comments:read does not see held comments: %v", held.Data)
	}
	if got := getList(t, client.WithToken(reader), "/api/v1/comments?status=hold", "comment"); len(got.Data) != 0 {
		t.Fatalf("a token without comments:read sees held comments: %v", got.Data)
	}
}
