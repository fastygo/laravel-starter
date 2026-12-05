//go:build crm || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"testing"

	"app/tests"
)

func init() { pages["crm"] = [][2]string{{"/", "Open pipeline"}} }

func TestCRMPipeline(t *testing.T) {
	client := tests.New(t, "crm")
	client.Seed("database")
	client.Get("/app").AssertRedirect("/admin/login")
	login(client, "admin@example.com", "password")
	body := client.Get("/app").AssertOK().AssertSee("Deals pipeline").Body
	deal, stage := boardIDs(t, body)
	client.PostJSON("/app/deals/move", map[string]any{"task": deal, "column": stage, "position": 0}).AssertOK()
	client.AssertDatabaseHas("deals", map[string]any{"id": deal, "stage": stage})
}

func TestSnapshotsCrm(t *testing.T) {
	client := tests.New(t, "crm")
	client.Seed("database")
	snapshot(t, client, "crm_home", "/")
}
