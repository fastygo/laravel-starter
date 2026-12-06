package managed

import (
	"context"
	"encoding/json"

	"go.laravel.com/db"

	"app/internal/admin"
)

// Revision is revision.schema.json: an entry snapshot after a save (or before a delete). The source
// (api, mcp, studio, agent, admin) and the reason are in reason ("updated via mcp").
type Revision struct {
	ID        string          `json:"id"`
	EntryID   string          `json:"entry_id"`
	Locale    string          `json:"locale"`
	Version   int             `json:"version"`
	Snapshot  json.RawMessage `json:"snapshot"`
	AuthorID  string          `json:"author_id"`
	Reason    string          `json:"reason,omitempty"`
	CreatedAt string          `json:"created_at"`
}

func (a *api) revisionOf(rec admin.Record) Revision {
	snap := json.RawMessage(text(rec, "snapshot"))
	if !json.Valid(snap) {
		snap = json.RawMessage("{}")
	}
	reason := text(rec, "reason")
	if s := text(rec, "source"); s != "" {
		reason += " via " + s
	}
	return Revision{ID: text(rec, "id"), EntryID: text(rec, "record_id"), Locale: a.site.Locale, Version: versionOf(rec), Snapshot: snap,
		AuthorID: text(rec, "author_id"), Reason: reason, CreatedAt: stamp(rec["created_at"])}
}

// listRevisions are the entry revisions, newest first (of one entry with q.EntryID).
func (a *api) listRevisions(ctx context.Context, q Query) (List[Revision], error) {
	if !hasTable(ctx, revisionsTable) {
		return pageOf(q, []Revision{}), nil
	}
	query := db.Table(revisionsTable).WhereEq("resource", "entry").OrderByDesc("created_at").OrderByDesc("version").OrderByDesc("id")
	if q.EntryID != "" {
		query = query.WhereEq("record_id", q.EntryID)
	}
	rows, err := admin.Rows(ctx, query)
	if err != nil {
		return List[Revision]{}, err
	}
	out := make([]Revision, 0, len(rows))
	for _, rec := range rows {
		out = append(out, a.revisionOf(rec))
	}
	return pageOf(q, out), nil
}

func (a *api) getRevision(ctx context.Context, id string) (Revision, error) {
	if !hasTable(ctx, revisionsTable) {
		return Revision{}, ErrNotFound
	}
	rec, err := admin.First(ctx, db.Table(revisionsTable).WhereEq("resource", "entry").WhereEq("id", id))
	if err != nil {
		return Revision{}, err
	}
	if rec == nil {
		return Revision{}, ErrNotFound
	}
	return a.revisionOf(rec), nil
}
