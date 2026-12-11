package managed

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/web"

	"app/internal/admin"
	uitext "app/internal/text"
)

// The read operations, shared by the REST routes and the MCP tools (the same records either way).

// ErrNotFound is a record the reader cannot see (or that does not exist): 404 / a tool error.
var ErrNotFound = errors.New("not found")

// Query is a list request: filters and paging (page from 1, per_page at most 100).
type Query struct {
	Kind       string `json:"kind,omitempty"`
	Status     string `json:"status,omitempty"`
	Locale     string `json:"locale,omitempty"`
	Visibility string `json:"visibility,omitempty"`
	Q          string `json:"q,omitempty"`
	Taxonomy   string `json:"taxonomy,omitempty"`
	EntryID    string `json:"entry_id,omitempty"`
	Role       string `json:"role,omitempty"`
	// CustomerEmail filters orders (commerce builds).
	CustomerEmail string `json:"customer_email,omitempty"`
	Page          int    `json:"page,omitempty"`
	PerPage       int    `json:"per_page,omitempty"`
}

// queryOf reads a Query from the URL.
func queryOf(r *web.Request) Query {
	qs := r.URL.Query()
	page, _ := strconv.Atoi(qs.Get("page"))
	per, _ := strconv.Atoi(qs.Get("per_page"))
	return Query{Kind: strings.TrimSpace(qs.Get("kind")), Status: qs.Get("status"), Locale: qs.Get("locale"), Visibility: qs.Get("visibility"),
		Q: strings.TrimSpace(qs.Get("q")), Taxonomy: strings.TrimSpace(qs.Get("taxonomy")), EntryID: strings.TrimSpace(qs.Get("entry_id")), Role: strings.TrimSpace(qs.Get("role")),
		CustomerEmail: strings.TrimSpace(qs.Get("customer_email")), Page: page, PerPage: per}
}

func pageOf[T any](q Query, all []T) List[T] {
	page, per := q.Page, q.PerPage
	if page < 1 {
		page = 1
	}
	if per < 1 {
		per = defaultPerPage
	}
	per = min(per, maxPerPage)
	start := min((page-1)*per, len(all))
	end := min(start+per, len(all))
	data := all[start:end]
	if data == nil {
		data = []T{}
	}
	return List[T]{Data: data, Page: page, PerPage: per, Total: len(all)}
}

func (a *api) otherLocale(l string) bool { return l != "" && l != a.site.Locale }

func (a *api) listEntries(ctx context.Context, tok *Token, q Query) (List[Entry], error) {
	f := entryFilter{kind: q.Kind, q: q.Q, drafts: tok.Can("entries:read"), status: q.Status}
	if a.otherLocale(q.Locale) || (q.Visibility != "" && q.Visibility != public) || (!f.drafts && f.status != "" && f.status != published) {
		return pageOf(q, []Entry{}), nil
	}
	all, err := a.entriesOf(ctx, f)
	return pageOf(q, all), err
}

func (a *api) getEntry(ctx context.Context, tok *Token, id string) (Entry, error) {
	all, err := a.entriesOf(ctx, entryFilter{id: id, drafts: tok.Can("entries:read")})
	if err != nil {
		return Entry{}, err
	}
	if len(all) == 0 {
		return Entry{}, ErrNotFound
	}
	return all[0], nil
}

func (a *api) listTerms(ctx context.Context, q Query) (List[Term], error) {
	if a.otherLocale(q.Locale) {
		return pageOf(q, []Term{}), nil
	}
	all, err := a.termsOf(ctx, q.Taxonomy, "")
	return pageOf(q, all), err
}

func (a *api) getTerm(ctx context.Context, id string) (Term, error) {
	all, err := a.termsOf(ctx, "", id)
	if err != nil {
		return Term{}, err
	}
	if len(all) == 0 {
		return Term{}, ErrNotFound
	}
	return all[0], nil
}

func (a *api) listTaxonomies(ctx context.Context) ([]Taxonomy, error) {
	out := []Taxonomy{}
	for _, tx := range taxonomyTables {
		if !a.site.has("post") || !hasTable(ctx, tx.table) {
			continue
		}
		terms, err := a.termsOf(ctx, tx.id, "")
		if err != nil {
			return nil, err
		}
		if terms == nil {
			terms = []Term{}
		}
		out = append(out, Taxonomy{Definition: TaxonomyDefinition{ID: tx.id, Locale: a.site.Locale, Label: tx.label, Mode: "flat",
			AssignedToKinds: []string{"post"}, Public: true, Version: 1}, Terms: terms})
	}
	return out, nil
}

