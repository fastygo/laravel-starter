package managed

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/db"

	"app/internal/admin"
)

// Writes (phase 4). The conflict policy is last-write-wins by default (the Regular license): any
// save from the API, MCP, Studio, the built-in agent or the site admin updates the row, bumps its
// version and appends a revision, so history is never lost. With Strict (BUILDY_STRICT_VERSIONS=1,
// reserved for the Extended license) a write that names a stale version (body "version" or an
// If-Match header) gets 409 with a field diff instead.

const revisionsTable = "revisions"

// Actor is who writes: recorded on the revision.
type Actor struct {
	// ID: token:<id>, admin, or host:<name>.
	ID string
	// Source: api, mcp, admin, studio or agent.
	Source string
}

func actorOf(tok *Token, source string) Actor {
	id := "anonymous"
	if tok != nil {
		id = "token:" + tok.ID
	}
	return Actor{ID: id, Source: cmp.Or(source, "api")}
}

// writable is one source table the API writes: which contract fields map to which columns.
func (a *api) sourceOfKind(kind string) (source, bool) {
	srcs := a.sources()
	i := slices.IndexFunc(srcs, func(s source) bool { return s.kind == kind })
	if i < 0 {
		return source{}, false
	}
	return srcs[i], true
}

func sourceOfTable(table string) (source, bool) {
	i := slices.IndexFunc(sources, func(s source) bool { return s.table == table })
	if i < 0 {
		return source{}, false
	}
	return sources[i], true
}

// statusesOf are the statuses a table stores (the admin's select options).
var statusesOf = map[string][]string{
	"posts":           {"draft", "published", "archived"},
	"pages":           {"draft", "published"},
	"services":        {"draft", "published"},
	"cases":           {"draft", "published"},
	"content_records": {"draft", "published"},
}

// metaColumns are the metadata keys a table stores in its own columns.
var metaColumns = map[string][]string{
	"posts":    {"author", "cover_image"},
	"pages":    {"show_in_nav"},
	"services": {"icon", "price_from_cents", "stage", "action_label", "action_href", "secondary_action_label", "secondary_action_href"},
	"cases":    {"client", "cover_image", "service_id", "completed_on"},
}

