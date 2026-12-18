package entity

import (
	"strings"
	"testing"
)

func TestEmbeddedStarterCMSCanonicalFingerprintV3(t *testing.T) {
	loaded := EmbeddedModel()
	if loaded.Model.Version != 3 || loaded.Model.Name != "starterCms" {
		t.Fatalf("unexpected model: v%d %s", loaded.Model.Version, loaded.Model.Name)
	}
	if len(loaded.Model.Collections) != 14 {
		t.Fatalf("expected 14 collections, got %d", len(loaded.Model.Collections))
	}
	want := "3:ce34d2f6db625210ab7b8acc4fdfc582e0b1d0e87eef3dd11f999340be3c8b7f"
	if loaded.Fingerprint != want {
		t.Fatalf("fingerprint mismatch: got %s want %s", loaded.Fingerprint, want)
	}
}

func TestPortableJSONRejections(t *testing.T) {
	bad := []string{
		`{"a":1,"a":2}`,
		`{"a":-0}`,
		`{"a":1.0}`,
		`{"a":1e5}`,
		`{"a":9007199254740992}`,
	}
	for _, s := range bad {
		if _, err := ParsePortableJSON([]byte(s)); err == nil {
			t.Fatalf("expected error for %s", s)
		}
	}
	if _, err := ParsePortableJSON([]byte(`{"a":9007199254740991}`)); err != nil {
		t.Fatalf("expected valid max safe int: %v", err)
	}
}

func TestSQLiteAndPostgresDDL(t *testing.T) {
	loaded := EmbeddedModel()
	sq, err := Project(&loaded.Model, EngineSQLite)
	if err != nil {
		t.Fatalf("sqlite ddl: %v", err)
	}
	if len(sq.Tables) != 14 || len(sq.Joins) != 1 {
		t.Fatalf("expected 14 tables and 1 join, got %d and %d", len(sq.Tables), len(sq.Joins))
	}
	sql := sq.ToSQL(EngineSQLite)
	if !strings.Contains(sql, `typeof("size_bytes") = 'integer'`) {
		t.Fatalf("missing sqlite typeof integer check")
	}
	if _, err := Project(&loaded.Model, EnginePostgres); err != nil {
		t.Fatalf("postgres ddl: %v", err)
	}
}
