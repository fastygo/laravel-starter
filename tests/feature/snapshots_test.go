package feature_test

// HTML snapshots of key pages. A change to a template, the UI kit or seed data shows up as a
// readable diff in `tests/snapshots/`, so a reviewer sees what a page really looks like after an
// agent's change.
//
// Update after an intended change, then read the diff before committing:
//
//	UPDATE_SNAPSHOTS=1 go test ./tests/feature -run TestSnapshots
//
// (or `make snapshots`). CI never writes snapshots.

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"go.laravel.com/laraveltest"

	"app/internal/admin"
	"app/tests"
)

// redactions replace values that change on every run (CSRF tokens, ULIDs, asset hashes, dates).
var redactions = []struct {
	pattern     *regexp.Regexp
	replacement string
}{
	{regexp.MustCompile(`(name="_token" value=")[^"]*`), "${1}[TOKEN]"},
	{regexp.MustCompile(`(name="csrf-token" content=")[^"]*`), "${1}[TOKEN]"},
	{regexp.MustCompile(`\?id=[0-9A-Za-z]+`), "?id=[HASH]"},
	{regexp.MustCompile(`\b[0-9A-HJKMNP-TV-Z]{26}\b`), "[ULID]"},
	{regexp.MustCompile(`\d{4}-\d{2}-\d{2}(T[0-9:.]+Z?)?`), "[DATE]"},
	{regexp.MustCompile(`\b(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)[a-z]* \d{1,2}, \d{4}\b`), "[DATE]"},
}

func assertPage(t *testing.T, name, html string) {
	t.Helper()
	for _, r := range redactions {
		html = r.pattern.ReplaceAllString(html, r.replacement)
	}
	path := filepath.Join("..", "snapshots", name+".html")
	if os.Getenv("UPDATE_SNAPSHOTS") != "" {
		if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("snapshot %s: %v (run `make snapshots` to create it)", name, err)
	}
	if string(want) != html {
		t.Errorf("snapshot %s differs from %s; run `make snapshots` after an intended change and review the diff", name, path)
	}
}

func snapshot(t *testing.T, client *laraveltest.Client, name, path string) {
	t.Helper()
	// The snapshots are SQLite renders, like the Rust starter's (its tests always run on SQLite):
	// PostgreSQL sorts text by its collation (en_US puts "Gopher hoodie" before "Gopher T-shirt").
	if os.Getenv("TEST_DATABASE_URL") != "" {
		t.Skip("HTML snapshots are recorded on SQLite")
	}
	// They are full-build renders (the header's Admin button, the login page).
	if admin.Headless {
		t.Skip("HTML snapshots are recorded in a full build")
	}
	assertPage(t, name, client.Get(path).AssertOK().Body)
}

// The login page is the same in every preset.
func TestSnapshotsAdminLogin(t *testing.T) {
	client := tests.New(t, "", laraveltest.Env(map[string]string{"SITE_NAME": "Fasty Site"}))
	snapshot(t, client, "admin_login", "/admin/login")
}
