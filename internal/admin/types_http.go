package admin

import (
	"app/internal/text"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

// TypeInput is the content type form.
type TypeInput struct {
	Name        string     `json:"name"`
	Slug        string     `json:"slug"`
	Description string     `json:"description"`
	Icon        string     `json:"icon"`
	Fields      []FieldRow `json:"fields"`
}

// FieldRow is one row of the field builder.
type FieldRow struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
	Options  string `json:"options"`
	Relation string `json:"relation"`
	Help     string `json:"help"`
}

// Rules validates the content type form.
func (f *TypeInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Slug, rule.Required, rule.Max(64), rule.Regex(`^[a-z0-9]+(-[a-z0-9]+)*$`)),
		rule.Field(&f.Description, rule.Max(500)),
		rule.Field(&f.Icon, rule.Max(40)),
	)
}

var reservedFieldNames = []string{"id", "type_id", "created_at", "updated_at"}

// BuildFields turns builder rows into fields; empty rows are skipped.
func BuildFields(rows []FieldRow) ([]Field, Errors) {
	errs := Errors{}
	var fields []Field
	for i, row := range rows {
		name := strings.TrimSpace(row.Name)
		if name == "" {
			continue
		}
		key := fmt.Sprintf("fields.%d.", i)
		if !IsIdentifier(name) || slices.Contains(reservedFieldNames, name) {
			errs[key+"name"] = text.T("admin.field_name_rule")
			continue
		}
		if slices.ContainsFunc(fields, func(f Field) bool { return f.Name == name }) {
			errs[key+"name"] = text.T("admin.field_name_unique")
			continue
		}
		kind, ok := ParseFieldType(row.Type)
		if !ok {
			errs[key+"type"] = text.T("admin.field_type_required")
			continue
		}
		f := NewField(name, kind)
		if l := strings.TrimSpace(row.Label); l != "" {
			f.Label = l
		}
		f.Required = row.Required
		f.Help = strings.TrimSpace(row.Help)
		switch kind {
		case Select:
			f.Options = ParseOptions(row.Options)
			if len(f.Options) == 0 {
				errs[key+"options"] = "A select needs options, like draft:Draft, published:Published."
			}
		case Relation, RelationMany:
			f.Relation = ParseRelation(row.Relation)
			if f.Relation == nil {
				errs[key+"relation"] = "A relation needs a target like companies.name or type:authors.title."
			}
		case Slug:
			for _, other := range fields {
				if other.Kind == Text {
					f.Source = other.Name
					break
				}
			}
			f.Unique = true
		}
		fields = append(fields, f)
	}
	if len(fields) == 0 {
		errs["fields"] = text.T("admin.fields_required")
	}
	if len(errs) > 0 {
		return nil, errs
	}
	return fields, nil
}

// TypeView is the content type in the form.
type TypeView struct {
	ID          string
	Name        string
	Slug        string
	Description string
	Icon        string
	Fields      []FieldRow
}

// TypeSummary is one row of the content type list.
type TypeSummary struct {
	ID          string
	Name        string
	Slug        string
	Description string
	Icon        string
	Fields      int
	Records     int
	EditURL     string
	RecordsURL  string
}

// TypesPage is the data of admin.types.index.
type TypesPage struct {
	Shell
	Types []TypeSummary
}

// TypeFormPage is the data of admin.types.form.
type TypeFormPage struct {
	Shell
	Type       TypeView
	Action     string
	Editing    bool
	DeleteURL  string
	FieldTypes []Choice
}

func (h *Handlers) authorizeTypes(r *web.Request) *web.Response {
	if !h.Panel.ContentTypes {
		return web.Abort(http.StatusNotFound)
	}
	if err := auth.Authorize[models.AdminUser](r, ManageContentTypes); err != nil {
		return web.Fail(err)
	}
	return nil
}

func (h *Handlers) typesIndex(r *web.Request) *web.Response {
	if fail := h.authorizeTypes(r); fail != nil {
		return fail
	}
	types, err := AllContentTypes(r)
	if err != nil {
		return web.Fail(err)
	}
	var out []TypeSummary
	for _, ct := range types {
		n, err := Source{TypeID: ct.ID}.Count(r)
		if err != nil {
			return web.Fail(err)
		}
		out = append(out, TypeSummary{ID: ct.ID, Name: ct.Name, Slug: ct.Slug, Description: ct.Description, Icon: ct.Icon, Fields: len(ct.Fields), Records: n,
			EditURL: h.Panel.Path + "/types/" + ct.ID + "/edit", RecordsURL: h.Panel.Path + "/r/" + ct.Slug})
	}
	sh, err := h.shell(r, "types", text.T("admin.content_types"))
	if err != nil {
		return web.Fail(err)
	}
	return web.View("admin.types.index", TypesPage{Shell: sh, Types: out})
}

func fieldTypeChoices() []Choice {
	out := make([]Choice, 0, len(FieldTypes))
	for _, t := range FieldTypes {
		out = append(out, Choice{Value: string(t), Label: strings.ReplaceAll(string(t), "_", " ")})
	}
	return out
}

