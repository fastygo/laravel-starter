package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Site-wide settings (all presets).
func init() { register("2026_12_04_000001_create_site_tables", createSiteTables) }

func createSiteTables(ctx context.Context) error {
	return schema.Create(ctx, "settings", func(t *schema.Blueprint) {
		key(t)
		t.Text("name").Unique()
		t.Text("value").Default("")
		stamps(t)
	})
}
