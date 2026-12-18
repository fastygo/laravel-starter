package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Unified system tables shared identically with fastyrusty/starter (Rust):
// sessions (with user_id TEXT NULL), users, and api_tokens.
func init() { register("2026_12_19_000000_create_system_tables", createSystemTables) }

func createSystemTables(ctx context.Context) error {
	if err := schema.Create(ctx, "sessions", func(t *schema.Blueprint) {
		t.Text("id").Primary()
		t.Text("user_id").Nullable().Index()
		t.Text("ip_address").Nullable()
		t.Text("user_agent").Nullable()
		t.LongText("payload")
		t.Timestamp("last_activity").Index()
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "users", func(t *schema.Blueprint) {
		t.Text("id").Primary()
		t.Text("email").Unique()
		t.Text("name").Default("")
		t.Text("role").Default("editor")
		t.Text("provider").Default("local")
		t.Text("external_id").Nullable().Unique()
		t.Text("password_hash").Nullable()
		t.Text("created_at")
		t.Text("updated_at")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "api_tokens", func(t *schema.Blueprint) {
		t.Text("id").Primary()
		t.Text("name")
		t.Text("token_hash").Unique()
		t.Text("scopes").Default("")
		t.Text("user_id").Nullable()
		t.Text("last_used_at").Nullable()
		t.Text("expires_at").Nullable()
		t.Text("created_at")
	})
}
