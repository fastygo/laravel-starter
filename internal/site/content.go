package site

import (
	"app/internal/text"
	_ "embed"
	"encoding/json"
	"html/template"
	"net/http"
	"slices"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/internal/admin"
	"app/internal/ui8kit/blocks"
)

// Routes registers the pages every preset shares: /c/{type} and /ui8kit.
func Routes(route *routing.Router) {
	route.Get("/c/{type}", contentIndex).Name("content.index")
	route.Get("/c/{type}/{id}", contentShow).Name("content.show")
	route.Get("/ui8kit", Showcase).Name("ui8kit")
}

// ContentIndex is the data of content.index.
type ContentIndex struct {
	Type    *admin.ContentType
	Records []Record
}

// ContentField is one shown field of a record.
type ContentField struct {
	Name, Label string
	Kind        admin.FieldType
	Value       any
}

// ContentShow is the data of content.show.
type ContentShow struct {
	Type   *admin.ContentType
	Record Record
	Fields []ContentField
}

func contentType(r *web.Request) (*admin.ContentType, *web.Response) {
	ct, err := admin.FindContentTypeBySlug(r, r.PathValue("type"))
	if err != nil {
		return nil, web.Fail(err)
	}
	if ct == nil {
		return nil, web.Abort(http.StatusNotFound)
	}
	return ct, nil
}

// contentIndex lists the published records of a runtime content type.
func contentIndex(r *web.Request) *web.Response {
	ct, fail := contentType(r)
	if fail != nil {
		return fail
	}
	page, err := admin.Source{TypeID: ct.ID}.List(r, admin.ListQuery{
		Filters: [][2]string{{"status", "published"}}, Sort: "created_at", Desc: true, Page: 1, PerPage: 50,
	})
	if err != nil {
		return web.Fail(err)
	}
	return View(r, "content.index", "/c/"+ct.Slug, ct.Name, ContentIndex{Type: ct, Records: page.Rows})
}

// contentShow shows one published record by id or slug.
func contentShow(r *web.Request) *web.Response {
	ct, fail := contentType(r)
	if fail != nil {
		return fail
	}
	src := admin.Source{TypeID: ct.ID}
	id := r.PathValue("id")
	rec, err := src.Find(r, id)
	if err != nil {
		return web.Fail(err)
	}
	if rec == nil {
		all, err := src.All(r)
		if err != nil {
			return web.Fail(err)
		}
		if i := slices.IndexFunc(all, func(x Record) bool { return Text(x, "slug") == id }); i >= 0 {
			rec = all[i]
		}
	}
	if rec == nil || (rec["status"] != nil && Text(rec, "status") != "published") {
		return web.Abort(http.StatusNotFound)
	}
	var fields []ContentField
	for _, f := range ct.Fields {
		if slices.Contains([]string{"title", "name", "slug", "status"}, f.Name) {
			continue
		}
		fields = append(fields, ContentField{Name: f.Name, Label: f.Label, Kind: f.Kind, Value: rec[f.Name]})
	}
	title := Text(rec, "title")
	return View(r, "content.show", "/c/"+ct.Slug, title, ContentShow{Type: ct, Record: rec, Fields: fields})
}

//go:embed blocks.json
var blocksJSON []byte

type galleryBlock struct {
	Name  string         `json:"name"`
	Props map[string]any `json:"props"`
}

// ShowcaseData is the data of ui8kit: real UI8Kit blocks rendered with their gallery props.
type ShowcaseData struct {
	Blocks []template.HTML
	Names  []string
	Total  int
}

// Showcase renders /ui8kit.
func Showcase(r *web.Request) *web.Response {
	var list []galleryBlock
	if err := json.Unmarshal(blocksJSON, &list); err != nil {
		return web.Fail(err)
	}
	out := make([]template.HTML, 0, len(list))
	var names []string
	for _, b := range list {
		h, err := blocks.Render(b.Name, b.Props)
		if err != nil {
			return web.Fail(err)
		}
		out = append(out, h)
		names = append(names, b.Name)
	}
	return View(r, "ui8kit", "/ui8kit", text.T("site.ui8kit_showcase"), ShowcaseData{Blocks: out, Names: names, Total: len(blocks.Names())})
}
