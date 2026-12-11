package managed

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/admin"
)

// Manifest is manifest.schema.json: the record types the adapter serves.
type Manifest struct {
	Name      string     `json:"name"`
	Version   string     `json:"version"`
	Resources []Resource `json:"resources"`
}

type Resource struct {
	Record     RecordType `json:"record"`
	Taxonomies []string   `json:"taxonomies,omitempty"`
}

type RecordType struct {
	ID            string   `json:"id"`
	Label         string   `json:"label"`
	Description   string   `json:"description,omitempty"`
	SchemaVersion string   `json:"schema_version"`
	OwnerModule   string   `json:"owner_module"`
	Scope         string   `json:"scope"`
	Fields        []Field  `json:"fields"`
	Capabilities  []string `json:"capabilities"`
	Visibility    string   `json:"visibility"`
}

type Field struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required bool   `json:"required,omitempty"`
	// Namespace "metadata": a writable metadata key ({key: {value}} on an entry).
	Namespace string        `json:"namespace,omitempty"`
	Options   []FieldOption `json:"options,omitempty"`
	Rules     []FieldRule   `json:"rules,omitempty"`
	UIHint    string        `json:"ui_hint,omitempty"`
}

// FieldOption is one choice of a select field; FieldRule a Codex rule (fastygo.codex/*).
type FieldOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type FieldRule struct {
	Name string `json:"name"`
}

// codexField is a manifest field of a Codex field type for a panel field type
// (CONTENT_FIELD_MANIFEST_V1 of ui8kit/contract, x-manifest-projection of
// content-type.schema.json): the panel type survives as a Codex rule (fastygo.codex/*) or a
// ui_hint. The value types of the built-in kinds' metadata take the same way: integer (rule
// fastygo.codex/integer), media (hint image), href (hint href: a path on this site or an http(s)
// URL) and id (a relation). An unknown type is text. The Rust twin is `codex_field` in
// crates/managed/src/adapter.rs.
func codexField(id, label, panelType string) Field {
	typ, rule, hint := "text", "", ""
	switch panelType {
	case "string":
		typ = "string"
	case "email", "date", "image", "file", "slug", "color", "href":
		typ, hint = "string", panelType
	case "media":
		typ, hint = "string", "image"
	case "url":
		typ, rule = "string", "fastygo.codex/uri"
	case "textarea", "markdown", "number", "select", "boolean", "datetime", "json", "relation":
		typ = panelType
	case "integer":
		typ, rule = "number", "fastygo.codex/integer"
	case "money":
		typ, rule = "number", "fastygo.codex/money"
	case "id":
		typ = "relation"
	case "relation_many":
		typ, hint = "relation", "many"
	}
	f := Field{ID: id, Label: label, Type: typ, UIHint: hint}
	if rule != "" {
		f.Rules = []FieldRule{{Name: rule}}
	}
	return f
}

var entryFields = []Field{
	{ID: "title", Label: "Title", Type: "text", Required: true},
	{ID: "slug", Label: "Slug", Type: "string", Required: true},
	{ID: "content", Label: "Content", Type: "markdown"},
	{ID: "excerpt", Label: "Excerpt", Type: "textarea"},
}

// kindMetadata are the metadata keys each built-in kind stores (metaColumns), listed in the
// manifest as fields with namespace "metadata"; their value types (string, boolean, integer,
// date, media, href, id) become Codex field types through codexField.
var kindMetadata = map[string][]Field{
	"post": {{ID: "author", Label: "Author", Type: "string"}, {ID: "cover_image", Label: "Cover image", Type: "media"}},
	"page": {{ID: "show_in_nav", Label: "Show in navigation", Type: "boolean"}},
	"service": {
		{ID: "icon", Label: "Icon", Type: "string"}, {ID: "price_from_cents", Label: "Price from (cents)", Type: "integer"},
		{ID: "stage", Label: "Stage", Type: "string"},
		{ID: "action_label", Label: "Action label", Type: "string"}, {ID: "action_href", Label: "Action link", Type: "href"},
		{ID: "secondary_action_label", Label: "Secondary action label", Type: "string"},
		{ID: "secondary_action_href", Label: "Secondary action link", Type: "href"},
	},
	"case": {
		{ID: "client", Label: "Client", Type: "string"}, {ID: "cover_image", Label: "Cover image", Type: "media"},
		{ID: "service_id", Label: "Service", Type: "id"}, {ID: "completed_on", Label: "Completed on", Type: "date"},
	},
}

var kindLabels = map[string]string{"page": "Pages", "post": "Posts", "service": "Services", "case": "Cases"}

func recordType(id, label string, fields []Field) RecordType {
	return RecordType{ID: id, Label: label, SchemaVersion: CodexVersion, OwnerModule: "fastygo-laravel-starter", Scope: "global",
		Fields: fields, Capabilities: []string{"read", "write"}, Visibility: public}
}

