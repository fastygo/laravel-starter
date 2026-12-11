package managed

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/buildytech/mcp/contract"
	mcp "github.com/buildytech/mcp/go"
)

// /mcp: the Model Context Protocol over streamable HTTP on the site origin. The tools, their
// descriptions, arguments and scopes, the protocol versions and the instructions come from the
// BuildY MCP contract (github.com/buildytech/mcp, contract/tools.json); the transport (JSON-RPC,
// batches, notifications, the scope check, tool errors) is its Go package. This file only maps each
// contract tool to the API function that answers it: same Bearer tokens and scopes as /api/v1,
// same records. A new tool goes into the contract first (see that repository's SKILL.md).

// MCPPath is the endpoint.
const MCPPath = mcp.Path

type handler = func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error)

func queryArgs(args mcp.Args) Query {
	return Query{Kind: args.Str("kind"), Status: args.Str("status"), Locale: args.Str("locale"), Q: args.Str("q"),
		Taxonomy: args.Str("taxonomy"), EntryID: args.Str("entry_id"), Page: args.Int("page"), PerPage: args.Int("per_page")}
}

func mcpActor(tok *Token) Actor { return actorOf(tok, "mcp") }

// handlers has one entry per contract tool (mcp.New refuses a missing or an unknown one).
var handlers = map[string]handler{
	"manifest": func(ctx context.Context, a *api, _ *Token, _ mcp.Args) (any, error) { return a.manifestOf(ctx) },
	"list_entries": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.listEntries(ctx, tok, queryArgs(args))
	},
	"get_entry": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.getEntry(ctx, tok, args.Str("id"))
	},
	"create_entry": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.createEntry(ctx, mcpActor(tok), args.Obj("entry"))
	},
	"update_entry": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.updateEntry(ctx, mcpActor(tok), args.Str("id"), args.Obj("entry"), args.Int("version"))
	},
	"delete_entry": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		id := args.Str("id")
		return map[string]any{"deleted": id}, a.deleteEntry(ctx, mcpActor(tok), id, 0)
	},
	"upload_media": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		data, err := decodeBase64(args.Str("data"))
		if err != nil {
			return nil, err
		}
		return a.uploadMedia(ctx, mcpActor(tok), data, args.Str("filename"), args.Str("alt"))
	},
	"list_media": func(ctx context.Context, a *api, _ *Token, args mcp.Args) (any, error) {
		return a.listMedia(ctx, queryArgs(args))
	},
	"list_terms": func(ctx context.Context, a *api, _ *Token, args mcp.Args) (any, error) {
		return a.listTerms(ctx, queryArgs(args))
	},
	"get_term": func(ctx context.Context, a *api, _ *Token, args mcp.Args) (any, error) {
		return a.getTerm(ctx, args.Str("id"))
	},
	"list_taxonomies": func(ctx context.Context, a *api, _ *Token, _ mcp.Args) (any, error) {
		all, err := a.listTaxonomies(ctx)
		return map[string]any{"data": all}, err
	},
	"create_term": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.createTerm(ctx, mcpActor(tok), args.Obj("term"))
	},
	"update_term": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.updateTerm(ctx, mcpActor(tok), args.Str("id"), args.Obj("term"), 0)
	},
	"delete_term": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		id := args.Str("id")
		return map[string]any{"deleted": id}, a.deleteTerm(ctx, mcpActor(tok), id)
	},
	"list_comments": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.listComments(ctx, tok, queryArgs(args))
	},
	"get_comment": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.getComment(ctx, tok, args.Str("id"))
	},
	"create_comment": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.createComment(ctx, mcpActor(tok), map[string]any(args))
	},
	"update_comment": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.updateComment(ctx, mcpActor(tok), args.Str("id"), args.Obj("comment"))
	},
	"delete_comment": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		id := args.Str("id")
		return map[string]any{"deleted": id}, a.deleteComment(ctx, mcpActor(tok), id)
	},
	"list_menus": func(ctx context.Context, a *api, _ *Token, _ mcp.Args) (any, error) {
		m, err := a.primaryMenu(ctx)
		return map[string]any{"data": []Menu{m}}, err
	},
	"get_menu": func(ctx context.Context, a *api, _ *Token, args mcp.Args) (any, error) {
		return a.getMenu(ctx, args.Str("id"))
	},
	"update_menu": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.updateMenu(ctx, mcpActor(tok), args.Str("id"), args.Obj("menu"))
	},
	"get_settings": func(ctx context.Context, a *api, _ *Token, _ mcp.Args) (any, error) { return a.settingsOf(ctx) },
	"update_settings": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.updateSettings(ctx, mcpActor(tok), args.Obj("settings"))
	},
	"get_dictionary": func(_ context.Context, a *api, _ *Token, args mcp.Args) (any, error) {
		return a.getDictionary(args.Str("locale"))
	},
	"list_revisions": func(ctx context.Context, a *api, _ *Token, args mcp.Args) (any, error) {
		return a.listRevisions(ctx, queryArgs(args))
	},
	"get_revision": func(ctx context.Context, a *api, _ *Token, args mcp.Args) (any, error) {
		return a.getRevision(ctx, args.Str("id"))
	},
	"get_graph": func(ctx context.Context, a *api, tok *Token, _ mcp.Args) (any, error) {
		return a.graphOf(ctx, tok)
	},
	"list_content_types": func(ctx context.Context, a *api, _ *Token, _ mcp.Args) (any, error) { return a.typesOf(ctx) },
	"get_content_type": func(ctx context.Context, a *api, _ *Token, args mcp.Args) (any, error) {
		return a.typeOf(ctx, args.Str("id"))
	},
	"create_content_type": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.createType(ctx, mcpActor(tok), args)
	},
	"update_content_type": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.updateType(ctx, mcpActor(tok), args.Str("id"), withoutID(args))
	},
	"delete_content_type": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		id := args.Str("id")
		return map[string]any{"deleted": id}, a.deleteType(ctx, mcpActor(tok), id)
	},
	"restore_revision": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		e, _, err := a.restoreRevision(ctx, mcpActor(tok), args.Str("id"), args.Int("version"))
		return e, err
	},
	"delete_media": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		id := args.Str("id")
		return map[string]any{"deleted": id}, a.deleteMedia(ctx, mcpActor(tok), id)
	},
	"get_setting": func(ctx context.Context, a *api, _ *Token, args mcp.Args) (any, error) {
		return a.setting(ctx, args.Str("key"))
	},
	"set_setting": func(ctx context.Context, a *api, tok *Token, args mcp.Args) (any, error) {
		return a.putSetting(ctx, mcpActor(tok), args.Str("key"), args, args.Int("version"))
	},
}

