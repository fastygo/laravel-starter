package migrations

import (
	"context"

	"app/internal/entity"
)

// Entity v3 (urn:smarty-cab:entity:3) schema migration: real SQL tables, columns,
// join tables, CHECK constraints, indexes, and _entity_meta.
func init() { register("2026_12_19_000001_create_entity_tables", createEntityTables) }

func createEntityTables(ctx context.Context) error {
	return entity.Migrate(ctx, entity.EmbeddedModel())
}
