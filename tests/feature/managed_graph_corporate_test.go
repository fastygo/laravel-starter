//go:build corporate || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"testing"

	"app/tests"
)

func TestManagedGraphCorporate(t *testing.T) {
	client := tests.NewManaged(t, "corporate")
	client.Seed("database")
	g := fetchGraph(t, client)
	if kinds := edgeKinds(g); kinds["menu"] == 0 || kinds["parent"] == 0 {
		t.Fatalf("edge kinds %v", kinds)
	}
	urls := map[string]bool{}
	for _, n := range g.Nodes {
		if u, _ := n["url"].(string); u != "" {
			urls[u] = true
		}
	}
	if !urls["/"] || !urls["/services"] || !urls["/cases"] {
		t.Fatalf("routes %v", urls)
	}
}