// withoutID is the arguments without id (the REST body of a PUT /{id}).
func withoutID(args mcp.Args) map[string]any {
	body := make(map[string]any, len(args))
	for k, v := range args {
		if k != "id" {
			body[k] = v
		}
	}
	return body
}

// Tools are the contract's MCP tools, for docs and tests.
func Tools() []contract.Tool { return contract.Must().Tools }

// mcpErrors maps the API's errors to the contract's tool errors.
func mcpErrors(err error) error {
	var pe *Problem
	switch {
	case errors.Is(err, ErrNotFound):
		return mcp.ErrNotFound
	case errors.As(err, &pe):
		return &mcp.ToolError{Body: pe, Message: pe.Message}
	}
	return nil
}

// mcpServer binds every contract tool to this site's API.
func (a *api) mcpServer() (*mcp.Server, error) {
	bound := make(map[string]mcp.Handler, len(handlers))
	for name, h := range handlers {
		bound[name] = func(ctx context.Context, tok mcp.Token, args mcp.Args) (any, error) {
			t, _ := tok.(*Token)
			return h(ctx, a, t, args)
		}
	}
	return mcp.New(mcp.Config{Title: a.site.Name, Version: a.site.Version, Handlers: bound, Errors: mcpErrors})
}

func (a *api) mcpRoutes(route *routing.Router) {
	srv, err := a.mcpServer()
	if err != nil {
		panic("managed: /mcp does not cover the contract: " + err.Error())
	}
	route.Post(MCPPath, func(r *web.Request) *web.Response { return a.mcp(srv, r) }).Name("mcp")
	notAllowed := func(r *web.Request) *web.Response {
		return web.JSON(mcp.NotAllowed).WithStatus(http.StatusMethodNotAllowed).WithHeader("Allow", "POST")
	}
	route.Get(MCPPath, notAllowed)
	route.Delete(MCPPath, notAllowed)
}

func (a *api) mcp(srv *mcp.Server, r *web.Request) *web.Response {
	if !mcp.SameOrigin(r.Header.Get("Origin"), r.Host) {
		return web.JSON(mcp.CrossOrigin).WithStatus(http.StatusForbidden)
	}
	tok, res := authenticate(r)
	if res != nil {
		return res
	}
	if tok == nil {
		return unauthorized()
	}
	reply := srv.Serve(r, tok, r.Body)
	if reply.Body == nil {
		return web.NoContent().WithStatus(reply.Status)
	}
	return web.JSON(json.RawMessage(reply.Body)).WithStatus(reply.Status)
}