func str(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

func bit(v any) (int, bool) {
	switch x := v.(type) {
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case float64:
		if x != 0 {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

// timeText parses an RFC 3339 time into the starter's storage format.
func timeText(v any) (string, bool) {
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	if s == "" {
		return "", true
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return "", false
	}
	return t.UTC().Format("2006-01-02T15:04:05Z"), true
}

// uniqueSlug answers slug, or slug-2, slug-3, ... when another row of table has it.
func uniqueSlug(ctx context.Context, q func() *db.Query, slug, id string) (string, error) {
	base := cmp.Or(slug, "entry")
	for i := 1; i < 1000; i++ {
		try := base
		if i > 1 {
			try = fmt.Sprintf("%s-%d", base, i)
		}
		query := q().WhereEq("slug", try)
		if id != "" {
			query = query.WhereNe("id", id)
		}
		n, err := query.Count(ctx)
		if err != nil {
			return "", err
		}
		if n == 0 {
			return try, nil
		}
	}
	return "", invalid("slug", "no free slug")
}

// entryValues maps a contract entry body (only the fields it has) onto src's columns.
func (a *api) entryValues(ctx context.Context, src source, in map[string]any, id string) (db.Values, *Problem) {
	v := db.Values{}
	for k := range in {
		switch k {
		case "id", "kind", "locale", "version", "visibility", "created_at", "updated_at", "format", "title", "slug", "status",
			"content", "excerpt", "published_at", "pinned", "order", "terms", "metadata":
		default:
			return nil, invalid(k, "unknown field "+k)
		}
	}
	if l, ok := in["locale"].(string); ok && l != a.site.Locale {
		return nil, invalid("locale", "this site has one locale: "+a.site.Locale)
	}
	if vis, ok := in["visibility"].(string); ok && vis != public {
		return nil, invalid("visibility", "only public entries are supported")
	}
	if f, ok := in["format"].(string); ok && f != "markdown" {
		return nil, invalid("format", "content is Markdown")
	}
	if x, ok := in["title"]; ok {
		s, ok := str(x)
		if !ok || strings.TrimSpace(s) == "" {
			return nil, invalid("title", "title must be a non-empty string")
		}
		v["title"] = strings.TrimSpace(s)
	}
	if x, ok := in["slug"]; ok {
		s, ok := str(x)
		if !ok || admin.Slugify(s) != s || s == "" {
			return nil, invalid("slug", "slug must be lowercase ASCII words joined by dashes")
		}
		v["slug"] = s
	}
	if x, ok := in["status"]; ok {
		s, _ := str(x)
		if !slices.Contains(statusesOf[src.table], s) {
			return nil, invalid("status", "status must be one of "+strings.Join(statusesOf[src.table], ", "))
		}
		v["status"] = s
	}
	if x, ok := in["content"]; ok {
		s, ok := str(x)
		if !ok {
			return nil, invalid("content", "content must be a Markdown string")
		}
		// Trimmed like the admin form trims every text field, so a save from either side keeps the same bytes.
		v["body_md"] = strings.TrimSpace(s)
	}
	if x, ok := in["excerpt"]; ok {
		s, ok := str(x)
		if !ok || src.summary == "" {
			return nil, invalid("excerpt", "this kind has no excerpt")
		}
		v[src.summary] = strings.TrimSpace(s)
	}
	if x, ok := in["published_at"]; ok {
		s, ok := timeText(x)
		if !ok || src.table != "posts" {
			return nil, invalid("published_at", "published_at is an RFC 3339 time on posts")
		}
		v["published_at"] = nilIfEmpty(s)
	}
	if x, ok := in["pinned"]; ok {
		n, ok := bit(x)
		if !ok || src.table != "posts" {
			return nil, invalid("pinned", "pinned is a boolean on posts")
		}
		v["featured"] = n
	}
	if x, ok := in["order"]; ok {
		n, ok := x.(float64)
		if !ok || (src.table != "pages" && src.table != "services") {
			return nil, invalid("order", "order is an integer on pages and services")
		}
		v["position"] = int64(n)
	}
	if x, ok := in["terms"]; ok {
		if src.table != "posts" {
			return nil, invalid("terms", "only posts have terms")
		}
		refs, ok := x.([]any)
		if !ok {
			return nil, invalid("terms", "terms is a list of {taxonomy, term_id}")
		}
		category, tags := "", []string{}
		for _, r := range refs {
			m, _ := r.(map[string]any)
			tx, _ := str(m["taxonomy"])
			tid, _ := str(m["term_id"])
			table := map[string]string{"category": "categories", "tag": "tags"}[tx]
			if table == "" || tid == "" {
				return nil, invalid("terms", "a term is {taxonomy: category|tag, term_id}")
			}
			if n, err := db.Table(table).WhereEq("id", tid).Count(ctx); err != nil || n == 0 {
				return nil, invalid("terms", "no "+tx+" "+tid)
			}
			if tx == "category" {
				if category != "" {
					return nil, invalid("terms", "a post has one category")
				}
				category = tid
			} else if !slices.Contains(tags, tid) {
				tags = append(tags, tid)
			}
		}
		raw, _ := json.Marshal(tags)
		v["category_id"], v["tag_ids"] = nilIfEmpty(category), string(raw)
	}
	if x, ok := in["metadata"]; ok {
		m, ok := x.(map[string]any)
		if !ok {
			return nil, invalid("metadata", "metadata is {key: {value}}")
		}
		for k, mv := range m {
			if k == "url" {
				continue
			}
			if !slices.Contains(metaColumns[src.table], k) {
				return nil, invalid("metadata."+k, "unknown metadata key "+k)
			}
			val := mv
			if w, ok := mv.(map[string]any); ok {
				val = w["value"]
			}
			switch k {
			case "show_in_nav":
				n, ok := bit(val)
				if !ok {
					return nil, invalid("metadata."+k, k+" is a boolean")
				}
				v[k] = n
			case "price_from_cents":
				n, ok := val.(float64)
				if !ok && val != nil {
					return nil, invalid("metadata."+k, k+" is an integer")
				}
				if val == nil {
					v[k] = nil
				} else {
					v[k] = int64(n)
				}
			default:
				s, ok := val.(string)
				if !ok && val != nil {
					return nil, invalid("metadata."+k, k+" is a string")
				}
				s = strings.TrimSpace(s)
				if strings.HasSuffix(k, "_href") && s != "" && !hrefOK(s) {
					return nil, invalid("metadata."+k, k+" must be a path on this site (/...) or an http(s) URL")
				}
				if strings.HasSuffix(k, "_label") || k == "stage" {
					if utf8.RuneCountInString(s) > 80 {
						return nil, invalid("metadata."+k, k+" is at most 80 characters")
					}
				}
				v[k] = nilIfEmpty(s)
			}
		}
	}
	_ = id
	return v, nil
}

// hrefOK accepts a path on this site (/..., not //host) or an absolute http(s) URL with a host.
func hrefOK(s string) bool {
	if strings.ContainsAny(s, " \t\r\n\\") {
		return false
	}
	if strings.HasPrefix(s, "/") {
		return !strings.HasPrefix(s, "//")
	}
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// rowOf reads one row of table by id (nil = none).
func rowOf(ctx context.Context, table, id string) (admin.Record, error) {
	return admin.First(ctx, db.Table(table).WhereEq("id", id))
}

// conflict checks the version a strict write names against the row's (409 with the diff). In the
// default last-write-wins mode it never fails.
func (a *api) conflict(current Entry, in map[string]any, ifMatch int) *Problem {
	return a.conflictOf(current, current.Version, in, ifMatch)
}

// conflictOf is conflict for any record at version (an entry, a settings row).
func (a *api) conflictOf(current any, version int, in map[string]any, ifMatch int) *Problem {
	if !a.site.Strict {
		return nil
	}
	want := ifMatch
	if n, ok := in["version"].(float64); ok {
		want = int(n)
	}
	if want == 0 || want == version {
		return nil
	}
	cur, _ := json.Marshal(current)
	var curMap map[string]any
	_ = json.Unmarshal(cur, &curMap)
	diff := map[string]any{}
	for k, yours := range in {
		if k == "version" {
			continue
		}
		if theirs, ok := curMap[k]; !ok || !reflect.DeepEqual(theirs, yours) {
			diff[k] = map[string]any{"yours": yours, "current": curMap[k]}
		}
	}
	return &Problem{Status: http.StatusConflict, Code: "conflict",
		Message: fmt.Sprintf("version %d is stale: the record is at version %d; read it again, merge and retry", want, version),
		Details: map[string]any{"current_version": version, "your_version": want, "diff": diff, "current": current}}
}

// revise appends a revision of an entry (its snapshot after the write, or before a delete).
func (a *api) revise(ctx context.Context, resource, recordID, kind string, version int, snapshot any, who Actor, reason string) error {
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	return db.Table(revisionsTable).Insert(ctx, db.Values{
		"id": admin.NewID(), "resource": resource, "record_id": recordID, "kind": kind, "version": version, "snapshot": string(raw),
		"author_id": who.ID, "source": who.Source, "reason": reason, "created_at": stampAt(time.Now()),
	})
}

// CreateEntry stores a new entry of in["kind"] (post, page, service, case or a runtime content type).
func (a *api) createEntry(ctx context.Context, who Actor, in map[string]any) (Entry, error) {
	return a.createEntryAs(ctx, who, in, "", 0, "created")
}

// createEntryAs is createEntry with the id and version of a restored revision (restoreID "" = a
// new entry) and the reason its revision records.
func (a *api) createEntryAs(ctx context.Context, who Actor, in map[string]any, restoreID string, restoreVersion int, reason string) (Entry, error) {
	kind, _ := in["kind"].(string)
	src, ok := a.sourceOfKind(kind)
	if !ok {
		ct, err := a.runtimeKind(ctx, kind)
		if err != nil {
			return Entry{}, err
		}
		if ct != nil {
			return a.createRecord(ctx, who, ct, in, restoreID, restoreVersion, reason)
		}
	}
	if !ok || !hasTable(ctx, src.table) {
		return Entry{}, invalid("kind", "kind must be one of the site's entry kinds (see the manifest)")
	}
	if t, _ := in["title"].(string); strings.TrimSpace(t) == "" {
		return Entry{}, invalid("title", "title is required")
	}
	v, p := a.entryValues(ctx, src, in, "")
	if p != nil {
		return Entry{}, p
	}
	var out Entry
	err := db.Transaction(ctx, func(ctx context.Context) error {
		slug, _ := v["slug"].(string)
		if slug == "" {
			slug = admin.Slugify(v["title"].(string))
		}
		slug, err := uniqueSlug(ctx, func() *db.Query { return db.Table(src.table) }, slug, "")
		if err != nil {
			return err
		}
		now := admin.Now()
		id, version := restoreID, restoreVersion
		if id == "" {
			id, version = admin.NewID(), 1
		}
		v["id"], v["slug"], v["created_at"], v["updated_at"], v["version"] = id, slug, now, now, version
		if _, ok := v["status"]; !ok {
			v["status"] = "draft"
		}
		if src.table == "posts" && v["status"] == published && v["published_at"] == nil {
			v["published_at"] = now
		}
		if err := db.Table(src.table).Insert(ctx, v); err != nil {
			return err
		}
		rec, err := rowOf(ctx, src.table, id)
		if err != nil {
			return err
		}
		out = a.entryOf(src, rec)
		return a.revise(ctx, "entry", id, src.kind, out.Version, out, who, reason)
	})
	return out, err
}

// UpdateEntry changes the fields in carries (the others stay), bumps the version and keeps a revision.
func (a *api) updateEntry(ctx context.Context, who Actor, id string, in map[string]any, ifMatch int) (Entry, error) {
	return a.updateEntryAs(ctx, who, id, in, ifMatch, "updated")
}

func (a *api) updateEntryAs(ctx context.Context, who Actor, id string, in map[string]any, ifMatch int, reason string) (Entry, error) {
	ct, err := a.recordOf(ctx, id)
	if err != nil {
		return Entry{}, err
	}
	if ct != nil {
		return a.updateRecord(ctx, who, ct, id, in, ifMatch, reason)
	}
	var out Entry
	err = db.Transaction(ctx, func(ctx context.Context) error {
		for _, src := range a.sources() {
			if !hasTable(ctx, src.table) {
				continue
			}
			rec, err := admin.First(ctx, db.Table(src.table).WhereEq("id", id).LockForUpdate())
			if err != nil {
				return err
			}
			if rec == nil {
				continue
			}
			current := a.entryOf(src, rec)
			if k, ok := in["kind"].(string); ok && k != src.kind {
				return invalid("kind", "the kind of an entry cannot change")
			}
			if p := a.conflict(current, in, ifMatch); p != nil {
				return p
			}
			v, p := a.entryValues(ctx, src, in, id)
			if p != nil {
				return p
			}
			if s, ok := v["slug"].(string); ok {
				if n, err := db.Table(src.table).WhereEq("slug", s).WhereNe("id", id).Count(ctx); err != nil || n > 0 {
					return invalid("slug", "another entry has the slug "+s)
				}
			}
			if src.table == "posts" && v["status"] == published && text(rec, "published_at") == "" {
				if _, set := v["published_at"]; !set {
					v["published_at"] = admin.Now()
				}
			}
			v["updated_at"], v["version"] = admin.Now(), current.Version+1
			if _, err := db.Table(src.table).WhereEq("id", id).Update(ctx, v); err != nil {
				return err
			}
			if rec, err = rowOf(ctx, src.table, id); err != nil {
				return err
			}
			out = a.entryOf(src, rec)
			return a.revise(ctx, "entry", id, src.kind, out.Version, out, who, reason)
		}
		return ErrNotFound
	})
	return out, err
}

// DeleteEntry removes an entry; its last snapshot stays in the revisions.
func (a *api) deleteEntry(ctx context.Context, who Actor, id string, ifMatch int) error {
	ct, err := a.recordOf(ctx, id)
	if err != nil {
		return err
	}
	if ct != nil {
		return a.deleteRecord(ctx, who, ct, id, ifMatch)
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, src := range a.sources() {
			if !hasTable(ctx, src.table) {
				continue
			}
			rec, err := rowOf(ctx, src.table, id)
			if err != nil {
				return err
			}
			if rec == nil {
				continue
			}
			current := a.entryOf(src, rec)
			if p := a.conflict(current, map[string]any{}, ifMatch); p != nil {
				return p
			}
			if err := a.revise(ctx, "entry", id, src.kind, current.Version+1, current, who, "deleted"); err != nil {
				return err
			}
			_, err = db.Table(src.table).WhereEq("id", id).Delete(ctx)
			return err
		}
		return ErrNotFound
	})
}

// restoreRevision is POST /revisions/{id}/restore: it puts the entry back to the revision's
// snapshot (a new version with the reason "restored"), re-creating it with the same id when it was
// deleted. It answers the entry and whether it was re-created.
func (a *api) restoreRevision(ctx context.Context, who Actor, revisionID string, ifMatch int) (Entry, bool, error) {
	rev, err := a.getRevision(ctx, revisionID)
	if err != nil {
		return Entry{}, false, err
	}
	var snap map[string]any
	if err := json.Unmarshal(rev.Snapshot, &snap); err != nil || snap == nil {
		return Entry{}, false, invalid("snapshot", "the revision has no snapshot")
	}
	kind, _ := snap["kind"].(string)
	var in map[string]any
	if src, ok := a.sourceOfKind(kind); ok {
		in = restoreInput(src, snap)
	} else {
		ct, err := a.runtimeKind(ctx, kind)
		if err != nil {
			return Entry{}, false, err
		}
		if ct == nil {
			return Entry{}, false, gone(kind)
		}
		in = recordRestoreInput(ct, snap)
	}
	id := rev.EntryID
	exists := false
	if ct, err := a.recordOf(ctx, id); err != nil {
		return Entry{}, false, err
	} else if ct != nil {
		exists = true
	}
	for _, src := range a.sources() {
		if exists {
			break
		}
		if hasTable(ctx, src.table) {
			n, err := db.Table(src.table).WhereEq("id", id).Count(ctx)
			if err != nil {
				return Entry{}, false, err
			}
			exists = n > 0
		}
	}
	if exists {
		e, err := a.updateEntryAs(ctx, who, id, in, ifMatch, "restored")
		return e, false, err
	}
	version, err := nextVersion(ctx, id)
	if err != nil {
		return Entry{}, false, err
	}
	e, err := a.createEntryAs(ctx, who, in, id, version, "restored")
	return e, true, err
}

// restoreInput is the body that puts an entry back to a revision's snapshot: every field the kind
// has, with the snapshot's value or the cleared one, so the restored entry equals the snapshot.
func restoreInput(src source, snap map[string]any) map[string]any {
	m := map[string]any{}
	for _, k := range []string{"kind", "title", "slug", "status", "content"} {
		if v, ok := snap[k]; ok {
			m[k] = v
		}
	}
	or := func(k string, empty any) any {
		if v, ok := snap[k]; ok {
			return v
		}
		return empty
	}
	if src.summary != "" {
		m["excerpt"] = or("excerpt", "")
	}
	if src.table == "posts" {
		m["published_at"], m["pinned"], m["terms"] = or("published_at", ""), or("pinned", false), or("terms", []any{})
	}
	if o, ok := snap["order"]; ok && (src.table == "pages" || src.table == "services") {
		m["order"] = o
	}
	meta, _ := snap["metadata"].(map[string]any)
	out := map[string]any{}
	for _, k := range metaColumns[src.table] {
		var v any
		if k == "show_in_nav" {
			v = false
		}
		if mv, ok := meta[k]; ok {
			v = mv
			if w, ok := mv.(map[string]any); ok {
				v = w["value"]
			}
		}
		out[k] = v
	}
	if len(out) > 0 {
		m["metadata"] = out
	}
	return m
}

// recordRestoreInput is restoreInput for a record of a runtime content type.
func recordRestoreInput(ct *admin.ContentType, snap map[string]any) map[string]any {
	m := map[string]any{}
	for _, k := range []string{"kind", "title", "slug", "status"} {
		if v, ok := snap[k]; ok {
			m[k] = v
		}
	}
	meta, _ := snap["metadata"].(map[string]any)
	out := map[string]any{}
	for _, f := range ct.Fields {
		if f.Name == "status" {
			continue
		}
		key := "field:" + f.Name
		var v any
		if mv, ok := meta[key]; ok {
			v = mv
			if w, ok := mv.(map[string]any); ok {
				v = w["value"]
			}
		}
		out[key] = v
	}
	m["metadata"] = out
	return m
}

// Terms.

func (a *api) termTable(taxonomy string) (string, bool) {
	for _, tx := range taxonomyTables {
		if tx.id == taxonomy && a.site.has("post") {
			return tx.table, true
		}
	}
	return "", false
}

func (a *api) termValues(in map[string]any) (db.Values, *Problem) {
	v := db.Values{}
	for k, x := range in {
		switch k {
		case "id", "locale", "taxonomy_id", "version", "created_at", "updated_at":
		case "name":
			s, ok := str(x)
			if !ok || strings.TrimSpace(s) == "" {
				return nil, invalid("name", "name must be a non-empty string")
			}
			v["name"] = strings.TrimSpace(s)
		case "slug":
			s, ok := str(x)
			if !ok || s == "" || admin.Slugify(s) != s {
				return nil, invalid("slug", "slug must be lowercase ASCII words joined by dashes")
			}
			v["slug"] = s
		case "description":
			s, ok := str(x)
			if !ok {
				return nil, invalid("description", "description is a string")
			}
			v["description"] = nilIfEmpty(s)
		default:
			return nil, invalid(k, "unknown field "+k)
		}
	}
	return v, nil
}

func (a *api) createTerm(ctx context.Context, who Actor, in map[string]any) (Term, error) {
	tx, _ := in["taxonomy_id"].(string)
	table, ok := a.termTable(tx)
	if !ok || !hasTable(ctx, table) {
		return Term{}, invalid("taxonomy_id", "taxonomy_id must be category or tag")
	}
	if n, _ := in["name"].(string); strings.TrimSpace(n) == "" {
		return Term{}, invalid("name", "name is required")
	}
	v, p := a.termValues(in)
	if p != nil {
		return Term{}, p
	}
	var out Term
	err := db.Transaction(ctx, func(ctx context.Context) error {
		slug, _ := v["slug"].(string)
		slug, err := uniqueSlug(ctx, func() *db.Query { return db.Table(table) }, cmp.Or(slug, admin.Slugify(v["name"].(string))), "")
		if err != nil {
			return err
		}
		now := admin.Now()
		id := admin.NewID()
		v["id"], v["slug"], v["created_at"], v["updated_at"], v["version"] = id, slug, now, now, 1
		if table == "tags" {
			delete(v, "description")
		}
		if err := db.Table(table).Insert(ctx, v); err != nil {
			return err
		}
		if out, err = a.getTerm(ctx, id); err != nil {
			return err
		}
		return a.revise(ctx, "term", id, tx, out.Version, out, who, "created")
	})
	return out, err
}

func (a *api) updateTerm(ctx context.Context, who Actor, id string, in map[string]any, ifMatch int) (Term, error) {
	var out Term
	err := db.Transaction(ctx, func(ctx context.Context) error {
		current, err := a.getTerm(ctx, id)
		if err != nil {
			return err
		}
		if a.site.Strict {
			want := ifMatch
			if n, ok := in["version"].(float64); ok {
				want = int(n)
			}
			if want != 0 && want != current.Version {
				return &Problem{Status: http.StatusConflict, Code: "conflict", Message: "stale version", Details: map[string]any{"current": current, "current_version": current.Version}}
			}
		}
		v, p := a.termValues(in)
		if p != nil {
			return p
		}
		table, _ := a.termTable(current.TaxonomyID)
		if table == "tags" {
			delete(v, "description")
		}
		if s, ok := v["slug"].(string); ok {
			if n, err := db.Table(table).WhereEq("slug", s).WhereNe("id", id).Count(ctx); err != nil || n > 0 {
				return invalid("slug", "another term has the slug "+s)
			}
		}
		v["updated_at"], v["version"] = admin.Now(), current.Version+1
		if _, err := db.Table(table).WhereEq("id", id).Update(ctx, v); err != nil {
			return err
		}
		if out, err = a.getTerm(ctx, id); err != nil {
			return err
		}
		return a.revise(ctx, "term", id, current.TaxonomyID, out.Version, out, who, "updated")
	})
	return out, err
}

func (a *api) deleteTerm(ctx context.Context, who Actor, id string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		current, err := a.getTerm(ctx, id)
		if err != nil {
			return err
		}
		table, _ := a.termTable(current.TaxonomyID)
		if err := a.revise(ctx, "term", id, current.TaxonomyID, current.Version+1, current, who, "deleted"); err != nil {
			return err
		}
		_, err = db.Table(table).WhereEq("id", id).Delete(ctx)
		return err
	})
}

// Comments: moderation (status) and content.

func (a *api) updateComment(ctx context.Context, who Actor, id string, in map[string]any) (Comment, error) {
	var out Comment
	err := db.Transaction(ctx, func(ctx context.Context) error {
		all, err := a.commentsOf(ctx, true, "", id, "")
		if err != nil {
			return err
		}
		if len(all) == 0 {
			return ErrNotFound
		}
		v := db.Values{}
		for k, x := range in {
			switch k {
			case "id", "entry_id", "locale", "version", "created_at", "updated_at", "author_name":
			case "status":
				s, _ := str(x)
				if !slices.Contains([]string{"approved", "hold", "spam"}, s) {
					return invalid("status", "status must be approved, hold or spam")
				}
				v["status"] = starterCommentStatus(s)
			case "content":
				s, ok := str(x)
				if !ok || strings.TrimSpace(s) == "" {
					return invalid("content", "content must be a non-empty string")
				}
				v["body"] = s
			default:
				return invalid(k, "unknown field "+k)
			}
		}
		v["updated_at"], v["version"] = admin.Now(), all[0].Version+1
		if _, err := db.Table("comments").WhereEq("id", id).Update(ctx, v); err != nil {
			return err
		}
		all, err = a.commentsOf(ctx, true, "", id, "")
		if err != nil || len(all) == 0 {
			return cmp.Or(err, ErrNotFound)
		}
		out = all[0]
		return a.revise(ctx, "comment", id, "comment", out.Version, out, who, "updated")
	})
	return out, err
}

func (a *api) deleteComment(ctx context.Context, who Actor, id string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		all, err := a.commentsOf(ctx, true, "", id, "")
		if err != nil {
			return err
		}
		if len(all) == 0 {
			return ErrNotFound
		}
		if err := a.revise(ctx, "comment", id, "comment", all[0].Version+1, all[0], who, "deleted"); err != nil {
			return err
		}
		_, err = db.Table("comments").WhereEq("id", id).Delete(ctx)
		return err
	})
}

