package managed

import (
	"slices"
	"testing"
)

func TestPanelTypesBecomeCodexFieldTypes(t *testing.T) {
	if f := codexField("field:site", "Site", "url"); f.Type != "string" || f.Rules[0].Name != "fastygo.codex/uri" {
		t.Fatalf("url: %+v", f)
	}
	if f := codexField("field:price", "Price", "money"); f.Type != "number" || f.Rules[0].Name != "fastygo.codex/money" {
		t.Fatalf("money: %+v", f)
	}
	for in, want := range map[string][2]string{"relation_many": {"relation", "many"}, "media": {"string", "image"}, "id": {"relation", ""}, "weird": {"text", ""}, "text": {"text", ""}} {
		if f := codexField("x", "X", in); f.Type != want[0] || f.UIHint != want[1] {
			t.Fatalf("%s: %+v", in, f)
		}
	}
}

func TestTheVendoredDocumentsParseAndMatchTheMCPContract(t *testing.T) {
	doc := contractOpenAPI()
	paths, _ := doc["paths"].(map[string]any)
	if doc["openapi"] != "3.1.0" || paths["/entries"] == nil || (paths["/orders"] != nil) != slices.Contains(Scopes, "orders:read") {
		t.Fatalf("openapi: %v", doc["openapi"])
	}
	tools := contractMCPTools()
	if list, _ := tools["tools"].([]any); len(list) != len(Tools()) || tools["proposed"] != nil {
		t.Fatalf("mcp-tools: %d of %d", len(list), len(Tools()))
	}
}
