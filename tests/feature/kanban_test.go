//go:build kanban || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"net/http"
	"net/url"
	"testing"

	"app/tests"
)

func init() { pages["kanban"] = [][2]string{{"/", "Open boards"}} }

func TestKanbanBoard(t *testing.T) {
	client := tests.New(t, "kanban")
	client.Seed("database")
	client.Get("/app").AssertRedirect("/admin/login")
	login(client, "admin@example.com", "password")
	client.Get("/app").AssertOK().AssertSee("Product launch")
	body := client.Get("/app/boards/product-launch").AssertOK().AssertSee("data-kanban").Body
	task, column := boardIDs(t, body)
	client.PostJSON("/app/tasks/move", map[string]any{"task": task, "column": column, "position": 0}).AssertOK()
	client.AssertDatabaseHas("tasks", map[string]any{"id": task, "column_id": column, "position": 0})
	client.PostJSON("/app/tasks/move", map[string]any{"task": "", "column": column}).AssertStatus(http.StatusUnprocessableEntity)
	client.Post("/app/boards/product-launch/tasks", url.Values{"column_id": {column}, "title": {"Write docs"}}).
		AssertRedirect("/app/boards/product-launch").AssertSee("Write docs")
}

func TestSnapshotsKanban(t *testing.T) {
	client := tests.New(t, "kanban")
	client.Seed("database")
	snapshot(t, client, "kanban_home", "/")
}
