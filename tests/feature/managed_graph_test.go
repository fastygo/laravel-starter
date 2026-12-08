//go:build blog || corporate || !(crm || kanban || blog || corporate || shop)

//lint:file-ignore U1000 helpers shared by the per-preset managed tests; an exported preset keeps only its own tests
package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"
)

type graphDoc struct {
	Nodes []map[string]any `json:"nodes"`
	Edges []map[string]any `json:"edges"`
}

func edgeKinds(g graphDoc) map[string]int {
	out := map[string]int{}
	for _, e := range g.Edges {
		out[e["kind"].(string)]++
	}
	return out
}

func nodeTypes(g graphDoc) map[string]int {
	out := map[string]int{}
	for _, n := range g.Nodes {
		out[n["type"].(string)]++
	}
	return out
}

// fetchGraph reads /api/v1/graph with a graph:read token and checks that MCP get_graph answers the same nodes.
func fetchGraph(t *testing.T, client *laraveltest.Client) graphDoc {
	t.Helper()
	plain, _ := issue(t, client, "entries:read", 30)
	client.WithToken(plain).Get("/api/v1/graph").AssertForbidden()
	client.Get("/api/v1/graph").AssertUnauthorized()
	tok, _ := issue(t, client, "graph:read", 30)
	g := client.WithToken(tok).Get("/api/v1/graph").AssertOK().JSON[graphDoc]()
	res := mcpCall(t, client.WithToken(tok), "tools/call", map[string]any{"name": "get_graph", "arguments": map[string]any{}})
	sc, _ := res.Result["structuredContent"].(map[string]any)
	if nodes, _ := sc["nodes"].([]any); len(nodes) != len(g.Nodes) {
		t.Fatalf("get_graph %d nodes, REST %d", len(nodes), len(g.Nodes))
	}
	return g
}
