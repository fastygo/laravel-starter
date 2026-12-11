package managed

import "testing"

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
