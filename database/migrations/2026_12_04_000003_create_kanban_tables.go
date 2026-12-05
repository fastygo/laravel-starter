package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// The kanban preset's tables. Every preset's tables exist in every database (a single-preset export drops the other files).
func init() { register("2026_12_04_000003_create_kanban_tables", createKanbanTables) }

func createKanbanTables(ctx context.Context) error {
	if err := schema.Create(ctx, "boards", func(t *schema.Blueprint) {
		key(t)
		t.Text("name")
		t.Text("slug").Unique()
		t.Text("description").Nullable()
		stamps(t)
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "board_columns", func(t *schema.Blueprint) {
		key(t)
		owned(t, "board_id", "boards")
		t.Text("name")
		t.BigInteger("position").Default(db.Raw("0"))
		stamps(t)
		t.Index("board_id", "position")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "tasks", func(t *schema.Blueprint) {
		key(t)
		owned(t, "board_id", "boards")
		owned(t, "column_id", "board_columns")
		t.Text("title")
		t.Text("description").Nullable()
		t.Text("priority").Default("normal")
		t.Text("assignee").Nullable()
		t.Text("due_date").Nullable()
		t.BigInteger("position").Default(db.Raw("0"))
		stamps(t)
		t.Index("column_id", "position")
	})
}