func (a *api) manifestOf(ctx context.Context) (Manifest, error) {
	m := Manifest{Name: a.site.Name, Version: a.site.Version, Resources: []Resource{}}
	for _, src := range sources {
		if !hasTable(ctx, src.table) {
			continue
		}
		res := Resource{Record: recordType(src.kind, kindLabels[src.kind], entryFields)}
		for _, meta := range kindMetadata[src.kind] {
			f := codexField(meta.ID, meta.Label, meta.Type)
			f.Namespace = "metadata"
			res.Record.Fields = append(slices.Clone(res.Record.Fields), f)
		}
		if src.kind == "post" {
			res.Taxonomies = []string{"category", "tag"}
		}
		m.Resources = append(m.Resources, res)
	}
	if hasTable(ctx, "content_types") {
		types, err := admin.Rows(ctx, db.Table("content_types").OrderBy("slug"))
		if err != nil {
			return m, err
		}
		for _, t := range types {
			slug := text(t, "slug")
			if !kindRe.MatchString(slug) || kindLabels[slug] != "" {
				continue
			}
			fields := []Field{{ID: "title", Label: "Title", Type: "text", Required: true}, {ID: "slug", Label: "Slug", Type: "string"}}
			var declared []struct {
				Name     string        `json:"name"`
				Label    string        `json:"label"`
				Type     string        `json:"kind"`
				Required bool          `json:"required"`
				Options  []FieldOption `json:"options"`
			}
			_ = json.Unmarshal([]byte(text(t, "fields_json")), &declared)
			for _, f := range declared {
				if f.Name == "" {
					continue
				}
				label, typ := f.Label, f.Type
				if label == "" {
					label = f.Name
				}
				if typ == "" {
					typ = "text"
				}
				field := codexField("field:"+f.Name, label, typ)
				field.Required = f.Required
				for _, o := range f.Options {
					if o.Label == "" {
						o.Label = o.Value
					}
					field.Options = append(field.Options, o)
				}
				fields = append(fields, field)
			}
			label := text(t, "name")
			if label == "" {
				label = slug
			}
			m.Resources = append(m.Resources, Resource{Record: recordType(slug, label, fields)})
		}
	}
	return m, nil
}