func (h *Handlers) typesForm(r *web.Request, ct *ContentType) *web.Response {
	title := text.T("admin.new_content_type")
	page := TypeFormPage{Action: h.Panel.Path + "/types", FieldTypes: fieldTypeChoices()}
	if ct != nil {
		title = ct.Name
		page.Editing = true
		page.Action = h.Panel.Path + "/types/" + ct.ID
		page.DeleteURL = page.Action + "/delete"
		page.Type = TypeView{ID: ct.ID, Name: ct.Name, Slug: ct.Slug, Description: ct.Description, Icon: ct.Icon}
		for _, f := range ct.Fields {
			page.Type.Fields = append(page.Type.Fields, FieldRow{Name: f.Name, Label: f.Label, Type: string(f.Kind), Required: f.Required,
				Options: OptionsText(f.Options), Relation: RelationText(f.Relation), Help: f.Help})
		}
	} else {
		page.Type = TypeView{Icon: "database", Fields: []FieldRow{
			{Name: "title", Label: text.T("admin.title"), Type: "text", Required: true},
			{Name: "slug", Label: text.T("admin.slug"), Type: "slug"},
			{Name: "body", Label: text.T("admin.body"), Type: "markdown"},
		}}
	}
	sh, err := h.shell(r, "types", title)
	if err != nil {
		return web.Fail(err)
	}
	page.Shell = sh
	return web.View("admin.types.form", page)
}

func (h *Handlers) typesCreate(r *web.Request) *web.Response {
	if fail := h.authorizeTypes(r); fail != nil {
		return fail
	}
	return h.typesForm(r, nil)
}

func (h *Handlers) typesEdit(r *web.Request) *web.Response {
	if fail := h.authorizeTypes(r); fail != nil {
		return fail
	}
	ct, err := FindContentType(r, r.PathValue("id"))
	if err != nil {
		return web.Fail(err)
	}
	if ct == nil {
		return web.Abort(http.StatusNotFound)
	}
	return h.typesForm(r, ct)
}

var reservedSlugs = []string{"types", "media", "login", "logout"}

func (h *Handlers) saveType(r *web.Request, id string) (string, *web.Response) {
	in, err := r.Validate[TypeInput]()
	if err != nil {
		return "", web.Fail(err)
	}
	fields, errs := BuildFields(in.Fields)
	if errs != nil {
		return "", ErrorsResponse(nil, errs)
	}
	if _, ok := h.Panel.Find(in.Slug); ok || slices.Contains(reservedSlugs, in.Slug) {
		return "", web.Invalid("slug", text.T("admin.slug_reserved"))
	}
	taken := db.Table("content_types").WhereEq("slug", in.Slug)
	if id != "" {
		taken = taken.WhereNe("id", id)
	}
	exists, err := taken.Exists(r)
	if err != nil {
		return "", web.Fail(err)
	}
	if exists {
		return "", web.Invalid("slug", text.T("admin.slug_taken"))
	}
	raw, _ := json.Marshal(fields)
	now := Now()
	icon := strings.TrimSpace(in.Icon)
	if icon == "" {
		icon = "database"
	}
	v := db.Values{"name": in.Name, "slug": in.Slug, "description": in.Description, "icon": icon, "fields_json": string(raw), "updated_at": now}
	if id != "" {
		_, err := db.Table("content_types").WhereEq("id", id).Update(r, v)
		if err != nil {
			return "", web.Fail(err)
		}
		return id, nil
	}
	id = NewID()
	v["id"], v["created_at"] = id, now
	if err := db.Table("content_types").Insert(r, v); err != nil {
		return "", web.Fail(err)
	}
	return id, nil
}

func (h *Handlers) typesStore(r *web.Request) *web.Response {
	if fail := h.authorizeTypes(r); fail != nil {
		return fail
	}
	id, fail := h.saveType(r, "")
	if fail != nil {
		return fail
	}
	return web.Redirect(h.Panel.Path+"/types/"+id+"/edit").With("status", text.T("admin.type_created"))
}

func (h *Handlers) typesUpdate(r *web.Request) *web.Response {
	if fail := h.authorizeTypes(r); fail != nil {
		return fail
	}
	id := r.PathValue("id")
	ct, err := FindContentType(r, id)
	if err != nil {
		return web.Fail(err)
	}
	if ct == nil {
		return web.Abort(http.StatusNotFound)
	}
	if _, fail := h.saveType(r, id); fail != nil {
		return fail
	}
	return web.Redirect(h.Panel.Path+"/types/"+id+"/edit").With("status", text.T("admin.type_saved"))
}

func (h *Handlers) typesDestroy(r *web.Request) *web.Response {
	if fail := h.authorizeTypes(r); fail != nil {
		return fail
	}
	id := r.PathValue("id")
	err := db.Transaction(r, func(ctx context.Context) error {
		if _, err := db.Table("content_records").WhereEq("type_id", id).Delete(ctx); err != nil {
			return err
		}
		_, err := db.Table("content_types").WhereEq("id", id).Delete(ctx)
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(h.Panel.Path+"/types").With("status", text.T("admin.type_deleted"))
}
