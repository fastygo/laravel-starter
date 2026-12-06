package managed

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// /mcp: the Model Context Protocol over streamable HTTP on the site origin (stateless: every POST
// is one JSON-RPC message or a batch, answered as application/json; no server-sent stream, so GET
// and DELETE are 405). Same Bearer tokens and scopes as /api/v1, same operations: the tools wrap
// the API's functions and answer the same records.

// MCPPath is the endpoint.
const MCPPath = "/mcp"

var mcpVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

const maxMCPBody = 10 << 20

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Tool is one MCP tool: its scope ("" = any valid token) and how it runs.
type Tool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	scope       string
	run         func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error)
}

func obj(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func strProp(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}
func intProp(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

var pagingProps = map[string]any{"page": intProp("Page, from 1"), "per_page": intProp("Records per page, at most 100 (default 50)")}

func withPaging(p map[string]any) map[string]any {
	for k, v := range pagingProps {
		p[k] = v
	}
	return p
}

func argStr(args map[string]any, k string) string {
	s, _ := args[k].(string)
	return strings.TrimSpace(s)
}
func argInt(args map[string]any, k string) int { f, _ := args[k].(float64); return int(f) }
func argObj(args map[string]any, k string) map[string]any {
	m, _ := args[k].(map[string]any)
	return m
}

func queryArgs(args map[string]any) Query {
	return Query{Kind: argStr(args, "kind"), Status: argStr(args, "status"), Locale: argStr(args, "locale"), Q: argStr(args, "q"),
		Taxonomy: argStr(args, "taxonomy"), EntryID: argStr(args, "entry_id"), Page: argInt(args, "page"), PerPage: argInt(args, "per_page")}
}

var entrySchema = map[string]any{"type": "object", "description": "Contract entry fields to set (https://schema.buildy.tw/entry.schema.json): " +
	"title, slug, status (draft|published|archived for posts), content (Markdown), excerpt, published_at (RFC 3339), pinned, order, " +
	"terms [{taxonomy: category|tag, term_id}], metadata {cover_image: {value: \"/media/...\"}, author: {value}}. Only the fields you send change."}

func mcpActor(tok *Token) Actor { return actorOf(tok, "mcp") }

var tools = []Tool{
	{Name: "manifest", Title: "Site manifest", Description: "The record types this site serves (entry kinds, fields, taxonomies).", InputSchema: obj(map[string]any{}),
		run: func(ctx context.Context, a *api, _ *Token, _ map[string]any) (any, error) { return a.manifestOf(ctx) }},
	{Name: "list_entries", Title: "List entries", Description: "Entries (posts, pages, services, cases, content types), newest first. With entries:read: drafts too. Filters: kind, status, q (title).",
		InputSchema: obj(withPaging(map[string]any{"kind": strProp("post, page, service, case or a content type"), "status": strProp("draft, published, archived"), "q": strProp("Title contains")})),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			return a.listEntries(ctx, tok, queryArgs(args))
		}},
	{Name: "get_entry", Title: "Get an entry", Description: "One entry with its Markdown content and version.", InputSchema: obj(map[string]any{"id": strProp("Entry id")}, "id"),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			return a.getEntry(ctx, tok, argStr(args, "id"))
		}},
	{Name: "create_entry", Title: "Create an entry", scope: "entries:write",
		Description: "Create an entry: kind and title are required; content is Markdown (embed images uploaded with upload_media as ![alt](/media/...)). Status defaults to draft.",
		InputSchema: obj(map[string]any{"entry": entrySchema}, "entry"),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			return a.createEntry(ctx, mcpActor(tok), argObj(args, "entry"))
		}},
	{Name: "update_entry", Title: "Update an entry", scope: "entries:write",
		Description: "Change the fields you send (the others stay). The save bumps the version and keeps a revision; the last save wins unless the site enforces versions (then a stale version is a conflict with a diff: read the entry again, merge, retry).",
		InputSchema: obj(map[string]any{"id": strProp("Entry id"), "entry": entrySchema, "version": intProp("The version you read (checked only when the site enforces versions)")}, "id", "entry"),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			return a.updateEntry(ctx, mcpActor(tok), argStr(args, "id"), argObj(args, "entry"), argInt(args, "version"))
		}},
	{Name: "delete_entry", Title: "Delete an entry", scope: "entries:write", Description: "Delete an entry (its last snapshot stays in the revisions).",
		InputSchema: obj(map[string]any{"id": strProp("Entry id")}, "id"),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			id := argStr(args, "id")
			return map[string]any{"deleted": id}, a.deleteEntry(ctx, mcpActor(tok), id, 0)
		}},
	{Name: "upload_media", Title: "Upload an image", scope: "media:write",
		Description: "Store a PNG, JPEG or WebP image (base64, at most 5 MB) in the site's media folder. Answers its public URL and a Markdown snippet to put in an entry's content or metadata.cover_image.",
		InputSchema: obj(map[string]any{"filename": strProp("Original file name, e.g. cover.png"), "data": strProp("The image bytes, base64 (a data: URL works too)"), "alt": strProp("Alternative text")}, "data"),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			data, err := decodeBase64(argStr(args, "data"))
			if err != nil {
				return nil, err
			}
			return a.uploadMedia(ctx, mcpActor(tok), data, argStr(args, "filename"), argStr(args, "alt"))
		}},
	{Name: "list_media", Title: "List images", scope: "entries:read",
		Description: "The uploaded images, newest first (q: file name or alt contains), with their /media/... URL and Markdown snippet.",
		InputSchema: obj(withPaging(map[string]any{"q": strProp("File name or alt contains")})),
		run: func(ctx context.Context, a *api, _ *Token, args map[string]any) (any, error) {
			return a.listMedia(ctx, queryArgs(args))
		}},
	{Name: "list_terms", Title: "List terms", Description: "Categories and tags (filter: taxonomy = category or tag).",
		InputSchema: obj(withPaging(map[string]any{"taxonomy": strProp("category or tag")})),
		run: func(ctx context.Context, a *api, _ *Token, args map[string]any) (any, error) {
			return a.listTerms(ctx, queryArgs(args))
		}},
	{Name: "get_term", Title: "Get a term", Description: "One category or tag.", InputSchema: obj(map[string]any{"id": strProp("Term id")}, "id"),
		run: func(ctx context.Context, a *api, _ *Token, args map[string]any) (any, error) {
			return a.getTerm(ctx, argStr(args, "id"))
		}},
	{Name: "list_taxonomies", Title: "List taxonomies", Description: "The taxonomies with their terms.", InputSchema: obj(map[string]any{}),
		run: func(ctx context.Context, a *api, _ *Token, _ map[string]any) (any, error) {
			all, err := a.listTaxonomies(ctx)
			return map[string]any{"data": all}, err
		}},
	{Name: "create_term", Title: "Create a term", scope: "terms:write", Description: "Create a category or tag: {taxonomy_id: category|tag, name, slug?, description?}.",
		InputSchema: obj(map[string]any{"term": map[string]any{"type": "object"}}, "term"),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			return a.createTerm(ctx, mcpActor(tok), argObj(args, "term"))
		}},
	{Name: "update_term", Title: "Update a term", scope: "terms:write", Description: "Change a term's name, slug or description.",
		InputSchema: obj(map[string]any{"id": strProp("Term id"), "term": map[string]any{"type": "object"}}, "id", "term"),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			return a.updateTerm(ctx, mcpActor(tok), argStr(args, "id"), argObj(args, "term"), 0)
		}},
	{Name: "delete_term", Title: "Delete a term", scope: "terms:write", Description: "Delete a category or tag.",
		InputSchema: obj(map[string]any{"id": strProp("Term id")}, "id"),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			id := argStr(args, "id")
			return map[string]any{"deleted": id}, a.deleteTerm(ctx, mcpActor(tok), id)
		}},
	{Name: "list_comments", Title: "List comments", Description: "Comments (approved; with comments:read every status: hold, spam). Filters: entry_id, status.",
		InputSchema: obj(withPaging(map[string]any{"entry_id": strProp("Entry id"), "status": strProp("approved, hold or spam")})),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			return a.listComments(ctx, tok, queryArgs(args))
		}},
	{Name: "get_comment", Title: "Get a comment", Description: "One comment.", InputSchema: obj(map[string]any{"id": strProp("Comment id")}, "id"),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			return a.getComment(ctx, tok, argStr(args, "id"))
		}},
	{Name: "update_comment", Title: "Moderate a comment", scope: "comments:write", Description: "Set a comment's status (approved, hold, spam) or content.",
		InputSchema: obj(map[string]any{"id": strProp("Comment id"), "comment": map[string]any{"type": "object"}}, "id", "comment"),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			return a.updateComment(ctx, mcpActor(tok), argStr(args, "id"), argObj(args, "comment"))
		}},
	{Name: "delete_comment", Title: "Delete a comment", scope: "comments:write", Description: "Delete a comment.",
		InputSchema: obj(map[string]any{"id": strProp("Comment id")}, "id"),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			id := argStr(args, "id")
			return map[string]any{"deleted": id}, a.deleteComment(ctx, mcpActor(tok), id)
		}},
	{Name: "list_menus", Title: "List menus", Description: "The site's menus (primary: published pages shown in the navigation).", InputSchema: obj(map[string]any{}),
		run: func(ctx context.Context, a *api, _ *Token, _ map[string]any) (any, error) {
			m, err := a.primaryMenu(ctx)
			return map[string]any{"data": []Menu{m}}, err
		}},
	{Name: "get_menu", Title: "Get a menu", Description: "One menu (primary).", InputSchema: obj(map[string]any{"id": strProp("primary")}, "id"),
		run: func(ctx context.Context, a *api, _ *Token, args map[string]any) (any, error) {
			return a.getMenu(ctx, argStr(args, "id"))
		}},
	{Name: "update_menu", Title: "Update a menu", scope: "menus:write", Description: "Set the primary menu: {items: [{target: {kind: page, id}}]} in order.",
		InputSchema: obj(map[string]any{"id": strProp("primary"), "menu": map[string]any{"type": "object"}}, "id", "menu"),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			return a.updateMenu(ctx, mcpActor(tok), argStr(args, "id"), argObj(args, "menu"))
		}},
	{Name: "get_settings", Title: "Site settings", Description: "Title, description and language.", InputSchema: obj(map[string]any{}),
		run: func(ctx context.Context, a *api, _ *Token, _ map[string]any) (any, error) { return a.settingsOf(ctx) }},
	{Name: "update_settings", Title: "Update settings", scope: "settings:write", Description: "Set the site description.",
		InputSchema: obj(map[string]any{"settings": map[string]any{"type": "object"}}, "settings"),
		run: func(ctx context.Context, a *api, tok *Token, args map[string]any) (any, error) {
			return a.updateSettings(ctx, mcpActor(tok), argObj(args, "settings"))
		}},
	{Name: "get_dictionary", Title: "Dictionary", Description: "The site's locale and messages.", InputSchema: obj(map[string]any{"locale": strProp("BCP 47 tag")}),
		run: func(ctx context.Context, a *api, _ *Token, args map[string]any) (any, error) {
			return a.getDictionary(argStr(args, "locale"))
		}},
	{Name: "list_revisions", Title: "List revisions", scope: "revisions:read", Description: "Entry snapshots, newest first: one per save from any source (API, MCP, Studio, the built-in agent, the site admin).",
		InputSchema: obj(withPaging(map[string]any{"entry_id": strProp("Entry id")})),
		run: func(ctx context.Context, a *api, _ *Token, args map[string]any) (any, error) {
			return a.listRevisions(ctx, queryArgs(args))
		}},
	{Name: "get_revision", Title: "Get a revision", scope: "revisions:read", Description: "One revision with its entry snapshot.",
		InputSchema: obj(map[string]any{"id": strProp("Revision id")}, "id"),
		run: func(ctx context.Context, a *api, _ *Token, args map[string]any) (any, error) {
			return a.getRevision(ctx, argStr(args, "id"))
		}},
	{Name: "get_graph", Title: "Site graph", scope: "graph:read",
		Description: "The site's routes, record types, entries and terms as nodes, and how they connect (parent, type, menu, category, tag, internal link) as edges. Use it to find orphans, pages without links, or where a new article fits.",
		InputSchema: obj(map[string]any{}),
		run: func(ctx context.Context, a *api, tok *Token, _ map[string]any) (any, error) {
			return a.graphOf(ctx, tok)
		}},
}

