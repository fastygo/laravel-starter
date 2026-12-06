package managed

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"app/internal/admin"
)

// The contract records (Codex v0.4.0). Optional fields are omitted when the starter has no value.

// Meta is one typed metadata value.
type Meta struct {
	Value any `json:"value"`
}

// TermRef ties an entry to a term.
type TermRef struct {
	Taxonomy string `json:"taxonomy"`
	TermID   string `json:"term_id"`
}

// Entry is entry.schema.json.
type Entry struct {
	ID          string          `json:"id"`
	Locale      string          `json:"locale"`
	Kind        string          `json:"kind"`
	Status      string          `json:"status"`
	Visibility  string          `json:"visibility"`
	Slug        string          `json:"slug"`
	Title       string          `json:"title"`
	Version     int             `json:"version"`
	CreatedAt   string          `json:"created_at"`
	UpdatedAt   string          `json:"updated_at"`
	Content     *string         `json:"content,omitempty"`
	Format      string          `json:"format,omitempty"`
	Excerpt     string          `json:"excerpt,omitempty"`
	Terms       []TermRef       `json:"terms,omitempty"`
	Order       *int64          `json:"order,omitempty"`
	Pinned      *bool           `json:"pinned,omitempty"`
	PublishedAt string          `json:"published_at,omitempty"`
	Metadata    map[string]Meta `json:"metadata,omitempty"`
}

