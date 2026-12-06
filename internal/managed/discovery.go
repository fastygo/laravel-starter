package managed

import (
	"context"
	"encoding/json"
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
}

var entryFields = []Field{
	{ID: "title", Label: "Title", Type: "text", Required: true},
	{ID: "slug", Label: "Slug", Type: "string", Required: true},
	{ID: "content", Label: "Content", Type: "markdown"},
	{ID: "excerpt", Label: "Excerpt", Type: "textarea"},
}

var kindLabels = map[string]string{"page": "Pages", "post": "Posts", "service": "Services", "case": "Cases"}

func recordType(id, label string, fields []Field) RecordType {
	return RecordType{ID: id, Label: label, SchemaVersion: CodexVersion, OwnerModule: "fastygo-laravel-starter", Scope: "global",
		Fields: fields, Capabilities: []string{"read"}, Visibility: public}
}

func (a *api) manifestOf(ctx context.Context) (Manifest, error) {
	m := Manifest{Name: a.site.Name, Version: a.site.Version, Resources: []Resource{}}
	for _, src := range sources {
		if !hasTable(ctx, src.table) {
			continue
		}
		res := Resource{Record: recordType(src.kind, kindLabels[src.kind], entryFields)}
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
			fields := []Field{{ID: "title", Label: "Title", Type: "text"}}
			var declared []struct {
				Name  string `json:"name"`
				Label string `json:"label"`
				Type  string `json:"kind"`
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
				fields = append(fields, Field{ID: "field:" + f.Name, Label: label, Type: typ})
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
			if p == "id" {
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
	return web.JSON(doc)
}
