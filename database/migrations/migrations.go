package migrations

import (
	"cmp"
	"context"
	"slices"

	"go.laravel.com/db"
)

// All lists all migrations in deterministic order (matching fastyrusty/starter 1:1).
var All []db.Migration

func register(name string, run func(ctx context.Context) error) {
	All = append(All, db.Migration{Name: name, Run: run})
	slices.SortFunc(All, func(a, b db.Migration) int { return cmp.Compare(a.Name, b.Name) })
}