// Tools are the MCP tools (names and scopes), for docs and tests.
func Tools() []Tool { return tools }

// Scope is the scope a tool needs ("" = any valid token).
func (t Tool) Scope() string { return t.scope }

const instructions = "This is the content of one website (BuildY managed mode, Codex v0.4.0 records). " +
	"Read with list_entries / get_entry before you change anything; content is Markdown. " +
	"For images: upload_media (PNG, JPEG or WebP, base64) answers a /media/... URL; put it in content as ![alt](url) or in metadata.cover_image. " +
	"Every save bumps the entry's version and keeps a revision (list_revisions). New entries are drafts unless you set status: published."

func (a *api) mcpRoutes(route *routing.Router) {
	route.Post(MCPPath, a.mcp).Name("mcp")
	notAllowed := func(r *web.Request) *web.Response {
		return web.JSON(problem{Error: "method_not_allowed", Message: "POST JSON-RPC messages to /mcp (no server-sent stream)"}).
			WithStatus(http.StatusMethodNotAllowed).WithHeader("Allow", "POST")
	}
	route.Get(MCPPath, notAllowed)
	route.Delete(MCPPath, notAllowed)
}

// sameOrigin rejects a browser page of another origin (DNS rebinding): an Origin header, when sent,
// must be this host.
func sameOrigin(r *web.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" || o == "null" {
		return o == ""
	}
	u, err := url.Parse(o)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}

