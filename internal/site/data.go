package site

import (
	"context"
	"slices"

	"go.laravel.com/db"

	"app/internal/admin"
)

// Record is one row as a map, as templates read it.
type Record = admin.Record

// Insert adds a row to table (a ULID id and timestamps are added) and returns its id.
func Insert(ctx context.Context, table string, rec Record) (string, error) {
	return admin.Source{Table: table}.Insert(ctx, rec, true)
}

// FindBy returns the first row of table whose column equals value, or nil.
func FindBy(ctx context.Context, table, column string, value any) (Record, error) {
	return admin.First(ctx, db.Table(table).WhereEq(column, value))
}

// Rows returns the rows of a query.
func Rows(ctx context.Context, q *db.Query) ([]Record, error) { return admin.Rows(ctx, q) }

// HasRows reports whether table has rows (seeders use it to stay idempotent).
func HasRows(ctx context.Context, table string) (bool, error) {
	return db.Table(table).Exists(ctx)
}

// Text reads a text column ("" when missing or null).
func Text(rec Record, key string) string { return admin.Display(rec[key]) }

// Int reads an integer column (0 when missing).
func Int(rec Record, key string) int64 {
	n, _ := admin.ToInt(rec[key])
	return n
}

// Reorder returns the group's new order: id inserted at position (clamped to the end) among
// the others, which keep their order. Nothing is lost or duplicated.
func Reorder(others []string, id string, position int) []string {
	out := slices.DeleteFunc(slices.Clone(others), func(o string) bool { return o == id })
	position = min(max(position, 0), len(out))
	return slices.Insert(out, position, id)
}

// MoveTo moves id into the group groupColumn = group at position (0-based) and renumbers the
// group's position column, in one transaction so two moves at once cannot leave the group
// half renumbered. Used by the kanban board and the CRM pipeline.
func MoveTo(ctx context.Context, table, id, groupColumn, group string, position int) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		rows, err := Rows(ctx, db.Table(table).WhereEq(groupColumn, group).WhereNe("id", id).OrderBy("position").OrderBy("created_at").OrderBy("id").LockForUpdate())
		if err != nil {
			return err
		}
		others := make([]string, 0, len(rows))
		for _, r := range rows {
			others = append(others, Text(r, "id"))
		}
		stamp := admin.Now()
		for i, rowID := range Reorder(others, id, position) {
			v := db.Values{"position": i}
			if rowID == id {
				v[groupColumn], v["updated_at"] = group, stamp
			}
			if _, err := db.Table(table).WhereEq("id", rowID).Update(ctx, v); err != nil {
				return err
			}
		}
		return nil
	})
}

// Props are the props of a UI8Kit block (camelCase keys, plain values), built in Go so the
// templates stay free of list building.
type Props = map[string]any

// Each maps rows to block items.
func Each(rows []Record, item func(Record) Props) []any {
	out := make([]any, 0, len(rows))
	for _, r := range rows {
		out = append(out, item(r))
	}
	return out
}
