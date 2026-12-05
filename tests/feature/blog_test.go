//go:build blog || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"net/url"
	"testing"

	"app/tests"
)

func init() {
	pages["blog"] = [][2]string{{"/", "SQLite"}, {"/posts/sqlite-is-enough", "Comments"}, {"/categories", "Categories"}, {"/tags/go", "Tag: Go"}}
}

func TestBlogComments(t *testing.T) {
	client := tests.New(t, "blog")
	client.Seed("database")
	client.Post("/posts/sqlite-is-enough/comments", url.Values{"author_name": {"Ann"}, "body": {"<b>Nice</b>"}}).
		AssertRedirectContains("/posts/sqlite-is-enough").AssertDontSee("<b>Nice</b>")
	client.AssertDatabaseHas("comments", map[string]any{"author_name": "Ann", "status": "pending"})
	client.Get("/posts/sqlite-is-enough").AssertDontSee("Buy now!!!")
}

func TestSnapshotsBlog(t *testing.T) {
	client := tests.New(t, "blog")
	client.Seed("database")
	snapshot(t, client, "blog_home", "/")
	snapshot(t, client, "blog_post", "/posts/one-binary")
}