func (a *api) manifest(r *web.Request) *web.Response {
	m, err := a.manifestOf(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(m)
}

// openapi is the self-description of the read-only surface; the record schemas are the contract's.
func (a *api) openapi(r *web.Request) *web.Response {
	schemaRef := func(name string) map[string]any {
		return map[string]any{"$ref": "https://schema.buildy.tw/" + name + ".schema.json"}
	}
	list := func(name string) map[string]any {
		return map[string]any{"type": "object", "required": []string{"data", "page", "per_page", "total"}, "properties": map[string]any{
			"data": map[string]any{"type": "array", "items": schemaRef(name)}, "page": map[string]any{"type": "integer"},
			"per_page": map[string]any{"type": "integer"}, "total": map[string]any{"type": "integer"}}}
	}
	wrap := func(name string) map[string]any {
		return map[string]any{"type": "object", "required": []string{"data"}, "properties": map[string]any{
			"data": map[string]any{"type": "array", "items": schemaRef(name)}}}
	}
	get := func(summary string, body map[string]any, params ...string) map[string]any {
		ps := []map[string]any{}
		for _, p := range params {
			in := "query"
			if p == "id" || p == "key" {
				in = "path"
			}
			ps = append(ps, map[string]any{"name": p, "in": in, "required": in == "path", "schema": map[string]any{"type": "string"}})
		}
		return map[string]any{"get": map[string]any{"summary": summary, "parameters": ps, "responses": map[string]any{
			"200": map[string]any{"description": "OK", "content": map[string]any{"application/json": map[string]any{"schema": body}}},
			"404": map[string]any{"description": "Not found"}}}}
	}
	paging := []string{"page", "per_page"}
	doc := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{"title": a.site.Name + " content API", "version": a.site.Version,
			"description": "Codex " + CodexVersion + " records of this site. Without a token: published content only. " +
				"With `Authorization: Bearer <token>`: what the token's scopes allow (entries:read sees drafts, comments:read held comments, ...). " +
				"Scopes: " + strings.Join(Scopes, ", ") + "; a :write scope implies the matching :read."},
		"servers":    []map[string]any{{"url": Prefix}},
		"security":   []map[string]any{{}, {"bearer": []string{}}},
		"components": map[string]any{"securitySchemes": map[string]any{"bearer": map[string]any{"type": "http", "scheme": "bearer"}}},
		"paths": map[string]any{
			"/manifest":      get("Record types", schemaRef("manifest")),
			"/entries":       get("Entries (published; every status with entries:read)", list("entry"), append([]string{"kind", "status", "locale", "q"}, paging...)...),
			"/entries/{id}":  get("One published entry", schemaRef("entry"), "id"),
			"/terms":         get("Terms", list("term"), append([]string{"taxonomy", "locale"}, paging...)...),
			"/terms/{id}":    get("One term", schemaRef("term"), "id"),
			"/taxonomies":    get("Taxonomies with their terms", wrap("taxonomy")),
			"/comments":      get("Comments (approved; every status with comments:read)", list("comment"), append([]string{"entry_id", "status", "locale"}, paging...)...),
			"/comments/{id}": get("One approved comment", schemaRef("comment"), "id"),
			"/menus":         get("Menus", wrap("menu")),
			"/menus/{id}":    get("One menu", schemaRef("menu"), "id"),
			"/settings":      get("Site settings", schemaRef("settings")),
			"/dictionary":    get("Dictionary", schemaRef("dictionary"), "locale"),
			"/tokens": map[string]any{
				"get":  map[string]any{"summary": "Tokens (tokens:write; no secrets)", "responses": map[string]any{"200": map[string]any{"description": "OK"}}},
				"post": map[string]any{"summary": "Issue a token (tokens:write): {name, scopes, days}; the secret is answered once", "responses": map[string]any{"201": map[string]any{"description": "Created"}}},
			},
			"/tokens/{id}": map[string]any{"delete": map[string]any{"summary": "Revoke a token at once (tokens:write)", "responses": map[string]any{"204": map[string]any{"description": "Revoked"}}}},
		},
	}
	paths := doc["paths"].(map[string]any)
	op := func(path, method, summary, status string) {
		item, _ := paths[path].(map[string]any)
		if item == nil {
			item = map[string]any{}
			paths[path] = item
		}
		item[method] = map[string]any{"summary": summary, "security": []map[string]any{{"bearer": []string{}}},
			"responses": map[string]any{status: map[string]any{"description": "OK"}, "401": map[string]any{"description": "No or bad token"},
				"403": map[string]any{"description": "Missing scope"}, "409": map[string]any{"description": "Stale version (strict mode only)"},
				"422": map[string]any{"description": "Invalid field"}}}
	}
	lww := " Last write wins; `version` (or If-Match) is checked only in strict mode. Every save writes a revision."
	op("/entries", "post", "Create an entry (entries:write): {kind, title, content, status, terms, metadata, ...}", "201")
	op("/entries/{id}", "put", "Update an entry (entries:write); fields left out stay."+lww, "200")
	op("/entries/{id}", "patch", "Same as PUT", "200")
	op("/entries/{id}", "delete", "Delete an entry (entries:write); the last snapshot stays in revisions", "204")
	op("/terms", "post", "Create a term (terms:write)", "201")
	op("/terms/{id}", "put", "Update a term (terms:write)."+lww, "200")
	op("/terms/{id}", "delete", "Delete a term (terms:write)", "204")
	op("/comments", "post", "Add a comment as the site owner (comments:write): approved at once", "201")
	op("/comments/{id}", "put", "Moderate a comment (comments:write): status, content", "200")
	op("/comments/{id}", "delete", "Delete a comment (comments:write)", "204")
	op("/menus/{id}", "put", "Set the primary menu (menus:write): {items: [{target: {kind: page, id}}]} in order", "200")
	op("/settings", "put", "Update settings (settings:write): description", "200")
	paths["/settings/{key}"] = get("One settings row {key, value, version} (settings:read)", map[string]any{"type": "object"}, "key")
	op("/settings/{key}", "put", "Set one settings row (settings:write): {value}; not title/site_name (SITE_NAME)", "200")
	paths["/content-types"] = get("Runtime content types with their fields (types:read)", map[string]any{"type": "object", "required": []string{"data"}})
	op("/content-types", "post", "Create a content type (types:write): {name, slug, description, icon, fields}", "201")
	paths["/content-types/{id}"] = get("One content type, by id or slug (types:read)", map[string]any{"type": "object"}, "id")
	op("/content-types/{id}", "put", "Change a content type (types:write); only the keys sent", "200")
	op("/content-types/{id}", "delete", "Delete a content type and its records (types:write)", "204")
	op("/revisions/{id}/restore", "post", "Put the entry back to this snapshot (entries:write); re-created with its id when deleted (201)", "200")
	op("/media", "post", "Upload an image (media:write): multipart file+alt or JSON {filename, data (base64), alt}; PNG, JPEG or WebP, at most 5 MB; answers {id, url, mime, size, alt, markdown}", "201")
	paths["/media"].(map[string]any)["get"] = get("Uploaded images, newest first (entries:read)", map[string]any{"type": "object"}, append([]string{"q"}, paging...)...)["get"]
	paths["/revisions"] = get("Revisions, newest first (revisions:read)", list("revision"), append([]string{"entry_id"}, paging...)...)
	paths["/revisions/{id}"] = get("One revision (revisions:read)", schemaRef("revision"), "id")
	op("/media/{id}", "delete", "Delete an image (media:write): the file and its row", "204")
	paths["/graph"] = get("The site graph (graph:read): nodes (route, type, entry, term) and edges (parent, type, menu, category, tag, link); drafts only with entries:read", map[string]any{"type": "object", "required": []string{"nodes", "edges"}})
	return web.JSON(doc)
}