func (a *api) mcp(r *web.Request) *web.Response {
	if !sameOrigin(r) {
		return web.JSON(problem{Error: "forbidden", Message: "cross-origin requests to /mcp are refused"}).WithStatus(http.StatusForbidden)
	}
	tok, res := authenticate(r)
	if res != nil {
		return res
	}
	if tok == nil {
		return unauthorized()
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxMCPBody+1))
	if err != nil || len(raw) > maxMCPBody {
		return web.JSON(rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32600, Message: "the request is too large"}}).WithStatus(http.StatusRequestEntityTooLarge)
	}
	raw = []byte(strings.TrimSpace(string(raw)))
	if len(raw) > 0 && raw[0] == '[' {
		var batch []rpcRequest
		if err := json.Unmarshal(raw, &batch); err != nil || len(batch) == 0 {
			return web.JSON(parseError())
		}
		var out []rpcResponse
		for _, req := range batch {
			if resp, ok := a.handle(r, tok, req); ok {
				out = append(out, resp)
			}
		}
		if len(out) == 0 {
			return web.NoContent().WithStatus(http.StatusAccepted)
		}
		return web.JSON(out)
	}
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return web.JSON(parseError())
	}
	resp, ok := a.handle(r, tok, req)
	if !ok {
		return web.NoContent().WithStatus(http.StatusAccepted)
	}
	return web.JSON(resp)
}

