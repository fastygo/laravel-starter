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
	{Name: "2026_12_07_100002_managed_add_versions_and_revisions", Run: addVersionsAndRevisions},
	{Name: "2026_12_08_100003_managed_add_service_actions", Run: addServiceActions},
}

// serviceActions are the product fields a site shows on a service card (a stage badge and two
// call-to-action links). A site that already has them keeps its columns.
var serviceActions = []string{"stage", "action_label", "action_href", "secondary_action_label", "secondary_action_href"}

// addServiceActions adds the nullable service action columns that are missing.
func addServiceActions(ctx context.Context) error {
	if ok, err := schema.HasTable(ctx, "services"); err != nil || !ok {
		return err
	}
	for _, c := range serviceActions {
		ok, err := schema.HasColumn(ctx, "services", c)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		if err := schema.Alter(ctx, "services", func(t *schema.Blueprint) { t.Text(c).Nullable() }); err != nil {
			return err
		}
	}
	return nil
}

// versioned are the tables whose rows carry a version (the ones the API writes). A single-preset
// export lacks some of them; those are skipped.
var versioned = []string{"posts", "pages", "services", "cases", "content_records", "categories", "tags", "comments", "settings"}

// addVersionsAndRevisions adds version (default 1) to the written tables and the revisions table:
// one snapshot per save, from any source (API, MCP, Studio, the built-in agent, the site admin).
func addVersionsAndRevisions(ctx context.Context) error {
	for _, table := range versioned {
		if ok, err := schema.HasTable(ctx, table); err != nil || !ok {
			if err != nil {
				return err
			}
			continue
		}
		if ok, err := schema.HasColumn(ctx, table, "version"); err != nil || ok {
			if err != nil {
				return err
			}
			continue
		}
		if err := schema.Alter(ctx, table, func(t *schema.Blueprint) { t.BigInteger("version").Default(db.Raw("1")) }); err != nil {
			return err
		}
	}
	return schema.Create(ctx, revisionsTable, func(t *schema.Blueprint) {
		t.Text("id").Primary()
		// resource: entry, term, comment, settings, menu; record_id: the row's id.
		t.Text("resource")
		t.Text("record_id")
		t.Text("kind").Default("")
		t.BigInteger("version")
		t.Text("snapshot").Default("{}")
		// author_id: token:<id>, admin or host:<name>; source: api, mcp, admin, studio, agent.
		t.Text("author_id")
		t.Text("source")
		t.Text("reason").Default("")
		t.Text("created_at")
		t.Index("resource", "record_id")
	})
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
