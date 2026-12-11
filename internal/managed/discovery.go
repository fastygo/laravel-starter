package managed

import (
	"context"
	"encoding/json"
	"slices"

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
	for _, src := range a.sources() {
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

// openapi is GET /openapi.json: the contract's OpenAPI 3.1 document of these routes
// (ui8kit/contract openapi.json, vendored in internal/managed/contract), with servers = /api/v1
// and without the order routes, which only a commerce site serves.
func (a *api) openapi(r *web.Request) *web.Response { return web.JSON(contractOpenAPI()) }

// mcpTools is GET /mcp-tools.json: the MCP tools POST /mcp serves (ui8kit/contract
// mcp-tools.json, only the tools this site implements, without the proposed part).
func (a *api) mcpTools(r *web.Request) *web.Response { return web.JSON(contractMCPTools()) }
