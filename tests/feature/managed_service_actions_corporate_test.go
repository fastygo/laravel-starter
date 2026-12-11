//go:build corporate || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"testing"

	"app/tests"
)

func TestManagedServiceActionMetadata(t *testing.T) {
	client := tests.NewManaged(t, "corporate")
	client.Seed("database")
	editor, _ := issue(t, client, "entries:write", 30)
	c := client.WithToken(editor)

	m := toolJSON(t, c, "manifest", map[string]any{}, false)
	declared := map[string]string{}
	for _, r := range m["resources"].([]any) {
		rec := r.(map[string]any)["record"].(map[string]any)
		if rec["id"] != "service" {
			continue
		}
		for _, f := range rec["fields"].([]any) {
			fm := f.(map[string]any)
			if fm["namespace"] == "metadata" {
				declared[fm["id"].(string)] = fm["type"].(string)
				if hint, ok := fm["ui_hint"].(string); ok {
					declared[fm["id"].(string)] += "/" + hint
				}
			}
		}
	}
	if declared["stage"] != "string" || declared["action_href"] != "string/href" || declared["secondary_action_label"] != "string" {
		t.Fatalf("manifest service metadata: %v", declared)
	}

	meta := map[string]any{"stage": map[string]any{"value": "Beta"}, "action_label": map[string]any{"value": "Start"},
		"action_href": map[string]any{"value": "/contact"}, "secondary_action_href": map[string]any{"value": "https://example.com/docs"}}
	e := toolJSON(t, c, "create_entry", map[string]any{"entry": map[string]any{"kind": "service", "title": "Agent product", "metadata": meta}}, false)
	md := e["metadata"].(map[string]any)
	if md["stage"].(map[string]any)["value"] != "Beta" || md["action_href"].(map[string]any)["value"] != "/contact" ||
		md["secondary_action_href"].(map[string]any)["value"] != "https://example.com/docs" {
		t.Fatalf("service metadata: %v", md)
	}
	id := e["id"].(string)
	for _, bad := range []string{"javascript:alert(1)", "//evil.example", "ftp://example.com/x", "relative/path", "https://"} {
		r := toolJSON(t, c, "update_entry", map[string]any{"id": id, "entry": map[string]any{"metadata": map[string]any{"action_href": map[string]any{"value": bad}}}}, true)
		if r["error"] != "invalid" {
			t.Fatalf("href %q: %v", bad, r)
		}
	}
	if r := toolJSON(t, c, "update_entry", map[string]any{"id": id, "entry": map[string]any{"metadata": map[string]any{"stage": map[string]any{"value": 3}}}}, true); r["error"] != "invalid" {
		t.Fatalf("stage type: %v", r)
	}
	// Clearing a link: an empty value.
	u := toolJSON(t, c, "update_entry", map[string]any{"id": id, "entry": map[string]any{"metadata": map[string]any{"action_href": map[string]any{"value": ""}}}}, false)
	if _, ok := u["metadata"].(map[string]any)["action_href"]; ok {
		t.Fatalf("cleared link still there: %v", u["metadata"])
	}
}