func parseError() rpcResponse {
	return rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "parse error"}}
}

// handle answers one message (false = a notification or a response: nothing to send).
func (a *api) handle(ctx context.Context, tok *Token, req rpcRequest) (rpcResponse, bool) {
	if len(req.ID) == 0 || string(req.ID) == "null" {
		return rpcResponse{}, false
	}
	out := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	if req.JSONRPC != "2.0" || req.Method == "" {
		out.Error = &rpcError{Code: -32600, Message: "invalid request"}
		return out, true
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		v := mcpVersions[0]
		if slices.Contains(mcpVersions, p.ProtocolVersion) {
			v = p.ProtocolVersion
		}
		out.Result = map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "buildy-site", "title": a.site.Name, "version": a.site.Version},
			"instructions":    instructions,
		}
	case "ping":
		out.Result = map[string]any{}
	case "tools/list":
		list := make([]Tool, 0, len(tools))
		for _, t := range tools {
			if t.scope == "" || tok.Can(t.scope) {
				list = append(list, t)
			}
		}
		out.Result = map[string]any{"tools": list}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			out.Error = &rpcError{Code: -32602, Message: "invalid params"}
			return out, true
		}
		i := slices.IndexFunc(tools, func(t Tool) bool { return t.Name == p.Name })
		if i < 0 {
			out.Error = &rpcError{Code: -32602, Message: "unknown tool " + p.Name}
			return out, true
		}
		out.Result = a.call(ctx, tok, tools[i], normalizeArgs(p.Arguments))
	default:
		out.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
	return out, true
}

func normalizeArgs(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

// call runs a tool: its result as structured content and JSON text, or a tool error.
func (a *api) call(ctx context.Context, tok *Token, t Tool, args map[string]any) map[string]any {
	toolError := func(v any, msg string) map[string]any {
		raw, _ := json.Marshal(v)
		return map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": msg + "\n" + string(raw)}}, "structuredContent": v}
	}
	if t.scope != "" && !tok.Can(t.scope) {
		return toolError(problem{Error: "forbidden", Message: "the token lacks the scope " + t.scope, Scope: t.scope}, "forbidden")
	}
	v, err := t.run(ctx, a, tok, args)
	if err != nil {
		var pe *Problem
		switch {
		case errors.Is(err, ErrNotFound):
			return toolError(problem{Error: "not_found", Message: "no such record (or the token cannot see it)"}, "not found")
		case errors.As(err, &pe):
			return toolError(pe, pe.Message)
		default:
			return toolError(problem{Error: "error", Message: "the site could not do it"}, "error")
		}
	}
	raw, _ := json.Marshal(v)
	var structured any
	_ = json.Unmarshal(raw, &structured)
	if _, ok := structured.(map[string]any); !ok {
		structured = map[string]any{"data": structured}
	}
	return map[string]any{"content": []map[string]any{{"type": "text", "text": string(raw)}}, "structuredContent": structured}
}