// Settings: the description (the title is SITE_NAME, set on the server), and one key.

// Setting is a settings row as GET|PUT /settings/{key} answers it.
type Setting struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	Version   int    `json:"version"`
	UpdatedAt string `json:"updated_at"`
}

func settingOf(rec admin.Record) Setting {
	_, u := stamps(rec)
	return Setting{Key: text(rec, "name"), Value: text(rec, "value"), Version: versionOf(rec), UpdatedAt: u}
}

var settingKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,79}$`)

// setting is one row of the settings table.
func (a *api) setting(ctx context.Context, key string) (Setting, error) {
	if !settingKey.MatchString(key) || !hasTable(ctx, "settings") {
		return Setting{}, ErrNotFound
	}
	rec, err := admin.First(ctx, db.Table("settings").WhereEq("name", key))
	if err != nil {
		return Setting{}, err
	}
	if rec == nil {
		return Setting{}, ErrNotFound
	}
	return settingOf(rec), nil
}

// putSetting is PUT /settings/{key} ({value}): it sets one settings row, creating it when missing.
// The title is not a row: it is SITE_NAME, set on the server.
func (a *api) putSetting(ctx context.Context, who Actor, key string, in map[string]any, ifMatch int) (Setting, error) {
	if !settingKey.MatchString(key) {
		return Setting{}, invalid("key", "a settings key is lowercase letters, digits and underscores, starting with a letter (at most 80)")
	}
	if key == "title" || key == "site_name" {
		return Setting{}, invalid("key", "the title is the site name (SITE_NAME), set on the server")
	}
	if !hasTable(ctx, "settings") {
		return Setting{}, invalid("key", "this site has no settings table")
	}
	for k := range in {
		if !slices.Contains([]string{"key", "value", "version", "updated_at"}, k) {
			return Setting{}, invalid(k, "unknown field "+k)
		}
	}
	raw, has := in["value"]
	if !has {
		return Setting{}, invalid("value", "value is required")
	}
	// null clears the value, as for the description.
	var value string
	switch x := raw.(type) {
	case nil:
	case string:
		value = x
	case float64, bool:
		b, _ := json.Marshal(x)
		value = string(b)
	default:
		return Setting{}, invalid("value", "value is a string, a number or a boolean")
	}
	if utf8.RuneCountInString(value) > 10000 {
		return Setting{}, invalid("value", "value is at most 10000 characters")
	}
	var out Setting
	err := db.Transaction(ctx, func(ctx context.Context) error {
		rec, err := admin.First(ctx, db.Table("settings").WhereEq("name", key).LockForUpdate())
		if err != nil {
			return err
		}
		now := admin.Now()
		if rec == nil {
			err = db.Table("settings").Insert(ctx, db.Values{"id": admin.NewID(), "name": key, "value": value, "created_at": now, "updated_at": now, "version": 1})
		} else {
			current := settingOf(rec)
			if p := a.conflictOf(current, current.Version, in, ifMatch); p != nil {
				return p
			}
			_, err = db.Table("settings").WhereEq("id", text(rec, "id")).Update(ctx, db.Values{"value": value, "updated_at": now, "version": current.Version + 1})
		}
		if err != nil {
			return err
		}
		if out, err = a.setting(ctx, key); err != nil {
			return err
		}
		site, err := a.settingsOf(ctx)
		if err != nil {
			return err
		}
		return a.revise(ctx, "settings", "site", "settings", site.Version, site, who, "updated")
	})
	return out, err
}

func (a *api) updateSettings(ctx context.Context, who Actor, in map[string]any) (Settings, error) {
	var out Settings
	err := db.Transaction(ctx, func(ctx context.Context) error {
		for k, x := range in {
			switch k {
			case "id", "locale", "language", "version", "created_at", "updated_at":
			case "title":
				if s, _ := str(x); s != a.site.Name {
					return invalid("title", "the title is the site name (SITE_NAME), set on the server")
				}
			case "description":
				s, ok := str(x)
				if !ok {
					return invalid("description", "description is a string")
				}
				rec, err := admin.First(ctx, db.Table("settings").WhereEq("name", "description"))
				if err != nil {
					return err
				}
				now := admin.Now()
				if rec == nil {
					err = db.Table("settings").Insert(ctx, db.Values{"id": admin.NewID(), "name": "description", "value": s, "created_at": now, "updated_at": now, "version": 1})
				} else {
					_, err = db.Table("settings").WhereEq("id", text(rec, "id")).Update(ctx, db.Values{"value": s, "updated_at": now, "version": versionOf(rec) + 1})
				}
				if err != nil {
					return err
				}
			default:
				return invalid(k, "unknown field "+k)
			}
		}
		var err error
		if out, err = a.settingsOf(ctx); err != nil {
			return err
		}
		return a.revise(ctx, "settings", "site", "settings", out.Version, out, who, "updated")
	})
	return out, err
}

// Menus: the primary menu is the published pages with show_in_nav, by position.

func (a *api) updateMenu(ctx context.Context, who Actor, id string, in map[string]any) (Menu, error) {
	if id != "primary" {
		return Menu{}, ErrNotFound
	}
	items, ok := in["items"].([]any)
	if !ok || !a.site.has("page") || !hasTable(ctx, "pages") {
		return Menu{}, invalid("items", "items is a list of {target: {kind: page, id}}")
	}
	var ids []string
	for _, it := range items {
		m, _ := it.(map[string]any)
		t, _ := m["target"].(map[string]any)
		kind, _ := str(t["kind"])
		pid, _ := str(t["id"])
		if kind != "page" || pid == "" {
			return Menu{}, invalid("items", "the primary menu lists pages: {target: {kind: page, id}}")
		}
		ids = append(ids, pid)
	}
	var out Menu
	err := db.Transaction(ctx, func(ctx context.Context) error {
		pages, err := admin.Rows(ctx, db.Table("pages"))
		if err != nil {
			return err
		}
		for _, p := range pages {
			pid := text(p, "id")
			pos := slices.Index(ids, pid)
			nav, _ := admin.ToInt(p["show_in_nav"])
			v := db.Values{}
			if pos >= 0 {
				v["show_in_nav"], v["position"] = 1, pos
			} else if nav != 0 {
				v["show_in_nav"] = 0
			}
			if len(v) == 0 {
				continue
			}
			v["version"], v["updated_at"] = versionOf(p)+1, admin.Now()
			if _, err := db.Table("pages").WhereEq("id", pid).Update(ctx, v); err != nil {
				return err
			}
		}
		for _, pid := range ids {
			if n, err := db.Table("pages").WhereEq("id", pid).Count(ctx); err != nil || n == 0 {
				return invalid("items", "no page "+pid)
			}
		}
		if out, err = a.primaryMenu(ctx); err != nil {
			return err
		}
		return a.revise(ctx, "menu", "primary", "menu", 1, out, who, "updated")
	})
	return out, err
}

// Admin saves (admin.Revise): the same version bump and revision as an API write.
func (a *api) adminRevise(ctx context.Context, table string, ids []string, op string) {
	if !hasTable(ctx, revisionsTable) {
		return
	}
	who := Actor{ID: "admin", Source: "admin"}
	for _, id := range ids {
		if err := a.adminReviseOne(ctx, table, id, op, who); err != nil {
			slog.WarnContext(ctx, "managed: no revision for an admin save", "table", table, "id", id, "error", err)
		}
	}
}

func (a *api) adminReviseOne(ctx context.Context, table, id, op string, who Actor) error {
	rec, err := rowOf(ctx, table, id)
	if err != nil || rec == nil {
		return err
	}
	version := versionOf(rec)
	if op == "update" {
		version++
		if _, err := db.Table(table).WhereEq("id", id).Update(ctx, db.Values{"version": version}); err != nil {
			return err
		}
		rec["version"] = version
	}
	if op == "delete" {
		version++
	}
	reason := map[string]string{"create": "created", "update": "updated", "delete": "deleted"}[op]
	switch {
	case table == "content_records":
		all, err := a.entriesOf(ctx, entryFilter{id: id, drafts: true})
		if err != nil || len(all) == 0 {
			return err
		}
		return a.revise(ctx, "entry", id, all[0].Kind, version, all[0], who, reason)
	case table == "categories" || table == "tags":
		t, err := a.getTerm(ctx, id)
		if err != nil {
			return err
		}
		return a.revise(ctx, "term", id, t.TaxonomyID, version, t, who, reason)
	case table == "comments":
		all, err := a.commentsOf(ctx, true, "", id, "")
		if err != nil || len(all) == 0 {
			return err
		}
		return a.revise(ctx, "comment", id, "comment", version, all[0], who, reason)
	}
	if src, ok := sourceOfTable(table); ok {
		e := a.entryOf(src, rec)
		return a.revise(ctx, "entry", id, src.kind, version, e, who, reason)
	}
	return nil
}

// createComment adds a comment as the site owner (a token holder): it is approved at once. The
// checks are the public form's (author name up to 80 characters, text of 2 to 2000), on a post
// that exists; the text is stored trimmed and rendered escaped, as every comment is.
func (a *api) createComment(ctx context.Context, who Actor, in map[string]any) (Comment, error) {
	if !a.site.has("post") || !hasTable(ctx, "comments") || !hasTable(ctx, "posts") {
		return Comment{}, invalid("entry_id", "this site has no comments")
	}
	for k := range in {
		switch k {
		case "entry_id", "content", "author_name":
		default:
			return Comment{}, invalid(k, "unknown field "+k)
		}
	}
	entryID, _ := str(in["entry_id"])
	content, ok := str(in["content"])
	content = strings.TrimSpace(content)
	if n := utf8.RuneCountInString(content); !ok || n < 2 || n > 2000 {
		return Comment{}, invalid("content", "content must be a string of 2 to 2000 characters")
	}
	name, _ := str(in["author_name"])
	name = strings.TrimSpace(cmp.Or(name, a.site.Name))
	if utf8.RuneCountInString(name) > 80 {
		return Comment{}, invalid("author_name", "author_name is at most 80 characters")
	}
	var out Comment
	err := db.Transaction(ctx, func(ctx context.Context) error {
		post, err := rowOf(ctx, "posts", strings.TrimSpace(entryID))
		if err != nil {
			return err
		}
		if post == nil {
			return invalid("entry_id", "entry_id must be the id of a post")
		}
		now, id := admin.Now(), admin.NewID()
		if err := db.Table("comments").Insert(ctx, db.Values{"id": id, "post_id": text(post, "id"), "author_name": name, "author_email": nil,
			"body": content, "status": "approved", "created_at": now, "updated_at": now, "version": 1}); err != nil {
			return err
		}
		all, err := a.commentsOf(ctx, true, "", id, "")
		if err != nil || len(all) == 0 {
			return cmp.Or(err, ErrNotFound)
		}
		out = all[0]
		return a.revise(ctx, "comment", id, "comment", out.Version, out, who, "created")
	})
	return out, err
}