// Term is term.schema.json.
type Term struct {
	ID          string `json:"id"`
	Locale      string `json:"locale"`
	TaxonomyID  string `json:"taxonomy_id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description,omitempty"`
	Version     int    `json:"version"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// TaxonomyDefinition and Taxonomy are taxonomy.schema.json (definition + terms).
type TaxonomyDefinition struct {
	ID              string   `json:"id"`
	Locale          string   `json:"locale"`
	Label           string   `json:"label"`
	Mode            string   `json:"mode"`
	AssignedToKinds []string `json:"assigned_to_kinds"`
	Public          bool     `json:"public"`
	Version         int      `json:"version"`
}

type Taxonomy struct {
	Definition TaxonomyDefinition `json:"definition"`
	Terms      []Term             `json:"terms"`
}

// Comment is comment.schema.json.
type Comment struct {
	ID         string `json:"id"`
	EntryID    string `json:"entry_id"`
	Content    string `json:"content"`
	Status     string `json:"status"`
	Locale     string `json:"locale"`
	AuthorName string `json:"author_name,omitempty"`
	Version    int    `json:"version"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

// MenuTarget, MenuItem and Menu are menu.schema.json.
type MenuTarget struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type MenuItem struct {
	ID     string      `json:"id"`
	Label  string      `json:"label"`
	URL    string      `json:"url"`
	Order  int64       `json:"order"`
	Target *MenuTarget `json:"target,omitempty"`
}

type Menu struct {
	ID       string     `json:"id"`
	Location string     `json:"location"`
	Locale   string     `json:"locale"`
	Items    []MenuItem `json:"items"`
}

// Settings is settings.schema.json (the public part: phase 1 has no tokens).
type Settings struct {
	ID          string `json:"id"`
	Locale      string `json:"locale"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Language    string `json:"language"`
	Version     int    `json:"version"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// Dictionary is dictionary.schema.json (UI strings stay in resources/lang).
type Dictionary struct {
	Locale   string            `json:"locale"`
	Messages map[string]string `json:"messages"`
}

// List is the envelope of every list endpoint.
type List[T any] struct {
	Data    []T `json:"data"`
	Page    int `json:"page"`
	PerPage int `json:"per_page"`
	Total   int `json:"total"`
}

const (
	defaultPerPage = 50
	maxPerPage     = 100
	published      = "published"
	public         = "public"
)

type api struct{ site Site }

// source is one starter table served as entries of one kind.
type source struct {
	table, kind, url string
	// summary is the column that becomes the excerpt ("" = none).
	summary string
	// order sorts the table's rows (portable SQL).
	order func(q *db.Query) *db.Query
}

var sources = []source{
	{table: "pages", kind: "page", url: "/p/", order: func(q *db.Query) *db.Query { return q.OrderBy("position").OrderBy("id") }},
	{table: "posts", kind: "post", url: "/posts/", summary: "excerpt", order: func(q *db.Query) *db.Query {
		return q.OrderByRaw("coalesce(published_at, created_at) desc, id desc")
	}},
	{table: "services", kind: "service", url: "/services/", summary: "summary", order: func(q *db.Query) *db.Query { return q.OrderBy("position").OrderBy("id") }},
	{table: "cases", kind: "case", url: "/cases/", summary: "summary", order: func(q *db.Query) *db.Query { return q.OrderByDesc("created_at").OrderBy("id") }},
}

var kindRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,62}$`)

func hasTable(ctx context.Context, table string) bool {
	ok, err := schema.HasTable(ctx, table)
	return err == nil && ok
}

// stamp turns a stored timestamp into RFC 3339 UTC ("" when it is empty or not a time).
func stamp(v any) string {
	s := strings.TrimSpace(admin.Display(v))
	if s == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

// stamps are created_at and updated_at of rec (updated_at falls back to created_at, both to the epoch).
func stamps(rec admin.Record) (string, string) {
	c := cmp.Or(stamp(rec["created_at"]), "1970-01-01T00:00:00Z")
	return c, cmp.Or(stamp(rec["updated_at"]), c)
}

func text(rec admin.Record, key string) string { return admin.Display(rec[key]) }

// entryOf maps one published row of src.
func (a *api) entryOf(src source, rec admin.Record) Entry {
	c, u := stamps(rec)
	body := text(rec, "body_md")
	e := Entry{
		ID: text(rec, "id"), Locale: a.site.Locale, Kind: src.kind, Status: entryStatus(rec), Visibility: public,
		Slug: cmp.Or(text(rec, "slug"), text(rec, "id")), Title: text(rec, "title"), Version: versionOf(rec),
		CreatedAt: c, UpdatedAt: u, Content: &body, Format: "markdown",
		Metadata: map[string]Meta{"url": {Value: src.url + cmp.Or(text(rec, "slug"), text(rec, "id"))}},
	}
	if src.summary != "" {
		e.Excerpt = text(rec, src.summary)
	}
	if _, ok := rec["position"]; ok {
		n, _ := admin.ToInt(rec["position"])
		e.Order = &n
	}
	switch src.kind {
	case "post":
		if id := text(rec, "category_id"); id != "" {
			e.Terms = append(e.Terms, TermRef{Taxonomy: "category", TermID: id})
		}
		for _, id := range admin.ListOf(rec["tag_ids"]) {
			e.Terms = append(e.Terms, TermRef{Taxonomy: "tag", TermID: id})
		}
		n, _ := admin.ToInt(rec["featured"])
		pinned := n != 0
		e.Pinned = &pinned
		e.PublishedAt = stamp(rec["published_at"])
		if v := text(rec, "author"); v != "" {
			e.Metadata["author"] = Meta{Value: v}
		}
		if v := text(rec, "cover_image"); v != "" {
			e.Metadata["cover_image"] = Meta{Value: v}
		}
	case "page":
		n, _ := admin.ToInt(rec["show_in_nav"])
		e.Metadata["show_in_nav"] = Meta{Value: n != 0}
	case "service":
		if v := text(rec, "icon"); v != "" {
			e.Metadata["icon"] = Meta{Value: v}
		}
		if n, ok := admin.ToInt(rec["price_from_cents"]); ok && rec["price_from_cents"] != nil {
			e.Metadata["price_from_cents"] = Meta{Value: n}
		}
	case "case":
		for _, k := range []string{"client", "cover_image", "service_id", "completed_on"} {
			if v := text(rec, k); v != "" {
				e.Metadata[k] = Meta{Value: v}
			}
		}
	}
	return e
}

// contentEntries maps the published records of the runtime content types (kind = the type's
// slug). Only the fields the type declares are exposed, as the public /c/{type}/{id} page does.
func (a *api) contentEntries(ctx context.Context, f entryFilter) ([]Entry, error) {
	kind, q, id := f.kind, f.q, f.id
	if !hasTable(ctx, "content_records") || !hasTable(ctx, "content_types") {
		return nil, nil
	}
	types, err := admin.Rows(ctx, db.Table("content_types").OrderBy("slug"))
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, t := range types {
		slug := text(t, "slug")
		if !kindRe.MatchString(slug) || (kind != "" && kind != slug) || slices.ContainsFunc(sources, func(s source) bool { return s.kind == slug }) {
			continue
		}
		declared := map[string]bool{}
		var fields []struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal([]byte(text(t, "fields_json")), &fields)
		for _, f := range fields {
			declared[f.Name] = true
		}
		query := f.statuses(db.Table("content_records").WhereEq("type_id", text(t, "id")))
		if id != "" {
			query = query.WhereEq("id", id)
		}
		if q != "" {
			query = query.WhereLike("title", "%"+q+"%", false)
		}
		rows, err := admin.Rows(ctx, query.OrderByDesc("created_at").OrderBy("id"))
		if err != nil {
			return nil, err
		}
		for _, rec := range rows {
			c, u := stamps(rec)
			e := Entry{
				ID: text(rec, "id"), Locale: a.site.Locale, Kind: slug, Status: entryStatus(rec), Visibility: public,
				Slug: cmp.Or(text(rec, "slug"), text(rec, "id")), Title: text(rec, "title"), Version: versionOf(rec), CreatedAt: c, UpdatedAt: u,
				Metadata: map[string]Meta{"url": {Value: "/c/" + slug + "/" + cmp.Or(text(rec, "slug"), text(rec, "id"))}},
			}
			var data map[string]any
			_ = json.Unmarshal([]byte(text(rec, "data_json")), &data)
			for k, v := range data {
				if declared[k] && strings.TrimSpace(k) != "" && v != nil {
					e.Metadata["field:"+k] = Meta{Value: v}
				}
			}
			out = append(out, e)
		}
	}
	return out, nil
}

// entryFilter selects entries: kind, q (title), id, and the statuses a reader may see.
type entryFilter struct {
	kind, q, id string
	// drafts: the reader has entries:read (every status); else published only.
	drafts bool
	// status narrows to one contract status ("" = every status the reader may see).
	status string
}

// statuses narrows q to what the filter may see.
func (f entryFilter) statuses(q *db.Query) *db.Query {
	if !f.drafts {
		return q.WhereEq("status", published)
	}
	if f.status != "" {
		return q.WhereEq("status", f.status)
	}
	return q
}

// entryStatus is the contract status of a row (a starter status the contract does not know reads as draft).
func entryStatus(rec admin.Record) string {
	switch s := text(rec, "status"); s {
	case "draft", "pending", "scheduled", "published", "archived", "trashed":
		return s
	default:
		return "draft"
	}
}

// versionOf is the row's version column (1 before the add-on migration added it).
func versionOf(rec admin.Record) int {
	if n, ok := admin.ToInt(rec["version"]); ok && n > 0 {
		return int(n)
	}
	return 1
}

// entriesOf are the entries of every kind (or of f.kind) the filter selects. Sites are small; the
// merged list is paged in memory.
func (a *api) entriesOf(ctx context.Context, f entryFilter) ([]Entry, error) {
	var out []Entry
	for _, src := range sources {
		if f.kind != "" && f.kind != src.kind {
			continue
		}
		if !hasTable(ctx, src.table) {
			continue
		}
		query := f.statuses(db.Table(src.table))
		if f.id != "" {
			query = query.WhereEq("id", f.id)
		}
		if f.q != "" {
			query = query.WhereLike("title", "%"+f.q+"%", false)
		}
		rows, err := admin.Rows(ctx, src.order(query))
		if err != nil {
			return nil, err
		}
		for _, rec := range rows {
			out = append(out, a.entryOf(src, rec))
		}
	}
	more, err := a.contentEntries(ctx, f)
	if err != nil {
		return nil, err
	}
	return append(out, more...), nil
}

// paging reads page and per_page (defaults 1 and 50, per_page at most 100).
func paging(r *web.Request) (int, int) {
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		page = 1
	}
	per, err := strconv.Atoi(r.URL.Query().Get("per_page"))
	if err != nil || per < 1 {
		per = defaultPerPage
	}
	return page, min(per, maxPerPage)
}

func pageOf[T any](r *web.Request, all []T) List[T] {
	page, per := paging(r)
	start := min((page-1)*per, len(all))
	end := min(start+per, len(all))
	data := all[start:end]
	if data == nil {
		data = []T{}
	}
	return List[T]{Data: data, Page: page, PerPage: per, Total: len(all)}
}

// otherLocale reports a locale filter for another locale than the site's (nothing matches).
func (a *api) otherLocale(r *web.Request) bool {
	l := r.URL.Query().Get("locale")
	return l != "" && l != a.site.Locale
}

func notFound() *web.Response { return web.Abort(http.StatusNotFound) }

func (a *api) entries(r *web.Request) *web.Response {
	tok := tokenFrom(r)
	qs := r.URL.Query()
	f := entryFilter{kind: strings.TrimSpace(qs.Get("kind")), q: strings.TrimSpace(qs.Get("q")), drafts: tok.Can("entries:read"), status: qs.Get("status")}
	if a.otherLocale(r) || (qs.Get("visibility") != "" && qs.Get("visibility") != public) || (!f.drafts && f.status != "" && f.status != published) {
		return web.JSON(pageOf(r, []Entry{}))
	}
	all, err := a.entriesOf(r, f)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(pageOf(r, all))
}

func (a *api) entry(r *web.Request) *web.Response {
	tok := tokenFrom(r)
	all, err := a.entriesOf(r, entryFilter{id: r.PathValue("id"), drafts: tok.Can("entries:read")})
	if err != nil {
		return web.Fail(err)
	}
	if len(all) == 0 {
		return notFound()
	}
	return web.JSON(all[0])
}

// taxonomies of the starter: categories and tags of the blog (flat).
var taxonomyTables = []struct{ id, table, label string }{
	{"category", "categories", "Categories"},
	{"tag", "tags", "Tags"},
}

func (a *api) termsOf(ctx context.Context, taxonomy, id string) ([]Term, error) {
	var out []Term
	for _, tx := range taxonomyTables {
		if (taxonomy != "" && taxonomy != tx.id) || !hasTable(ctx, tx.table) {
			continue
		}
		q := db.Table(tx.table).OrderBy("name").OrderBy("id")
		if id != "" {
			q = q.WhereEq("id", id)
		}
		rows, err := admin.Rows(ctx, q)
		if err != nil {
			return nil, err
		}
		for _, rec := range rows {
			c, u := stamps(rec)
			out = append(out, Term{ID: text(rec, "id"), Locale: a.site.Locale, TaxonomyID: tx.id, Name: text(rec, "name"),
				Slug: text(rec, "slug"), Description: text(rec, "description"), Version: versionOf(rec), CreatedAt: c, UpdatedAt: u})
		}
	}
	return out, nil
}

func (a *api) terms(r *web.Request) *web.Response {
	if l := r.URL.Query().Get("locale"); l != "" && l != a.site.Locale {
		return web.JSON(pageOf(r, []Term{}))
	}
	all, err := a.termsOf(r, strings.TrimSpace(r.URL.Query().Get("taxonomy")), "")
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(pageOf(r, all))
}

func (a *api) term(r *web.Request) *web.Response {
	all, err := a.termsOf(r, "", r.PathValue("id"))
	if err != nil {
		return web.Fail(err)
	}
	if len(all) == 0 {
		return notFound()
	}
	return web.JSON(all[0])
}

func (a *api) taxonomies(r *web.Request) *web.Response {
	out := []Taxonomy{}
	for _, tx := range taxonomyTables {
		if !hasTable(r, tx.table) {
			continue
		}
		terms, err := a.termsOf(r, tx.id, "")
		if err != nil {
			return web.Fail(err)
		}
		if terms == nil {
			terms = []Term{}
		}
		out = append(out, Taxonomy{Definition: TaxonomyDefinition{ID: tx.id, Locale: a.site.Locale, Label: tx.label, Mode: "flat",
			AssignedToKinds: []string{"post"}, Public: true, Version: 1}, Terms: terms})
	}
	return web.JSON(map[string]any{"data": out})
}

// commentStatus maps a starter comment status to the contract (pending is hold) and back.
func commentStatus(starter string) string {
	switch starter {
	case "pending":
		return "hold"
	case "approved", "spam", "trash":
		return starter
	default:
		return "hold"
	}
}

func starterCommentStatus(contract string) string {
	if contract == "hold" {
		return "pending"
	}
	return contract
}

// commentsOf are the comments the reader may see: without comments:read, the approved comments
// of published posts; with it, every comment (status narrows to one contract status).
func (a *api) commentsOf(ctx context.Context, all bool, entryID, id, status string) ([]Comment, error) {
	if !hasTable(ctx, "comments") || !hasTable(ctx, "posts") {
		return nil, nil
	}
	q := db.Table("comments").OrderBy("created_at").OrderBy("id")
	switch {
	case !all:
		if status != "" && status != "approved" {
			return nil, nil
		}
		q = q.WhereEq("status", "approved").WhereIn("post_id", db.Table("posts").Select("id").WhereEq("status", published))
	case status != "":
		q = q.WhereEq("status", starterCommentStatus(status))
	}
	if entryID != "" {
		q = q.WhereEq("post_id", entryID)
	}
	if id != "" {
		q = q.WhereEq("id", id)
	}
	rows, err := admin.Rows(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]Comment, 0, len(rows))
	for _, rec := range rows {
		c, u := stamps(rec)
		out = append(out, Comment{ID: text(rec, "id"), EntryID: text(rec, "post_id"), Content: text(rec, "body"), Status: commentStatus(text(rec, "status")),
			Locale: a.site.Locale, AuthorName: text(rec, "author_name"), Version: versionOf(rec), CreatedAt: c, UpdatedAt: u})
	}
	return out, nil
}

func (a *api) comments(r *web.Request) *web.Response {
	tok := tokenFrom(r)
	qs := r.URL.Query()
	if a.otherLocale(r) {
		return web.JSON(pageOf(r, []Comment{}))
	}
	all, err := a.commentsOf(r, tok.Can("comments:read"), strings.TrimSpace(qs.Get("entry_id")), "", qs.Get("status"))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(pageOf(r, all))
}

func (a *api) comment(r *web.Request) *web.Response {
	tok := tokenFrom(r)
	all, err := a.commentsOf(r, tok.Can("comments:read"), "", r.PathValue("id"), "")
	if err != nil {
		return web.Fail(err)
	}
	if len(all) == 0 {
		return notFound()
	}
	return web.JSON(all[0])
}

// primaryMenu is the published pages with show_in_nav, by position.
func (a *api) primaryMenu(ctx context.Context) (Menu, error) {
	m := Menu{ID: "primary", Location: "primary", Locale: a.site.Locale, Items: []MenuItem{}}
	if !hasTable(ctx, "pages") {
		return m, nil
	}
	rows, err := admin.Rows(ctx, db.Table("pages").WhereEq("status", published).WhereEq("show_in_nav", 1).OrderBy("position").OrderBy("id"))
	if err != nil {
		return m, err
	}
	for i, rec := range rows {
		id := text(rec, "id")
		label := strings.TrimSpace(text(rec, "title"))
		if label == "" {
			label = text(rec, "slug")
		}
		m.Items = append(m.Items, MenuItem{ID: id, Label: label, URL: "/p/" + text(rec, "slug"), Order: int64(i), Target: &MenuTarget{Kind: "page", ID: id}})
	}
	return m, nil
}

func (a *api) menus(r *web.Request) *web.Response {
	m, err := a.primaryMenu(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"data": []Menu{m}})
}

func (a *api) menu(r *web.Request) *web.Response {
	if r.PathValue("id") != "primary" {
		return notFound()
	}
	m, err := a.primaryMenu(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(m)
}

// settings is the site record: the title (SITE_NAME or the preset's name), the language and the
// description setting when there is one. The other settings rows are not public in phase 1.
func (a *api) settings(r *web.Request) *web.Response {
	s := Settings{ID: "site", Locale: a.site.Locale, Title: a.site.Name, Language: a.site.Locale, Version: 1}
	var rows []admin.Record
	if hasTable(r, "settings") {
		var err error
		if rows, err = admin.Rows(r, db.Table("settings").OrderBy("created_at").OrderBy("id")); err != nil {
			return web.Fail(err)
		}
	}
	for _, rec := range rows {
		switch text(rec, "name") {
		case "description", "site_description", "tagline":
			if s.Description == "" {
				s.Description = text(rec, "value")
			}
		}
		c, u := stamps(rec)
		if s.CreatedAt == "" || c < s.CreatedAt {
			s.CreatedAt = c
		}
		if u > s.UpdatedAt {
			s.UpdatedAt = u
		}
	}
	if s.CreatedAt == "" && hasTable(r, "admin_users") {
		if first, err := admin.First(r, db.Table("admin_users").OrderBy("created_at")); err == nil && first != nil {
			s.CreatedAt, s.UpdatedAt = stamps(first)
		}
	}
	s.CreatedAt = cmp.Or(s.CreatedAt, "1970-01-01T00:00:00Z")
	s.UpdatedAt = cmp.Or(s.UpdatedAt, s.CreatedAt)
	return web.JSON(s)
}

func (a *api) dictionary(r *web.Request) *web.Response {
	if l := r.URL.Query().Get("locale"); l != "" && l != a.site.Locale {
		return notFound()
	}
	return web.JSON(Dictionary{Locale: a.site.Locale, Messages: map[string]string{}})
}
