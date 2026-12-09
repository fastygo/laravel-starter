package managed

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"

	"app/internal/admin"
)

// Runtime content types over the API. /api/v1/content-types lists, reads (types:read), creates,
// changes and deletes (types:write) the types the panel edits in /admin/types; their records are
// entries of kind = the type's slug, written through /api/v1/entries (entries:write) with title,
// slug, status and metadata["field:<name>"], validated by the type's fields as the panel validates
// them. The Rust twin is crates/managed/src/records.rs.

// TypeView is a content type as the API shows it.
type TypeView struct {
	ID          string      `json:"id"`
	Slug        string      `json:"slug"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Icon        string      `json:"icon"`
	Fields      []FieldView `json:"fields"`
	// Records is the number of records.
	Records int `json:"records"`
	// URL is the public list of published records.
	URL       string `json:"url"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// FieldView is one field of a content type.
type FieldView struct {
	Name     string         `json:"name"`
	Label    string         `json:"label"`
	Type     string         `json:"type"`
	Required bool           `json:"required"`
	Options  []admin.Choice `json:"options,omitempty"`
	// Relation is table.column or type:slug.field.
	Relation string `json:"relation,omitempty"`
	Help     string `json:"help,omitempty"`
}

// TypeList is the type list.
type TypeList struct {
	Data []TypeView `json:"data"`
}

// typeSlugOK: lowercase words joined by dashes, starting with a letter (an entry kind).
func typeSlugOK(s string) bool {
	return s != "" && len(s) <= 64 && s[0] >= 'a' && s[0] <= 'z' && admin.Slugify(s) == s
}

func strOf(in map[string]any, key string) (string, bool, *Problem) {
	switch x := in[key].(type) {
	case nil:
		return "", false, nil
	case string:
		return strings.TrimSpace(x), true, nil
	default:
		return "", false, invalid(key, key+" is a string")
	}
}

// optionsText is options as the panel's text: a string "a:A, b:B", a list of strings, or {value, label}.
func optionsText(v any) (string, bool) {
	clean := strings.NewReplacer(",", " ", ":", " ")
	switch x := v.(type) {
	case nil:
		return "", true
	case string:
		return x, true
	case []any:
		parts := make([]string, 0, len(x))
		for _, item := range x {
			switch o := item.(type) {
			case string:
				parts = append(parts, clean.Replace(o))
			case map[string]any:
				value, ok := o["value"].(string)
				if !ok {
					return "", false
				}
				label, ok := o["label"].(string)
				if !ok {
					label = value
				}
				parts = append(parts, clean.Replace(value)+":"+strings.ReplaceAll(label, ",", " "))
			default:
				return "", false
			}
		}
		return strings.Join(parts, ", "), true
	}
	return "", false
}

func fieldRows(v any) ([]admin.FieldRow, *Problem) {
	items, ok := v.([]any)
	if !ok {
		return nil, invalid("fields", "fields is a list of {name, label, type, required, options, relation, help}")
	}
	rows := make([]admin.FieldRow, 0, len(items))
	for i, item := range items {
		o, ok := item.(map[string]any)
		if !ok {
			return nil, invalid(fmt.Sprintf("fields.%d", i), "a field is an object")
		}
		for k := range o {
			if !slices.Contains([]string{"name", "label", "type", "required", "options", "relation", "help"}, k) {
				return nil, invalid(fmt.Sprintf("fields.%d.%s", i, k), "unknown field key "+k)
			}
		}
		s := func(k string) string { v, _ := o[k].(string); return v }
		row := admin.FieldRow{Name: s("name"), Label: s("label"), Type: s("type"), Relation: s("relation"), Help: s("help")}
		row.Required, _ = o["required"].(bool)
		if raw, has := o["options"]; has {
			text, ok := optionsText(raw)
			if !ok {
				return nil, invalid(fmt.Sprintf("fields.%d.options", i), `options is "a:A, b:B", a list of strings or a list of {value, label}`)
			}
			row.Options = text
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// firstError is the first message of a panel validation error as an API problem: a nested key
// (fields.0.type) before a whole-list one (fields), then by name.
func firstError(errs admin.Errors, prefix string) *Problem {
	keys := make([]string, 0, len(errs))
	for k := range errs {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if da, db := strings.Contains(a, "."), strings.Contains(b, "."); da != db {
			if da {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	if len(keys) == 0 {
		return invalid("body", "invalid")
	}
	return invalid(prefix+keys[0], errs[keys[0]])
}

// declared are the names a content type's records store in their document.
func declared(ct *admin.ContentType) map[string]bool {
	out := map[string]bool{}
	for _, f := range ct.Fields {
		out[f.Name] = true
	}
	return out
}

func typeView(ct *admin.ContentType, row admin.Record, records int) TypeView {
	c, u := stamps(row)
	v := TypeView{ID: ct.ID, Slug: ct.Slug, Name: ct.Name, Description: ct.Description, Icon: ct.Icon, Fields: []FieldView{},
		Records: records, URL: "/c/" + ct.Slug, CreatedAt: c, UpdatedAt: u}
	for _, f := range ct.Fields {
		v.Fields = append(v.Fields, FieldView{Name: f.Name, Label: f.Label, Type: string(f.Kind), Required: f.Required,
			Options: f.Options, Relation: admin.RelationText(f.Relation), Help: f.Help})
	}
	return v
}

func viewOf(ctx context.Context, ct *admin.ContentType) (*TypeView, error) {
	row, err := admin.First(ctx, db.Table("content_types").WhereEq("id", ct.ID))
	if err != nil || row == nil {
		return nil, err
	}
	n, err := db.Table("content_records").WhereEq("type_id", ct.ID).Count(ctx)
	if err != nil {
		return nil, err
	}
	v := typeView(ct, row, n)
	return &v, nil
}

// typesOf are every content type, by name.
func (a *api) typesOf(ctx context.Context) (TypeList, error) {
	out := TypeList{Data: []TypeView{}}
	if !hasTable(ctx, "content_types") {
		return out, nil
	}
	all, err := admin.AllContentTypes(ctx)
	if err != nil {
		return out, err
	}
	for i := range all {
		v, err := viewOf(ctx, &all[i])
		if err != nil {
			return out, err
		}
		if v != nil {
			out.Data = append(out.Data, *v)
		}
	}
	return out, nil
}

// contentType is the content type with this id or slug (nil = none).
func (a *api) contentType(ctx context.Context, key string) (*admin.ContentType, error) {
	if !hasTable(ctx, "content_types") {
		return nil, nil
	}
	ct, err := admin.FindContentType(ctx, key)
	if err != nil || ct != nil {
		return ct, err
	}
	return admin.FindContentTypeBySlug(ctx, key)
}

func (a *api) typeOf(ctx context.Context, key string) (TypeView, error) {
	ct, err := a.contentType(ctx, key)
	if err != nil {
		return TypeView{}, err
	}
	if ct == nil {
		return TypeView{}, ErrNotFound
	}
	v, err := viewOf(ctx, ct)
	if err != nil {
		return TypeView{}, err
	}
	if v == nil {
		return TypeView{}, ErrNotFound
	}
	return *v, nil
}

// typeValues validates a type body (current = the type a PUT changes) into what a save writes.
func (a *api) typeValues(ctx context.Context, in map[string]any, current *admin.ContentType) (admin.TypeValues, error) {
	for k := range in {
		if !slices.Contains([]string{"id", "slug", "name", "description", "icon", "fields", "records", "url", "created_at", "updated_at"}, k) {
			return admin.TypeValues{}, invalid(k, "unknown field "+k)
		}
	}
	pick := func(key, old string) (string, *Problem) {
		s, ok, p := strOf(in, key)
		if p != nil {
			return "", p
		}
		if !ok {
			return old, nil
		}
		return s, nil
	}
	var cur admin.ContentType
	if current != nil {
		cur = *current
	}
	name, p := pick("name", cur.Name)
	if p != nil {
		return admin.TypeValues{}, p
	}
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return admin.TypeValues{}, invalid("name", "name is a string of 1 to 120 characters")
	}
	slug, p := pick("slug", cur.Slug)
	if p != nil {
		return admin.TypeValues{}, p
	}
	if !typeSlugOK(slug) {
		return admin.TypeValues{}, invalid("slug", "slug is lowercase ASCII words joined by dashes, starting with a letter (at most 64)")
	}
	if current == nil || current.Slug != slug {
		if slices.Contains(admin.ReservedSlugs, slug) || kindLabels[slug] != "" || hasTable(ctx, slug) || hasTable(ctx, strings.ReplaceAll(slug, "-", "_")) {
			return admin.TypeValues{}, invalid("slug", slug+" is used by the site (a built-in kind, a table or a panel page)")
		}
		taken, err := admin.SlugTaken(ctx, slug, cur.ID)
		if err != nil {
			return admin.TypeValues{}, err
		}
		if taken {
			return admin.TypeValues{}, invalid("slug", "another content type has the slug "+slug)
		}
	}
	description, p := pick("description", cur.Description)
	if p != nil {
		return admin.TypeValues{}, p
	}
	if utf8.RuneCountInString(description) > 500 {
		return admin.TypeValues{}, invalid("description", "description is at most 500 characters")
	}
	icon, p := pick("icon", cur.Icon)
	if p != nil {
		return admin.TypeValues{}, p
	}
	icon = cmp.Or(icon, cur.Icon, "database")
	if utf8.RuneCountInString(icon) > 40 {
		return admin.TypeValues{}, invalid("icon", "icon is at most 40 characters")
	}
	fields := cur.Fields
	if raw, ok := in["fields"]; ok {
		rows, p := fieldRows(raw)
		if p != nil {
			return admin.TypeValues{}, p
		}
		built, errs := admin.BuildFields(rows)
		if errs != nil {
			return admin.TypeValues{}, firstError(errs, "")
		}
		fields = built
	} else if current == nil {
		return admin.TypeValues{}, invalid("fields", "Add at least one field.")
	}
	return admin.TypeValues{Name: name, Slug: slug, Description: description, Icon: icon, Fields: fields}, nil
}

// createType is POST /content-types.
func (a *api) createType(ctx context.Context, _ Actor, in map[string]any) (TypeView, error) {
	if !hasTable(ctx, "content_types") {
		return TypeView{}, invalid("body", "this site has no content types table")
	}
	v, err := a.typeValues(ctx, in, nil)
	if err != nil {
		return TypeView{}, err
	}
	id, err := admin.SaveContentType(ctx, "", v)
	if err != nil {
		return TypeView{}, err
	}
	return a.typeOf(ctx, id)
}

// updateType is PUT /content-types/{id}: the keys sent change, the others stay.
func (a *api) updateType(ctx context.Context, _ Actor, key string, in map[string]any) (TypeView, error) {
	ct, err := a.contentType(ctx, key)
	if err != nil {
		return TypeView{}, err
	}
	if ct == nil {
		return TypeView{}, ErrNotFound
	}
	v, err := a.typeValues(ctx, in, ct)
	if err != nil {
		return TypeView{}, err
	}
	if _, err := admin.SaveContentType(ctx, ct.ID, v); err != nil {
		return TypeView{}, err
	}
	return a.typeOf(ctx, ct.ID)
}

// deleteType is DELETE /content-types/{id}: the type and its records (each record's last snapshot
// stays in the revisions).
func (a *api) deleteType(ctx context.Context, who Actor, key string) error {
	ct, err := a.contentType(ctx, key)
	if err != nil {
		return err
	}
	if ct == nil {
		return ErrNotFound
	}
	names := declared(ct)
	return db.Transaction(ctx, func(ctx context.Context) error {
		rows, err := admin.Rows(ctx, db.Table("content_records").WhereEq("type_id", ct.ID))
		if err != nil {
			return err
		}
		for _, rec := range rows {
			e := a.recordEntry(ct.Slug, names, rec)
			if err := a.revise(ctx, "entry", e.ID, ct.Slug, e.Version+1, e, who, "deleted"); err != nil {
				return err
			}
		}
		if _, err := db.Table("content_records").WhereEq("type_id", ct.ID).Delete(ctx); err != nil {
			return err
		}
		_, err = db.Table("content_types").WhereEq("id", ct.ID).Delete(ctx)
		return err
	})
}

// Records of the runtime types as entries.

// recordEntry is a content_records row as an entry of the runtime kind slug: the declared fields
// of its JSON document become metadata["field:<name>"].
func (a *api) recordEntry(slug string, names map[string]bool, rec admin.Record) Entry {
	c, u := stamps(rec)
	e := Entry{
		ID: text(rec, "id"), Locale: a.site.Locale, Kind: slug, Status: entryStatus(rec), Visibility: public,
		Slug: cmp.Or(text(rec, "slug"), text(rec, "id")), Title: text(rec, "title"), Version: versionOf(rec), CreatedAt: c, UpdatedAt: u,
		Metadata: map[string]Meta{"url": {Value: "/c/" + slug + "/" + cmp.Or(text(rec, "slug"), text(rec, "id"))}},
	}
	var data map[string]any
	_ = json.Unmarshal([]byte(text(rec, "data_json")), &data)
	for k, v := range data {
		if names[k] && strings.TrimSpace(k) != "" && v != nil {
			e.Metadata["field:"+k] = Meta{Value: v}
		}
	}
	return e
}

// runtimeKind is the runtime content type of an entry kind (never a built-in kind; nil = none).
func (a *api) runtimeKind(ctx context.Context, kind string) (*admin.ContentType, error) {
	if kind == "" || kindLabels[kind] != "" || !hasTable(ctx, "content_types") {
		return nil, nil
	}
	return admin.FindContentTypeBySlug(ctx, kind)
}

// recordOf is the type of the record with this id (nil = no such record).
func (a *api) recordOf(ctx context.Context, id string) (*admin.ContentType, error) {
	if !hasTable(ctx, "content_records") {
		return nil, nil
	}
	rec, err := rowOf(ctx, "content_records", id)
	if err != nil || rec == nil {
		return nil, err
	}
	return admin.FindContentType(ctx, text(rec, "type_id"))
}

// recordFields maps an entry body onto a record: the columns (title, slug; "" = not sent) and the
// document, validated by the type's fields. current is the stored record of an update.
func (a *api) recordFields(ct *admin.ContentType, in map[string]any, current admin.Record) (string, string, admin.Record, *Problem) {
	names := declared(ct)
	doc := admin.Record{}
	if current != nil {
		_ = json.Unmarshal([]byte(text(current, "data_json")), &doc)
		if _, ok := doc["status"]; !ok {
			doc["status"] = text(current, "status")
		}
	}
	title, slug := "", ""
	for k, x := range in {
		switch k {
		case "id", "kind", "version", "created_at", "updated_at":
		case "locale":
			if s, _ := x.(string); s != a.site.Locale {
				return "", "", nil, invalid("locale", "this site has one locale: "+a.site.Locale)
			}
		case "visibility":
			if s, _ := x.(string); s != public {
				return "", "", nil, invalid("visibility", "only public entries are supported")
			}
		case "title":
			s, _ := x.(string)
			if s = strings.TrimSpace(s); s == "" {
				return "", "", nil, invalid("title", "title must be a non-empty string")
			}
			if names["title"] {
				doc["title"] = s
			}
			title = s
		case "slug":
			s, _ := x.(string)
			if s == "" || admin.Slugify(s) != s {
				return "", "", nil, invalid("slug", "slug must be lowercase ASCII words joined by dashes")
			}
			if names["slug"] {
				doc["slug"] = s
			}
			slug = s
		case "status":
			s, _ := x.(string)
			if s != "draft" && s != published {
				return "", "", nil, invalid("status", "status must be one of draft, published")
			}
			doc["status"] = s
		case "metadata":
			m, ok := x.(map[string]any)
			if !ok {
				return "", "", nil, invalid("metadata", `metadata is {"field:<name>": {value}}`)
			}
			for mk, mv := range m {
				if mk == "url" {
					continue
				}
				name, ok := strings.CutPrefix(mk, "field:")
				if !ok || !names[name] {
					return "", "", nil, invalid("metadata."+mk, "unknown metadata key "+mk+" (the type's fields are field:<name>)")
				}
				val := mv
				if w, ok := mv.(map[string]any); ok && len(w) == 1 {
					if inner, has := w["value"]; has {
						val = inner
					}
				}
				doc[name] = val
			}
		default:
			return "", "", nil, invalid(k, "a "+ct.Slug+" entry has no "+k)
		}
	}
	checked, errs := admin.Coerce(ct.RecordFields(), doc)
	if len(errs) > 0 {
		return "", "", nil, firstError(errs, "metadata.field:")
	}
	// Without a top-level title, the record keeps the panel's rule: its title or name field.
	if title == "" {
		for _, n := range []string{"title", "name"} {
			if s, ok := checked[n].(string); names[n] && ok && strings.TrimSpace(s) != "" {
				title = strings.TrimSpace(s)
				break
			}
		}
	}
	return title, slug, checked, nil
}

func recordSlugFree(ctx context.Context, typeID, slug, id string) (bool, error) {
	n, err := db.Table("content_records").WhereEq("type_id", typeID).WhereEq("slug", slug).WhereNe("id", id).Count(ctx)
	return n == 0, err
}

func (a *api) recordEntryByID(ctx context.Context, ct *admin.ContentType, id string) (Entry, error) {
	rec, err := rowOf(ctx, "content_records", id)
	if err != nil {
		return Entry{}, err
	}
	if rec == nil {
		return Entry{}, ErrNotFound
	}
	return a.recordEntry(ct.Slug, declared(ct), rec), nil
}

// named reports a non-empty string, also as {value: "..."}.
func named(v any) bool {
	if w, ok := v.(map[string]any); ok {
		v = w["value"]
	}
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != ""
}

// createRecord stores a new record of ct (restoreID/restoreVersion set when a revision is restored).
func (a *api) createRecord(ctx context.Context, who Actor, ct *admin.ContentType, in map[string]any, restoreID string, restoreVersion int, reason string) (Entry, error) {
	meta, _ := in["metadata"].(map[string]any)
	if !named(in["title"]) && !named(meta["field:title"]) && !named(meta["field:name"]) {
		return Entry{}, invalid("title", "title is required")
	}
	title, slug, doc, p := a.recordFields(ct, in, nil)
	if p != nil {
		return Entry{}, p
	}
	if title == "" {
		return Entry{}, invalid("title", "title is required")
	}
	var out Entry
	err := db.Transaction(ctx, func(ctx context.Context) error {
		base := cmp.Or(slug, admin.Slugify(title), "entry")
		free := ""
		for i := 1; i < 1000; i++ {
			attempt := base
			if i > 1 {
				attempt = fmt.Sprintf("%s-%d", base, i)
			}
			ok, err := recordSlugFree(ctx, ct.ID, attempt, "")
			if err != nil {
				return err
			}
			if ok {
				free = attempt
				break
			}
		}
		if free == "" {
			return invalid("slug", "no free slug")
		}
		id, version := restoreID, restoreVersion
		if id == "" {
			id, version = admin.NewID(), 1
		}
		raw, _ := json.Marshal(doc)
		now := admin.Now()
		status, _ := doc["status"].(string)
		if err := db.Table("content_records").Insert(ctx, db.Values{"id": id, "type_id": ct.ID, "title": title, "slug": free,
			"status": cmp.Or(status, "draft"), "data_json": string(raw), "version": version, "created_at": now, "updated_at": now}); err != nil {
			return err
		}
		e, err := a.recordEntryByID(ctx, ct, id)
		if err != nil {
			return err
		}
		out = e
		return a.revise(ctx, "entry", id, ct.Slug, e.Version, e, who, reason)
	})
	return out, err
}

// updateRecord changes the fields in carries on a record; bumps the version, keeps a revision.
func (a *api) updateRecord(ctx context.Context, who Actor, ct *admin.ContentType, id string, in map[string]any, ifMatch int, reason string) (Entry, error) {
	var out Entry
	err := db.Transaction(ctx, func(ctx context.Context) error {
		rec, err := admin.First(ctx, db.Table("content_records").WhereEq("id", id).LockForUpdate())
		if err != nil {
			return err
		}
		if rec == nil {
			return ErrNotFound
		}
		current := a.recordEntry(ct.Slug, declared(ct), rec)
		if k, ok := in["kind"].(string); ok && k != ct.Slug {
			return invalid("kind", "the kind of an entry cannot change")
		}
		if p := a.conflict(current, in, ifMatch); p != nil {
			return p
		}
		title, slug, doc, p := a.recordFields(ct, in, rec)
		if p != nil {
			return p
		}
		raw, _ := json.Marshal(doc)
		status, _ := doc["status"].(string)
		v := db.Values{"status": cmp.Or(status, "draft"), "data_json": string(raw), "version": current.Version + 1, "updated_at": admin.Now()}
		if title != "" {
			v["title"] = title
		}
		if slug != "" {
			ok, err := recordSlugFree(ctx, ct.ID, slug, id)
			if err != nil {
				return err
			}
			if !ok {
				return invalid("slug", "another "+ct.Slug+" entry has the slug "+slug)
			}
			v["slug"] = slug
		}
		if _, err := db.Table("content_records").WhereEq("id", id).Update(ctx, v); err != nil {
			return err
		}
		if out, err = a.recordEntryByID(ctx, ct, id); err != nil {
			return err
		}
		return a.revise(ctx, "entry", id, ct.Slug, out.Version, out, who, reason)
	})
	return out, err
}

// deleteRecord removes a record; its last snapshot stays in the revisions.
func (a *api) deleteRecord(ctx context.Context, who Actor, ct *admin.ContentType, id string, ifMatch int) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		rec, err := admin.First(ctx, db.Table("content_records").WhereEq("id", id).LockForUpdate())
		if err != nil {
			return err
		}
		if rec == nil {
			return ErrNotFound
		}
		current := a.recordEntry(ct.Slug, declared(ct), rec)
		if p := a.conflict(current, map[string]any{}, ifMatch); p != nil {
			return p
		}
		if err := a.revise(ctx, "entry", id, ct.Slug, current.Version+1, current, who, "deleted"); err != nil {
			return err
		}
		_, err = db.Table("content_records").WhereEq("id", id).Delete(ctx)
		return err
	})
}

// nextVersion is the version a restored (re-created) record continues from.
func nextVersion(ctx context.Context, id string) (int, error) {
	rows, err := admin.Rows(ctx, db.Table(revisionsTable).WhereEq("resource", "entry").WhereEq("record_id", id))
	if err != nil {
		return 0, err
	}
	top := 0
	for _, r := range rows {
		top = max(top, versionOf(r))
	}
	return top + 1, nil
}

// gone is the kind of a revision no longer on the site (409).
func gone(kind string) *Problem {
	return &Problem{Status: http.StatusConflict, Code: "conflict", Message: "the kind " + kind + " of this revision is no longer on the site", Field: "kind"}
}
