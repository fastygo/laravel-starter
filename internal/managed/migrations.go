package managed

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// Migrations are the add-on's own tables. Register adds them only on a managed project, so an
// unmanaged SQLite database never has them: the host's switch runs `migrate` with the add-on on,
// against the new PostgreSQL database. Names sort after every starter migration.
var Migrations = []db.Migration{
	{Name: "2026_12_07_100001_managed_create_api_tokens", Run: createAPITokens},
}

// api_tokens holds hashes only (SHA-256 of the secret); prefix is the lookup key.
func createAPITokens(ctx context.Context) error {
	return schema.Create(ctx, tokensTable, func(t *schema.Blueprint) {
		t.Text("id").Primary()
		t.Text("name")
		t.Text("prefix").Unique()
		t.Text("token_hash")
		t.Text("scopes").Default("[]")
		t.Text("expires_at")
		t.Text("revoked_at").Nullable()
		t.Text("last_used_at").Nullable()
		t.Text("created_at")
	})
}