func (a *api) listComments(ctx context.Context, tok *Token, q Query) (List[Comment], error) {
	if a.otherLocale(q.Locale) {
		return pageOf(q, []Comment{}), nil
	}
	all, err := a.commentsOf(ctx, tok.Can("comments:read"), q.EntryID, "", q.Status)
	return pageOf(q, all), err
}

func (a *api) getComment(ctx context.Context, tok *Token, id string) (Comment, error) {
	all, err := a.commentsOf(ctx, tok.Can("comments:read"), "", id, "")
	if err != nil {
		return Comment{}, err
	}
	if len(all) == 0 {
		return Comment{}, ErrNotFound
	}
	return all[0], nil
}

func (a *api) getMenu(ctx context.Context, id string) (Menu, error) {
	if id != "primary" {
		return Menu{}, ErrNotFound
	}
	return a.primaryMenu(ctx)
}

func (a *api) getDictionary(locale string) (Dictionary, error) {
	if a.otherLocale(locale) {
		return Dictionary{}, ErrNotFound
	}
	// The interface strings the site renders (resources/lang/<locale>.json; the source locale
	// when the site's locale has no file). Read only: UI copy is edited in code.
	d, err := uitext.Load(a.site.Locale)
	if err != nil {
		if d, err = uitext.Load(uitext.Locale); err != nil {
			return Dictionary{}, err
		}
	}
	return Dictionary{Locale: a.site.Locale, SourceLocale: d.SourceLocale, Messages: d.Messages}, nil
}

// versionOfSettings is the settings record's version: the highest version of its rows (1 without any).
func versionOfSettings(rows []admin.Record) int {
	v := 1
	for _, rec := range rows {
		v = max(v, versionOf(rec))
	}
	return v
}

// answer turns an operation's result into a response (ErrNotFound = 404).
func answer(v any, err error) *web.Response {
	if errors.Is(err, ErrNotFound) {
		return notFound()
	}
	var pe *Problem
	if errors.As(err, &pe) {
		return web.JSON(pe).WithStatus(pe.Status)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(v)
}

// Problem is an API error with its status (409 conflicts carry the diff, 422 the invalid field).
type Problem struct {
	Status  int            `json:"-"`
	Code    string         `json:"error"`
	Message string         `json:"message"`
	Field   string         `json:"field,omitempty"`
	Details map[string]any `json:"details,omitempty"`
}

func (p *Problem) Error() string { return p.Message }

func invalid(field, msg string) *Problem {
	return &Problem{Status: http.StatusUnprocessableEntity, Code: "invalid", Message: msg, Field: field}
}

// The REST routes.

func (a *api) entries(r *web.Request) *web.Response {
	return answer(a.listEntries(r, tokenFrom(r), queryOf(r)))
}
func (a *api) entry(r *web.Request) *web.Response {
	return answer(a.getEntry(r, tokenFrom(r), r.PathValue("id")))
}
func (a *api) terms(r *web.Request) *web.Response { return answer(a.listTerms(r, queryOf(r))) }
func (a *api) term(r *web.Request) *web.Response  { return answer(a.getTerm(r, r.PathValue("id"))) }
func (a *api) taxonomies(r *web.Request) *web.Response {
	all, err := a.listTaxonomies(r)
	return answer(map[string]any{"data": all}, err)
}
func (a *api) comments(r *web.Request) *web.Response {
	return answer(a.listComments(r, tokenFrom(r), queryOf(r)))
}
func (a *api) comment(r *web.Request) *web.Response {
	return answer(a.getComment(r, tokenFrom(r), r.PathValue("id")))
}
func (a *api) menus(r *web.Request) *web.Response {
	m, err := a.primaryMenu(r)
	return answer(map[string]any{"data": []Menu{m}}, err)
}
func (a *api) menu(r *web.Request) *web.Response     { return answer(a.getMenu(r, r.PathValue("id"))) }
func (a *api) settings(r *web.Request) *web.Response { return answer(a.settingsOf(r)) }
func (a *api) dictionary(r *web.Request) *web.Response {
	return answer(a.getDictionary(r.URL.Query().Get("locale")))
}
