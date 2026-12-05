package site

import (
	"slices"
	"testing"
)

func TestReorder(t *testing.T) {
	others := []string{"a", "b", "c"}
	for _, c := range []struct {
		id   string
		pos  int
		want []string
	}{
		{"x", 0, []string{"x", "a", "b", "c"}},
		{"x", 2, []string{"a", "b", "x", "c"}},
		{"x", 99, []string{"a", "b", "c", "x"}},
		{"x", -5, []string{"x", "a", "b", "c"}},
		{"b", 0, []string{"b", "a", "c"}},
	} {
		if got := Reorder(others, c.id, c.pos); !slices.Equal(got, c.want) {
			t.Errorf("Reorder(%v, %q, %d) = %v, want %v", others, c.id, c.pos, got, c.want)
		}
	}
	if !slices.Equal(others, []string{"a", "b", "c"}) {
		t.Error("Reorder changed its input")
	}
}

func TestPresets(t *testing.T) {
	for _, p := range All {
		got, err := ParsePreset(string(p))
		if err != nil || got != p {
			t.Errorf("ParsePreset(%q) = %v, %v", p, got, err)
		}
		if p.DefaultName() == "" || p.Tagline() == "" || len(p.Nav()) == 0 {
			t.Errorf("preset %q lacks a name, tagline or nav", p)
		}
	}
	if _, err := ParsePreset("wiki"); err == nil {
		t.Error("ParsePreset accepted an unknown preset")
	}
}

func TestBadgeAndInputType(t *testing.T) {
	if BadgeClass("danger") == BadgeClass("success") {
		t.Error("danger and success badges look the same")
	}
	for kind, want := range map[string]string{"email": "email", "datetime": "datetime-local", "money": "text", "markdown": "text"} {
		if got := InputType(kind); got != want {
			t.Errorf("InputType(%q) = %q, want %q", kind, got, want)
		}
	}
}
