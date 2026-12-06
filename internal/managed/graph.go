package managed

import (
	"context"
	"regexp"
	"sort"
	"strings"

	"go.laravel.com/web"
)

// The site graph (phase 5; not in Codex): the routes, record types and records of the site and how they connect.
// Studio draws it; agents read it with get_graph. Drafts appear only for a reader with entries:read.

// GraphNode is one node: a route ("route:/"), a record type ("type:post"), an entry or a term (their ids).
type GraphNode struct {
	ID       string `json:"id"`
	Type     string `json:"type"` // route, type, entry, term
	Label    string `json:"label"`
	Kind     string `json:"kind,omitempty"`    // entries: post, page, service, case; terms: category, tag
	URL      string `json:"url,omitempty"`     // the public path
	Status   string `json:"status,omitempty"`  // entries
	Title    string `json:"title,omitempty"`   // entries and terms: the record's own title or name
	Excerpt  string `json:"excerpt,omitempty"` // entries
	Cover    string `json:"cover,omitempty"`   // entries: /media/... when there is one
	Updated  string `json:"updated_at,omitempty"`
	EntryRef string `json:"entry_id,omitempty"` // entries: the id to open in an editor
}

// GraphEdge ties two nodes: parent (route tree), type (record type), menu (primary navigation), category, tag,
// link (an internal link in an entry's Markdown).
type GraphEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Kind   string `json:"kind"`
}

// Graph is GET /api/v1/graph.
type Graph struct {
	Nodes []GraphNode    `json:"nodes"`
	Edges []GraphEdge    `json:"edges"`
	Stats map[string]int `json:"stats"`
}

// sectionOf is the route an entry kind hangs under ("/" for posts and pages: the blog home lists posts).
var sectionOf = map[string]string{"post": "/", "page": "/", "service": "/services", "case": "/cases"}

var termURL = map[string]string{"category": "/categories/", "tag": "/tags/"}

// linkRe finds internal links in Markdown or HTML: ](/path) and href="/path".
var linkRe = regexp.MustCompile(`\]\((/[^)\s#?"]*)|href="(/[^"#?]*)"`)

func (a *api) graphOf(ctx context.Context, tok *Token) (Graph, error) {
	g := Graph{Nodes: []GraphNode{}, Edges: []GraphEdge{}, Stats: map[string]int{}}
	entries, err := a.entriesOf(ctx, entryFilter{drafts: tok.Can("entries:read")})
	if err != nil {
		return g, err
	}
	terms, err := a.termsOf(ctx, "", "")
	if err != nil {
		return g, err
	}
	menu, err := a.primaryMenu(ctx)
	if err != nil {
		return g, err
	}
	seen := map[string]bool{}
	byURL := map[string]string{}
	add := func(n GraphNode) {
		if seen[n.ID] {
			return
		}
		seen[n.ID] = true
		g.Nodes = append(g.Nodes, n)
		if n.URL != "" {
			byURL[n.URL] = n.ID
		}
	}
	edges := map[GraphEdge]bool{}
	link := func(src, dst, kind string) {
		e := GraphEdge{Source: src, Target: dst, Kind: kind}
		if src != dst && seen[src] && seen[dst] && !edges[e] {
			edges[e] = true
			g.Edges = append(g.Edges, e)
		}
	}
	route := func(path string) string {
		id := "route:" + path
		if !seen[id] {
			add(GraphNode{ID: id, Type: "route", Label: path, URL: path})
			if path != "/" {
				link("route:/", id, "parent")
			}
		}
		return id
	}
	route("/")
	for _, e := range entries {
		url := entryURL(e)
		n := GraphNode{ID: e.ID, Type: "entry", Label: e.Title, Title: e.Title, Kind: e.Kind, URL: url, Status: e.Status,
			Excerpt: e.Excerpt, Updated: e.UpdatedAt, EntryRef: e.ID}
		if c, ok := e.Metadata["cover_image"]; ok {
			if s, ok := c.Value.(string); ok {
				n.Cover = s
			}
		}
		add(n)
		typ := "type:" + e.Kind
		add(GraphNode{ID: typ, Type: "type", Label: e.Kind, Kind: e.Kind})
		link(typ, e.ID, "type")
		link(route(cmpOr(sectionOf[e.Kind], "/")), e.ID, "parent")
		g.Stats[e.Kind]++
	}
	for _, t := range terms {
		prefix := termURL[t.TaxonomyID]
		url := ""
		if prefix != "" {
			url = prefix + t.Slug
		}
		add(GraphNode{ID: t.ID, Type: "term", Label: t.Name, Title: t.Name, Kind: t.TaxonomyID, URL: url, Updated: t.UpdatedAt})
		if t.TaxonomyID == "category" {
			link(route("/categories"), t.ID, "parent")
		}
		g.Stats[t.TaxonomyID]++
	}
	for _, e := range entries {
		for _, ref := range e.Terms {
			link(e.ID, ref.TermID, ref.Taxonomy)
		}
	}
	for _, it := range menu.Items {
		if it.Target != nil {
			link("route:/", it.Target.ID, "menu")
		}
	}
	for _, e := range entries {
		if e.Content == nil {
			continue
		}
		for _, m := range linkRe.FindAllStringSubmatch(*e.Content, -1) {
			path := cmpOr(m[1], m[2])
			if path != "/" {
				path = strings.TrimSuffix(path, "/")
			}
			if id, ok := byURL[path]; ok {
				link(e.ID, id, "link")
			}
		}
	}
	sort.SliceStable(g.Edges, func(i, j int) bool { return g.Edges[i].Kind < g.Edges[j].Kind })
	g.Stats["nodes"], g.Stats["edges"] = len(g.Nodes), len(g.Edges)
	return g, nil
}

// entryURL is the public path of an entry ("" for a kind without pages).
func entryURL(e Entry) string {
	for _, src := range sources {
		if src.kind == e.Kind {
			return src.url + e.Slug
		}
	}
	return ""
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (a *api) graph(r *web.Request) *web.Response { return answer(a.graphOf(r, tokenFrom(r))) }
