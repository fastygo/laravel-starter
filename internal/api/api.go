package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/internal/auth"
	"app/internal/entity"
	"app/internal/tokens"
)

func Routes(r *routing.Router) {
	r.Get("/healthz", healthz)

	r.Get("/api/v1/entity/model", entityModel)
	r.Get("/api/v1/entity/status", entityStatus)

	r.Get("/api/v1/collections/{collection}", listRecords)
	r.Post("/api/v1/collections/{collection}", createRecord)
	r.Get("/api/v1/collections/{collection}/{id}", getRecord)
	r.Put("/api/v1/collections/{collection}/{id}", updateRecord)
	r.Patch("/api/v1/collections/{collection}/{id}", updateRecord)
	r.Delete("/api/v1/collections/{collection}/{id}", deleteRecord)

	r.Get("/api/v1/users", listUsers)
	r.Get("/api/v1/users/{id}", getUser)

	r.Post("/api/v1/tokens", createToken)
	r.Delete("/api/v1/tokens/{id}", deleteToken)

	r.Post("/mcp", mcpHandler)
}

func apiErr(status int, code, msg string) *web.Response {
	return web.JSON(map[string]any{"error": code, "message": msg}).WithStatus(status)
}

func requireScope(r *web.Request, scope string) (*tokens.APIToken, *web.Response) {
	tok, err := tokens.AuthenticateBearer(r, r.Request)
	if err != nil {
		return nil, apiErr(http.StatusInternalServerError, "internal", err.Error())
	}
	if tok == nil {
		return nil, apiErr(http.StatusUnauthorized, "unauthorized", "missing or invalid bearer token").
			WithHeader("WWW-Authenticate", `Bearer realm="entity-v3"`)
	}
	if !tok.HasScope(scope) {
		return nil, apiErr(http.StatusForbidden, "forbidden", "missing required scope: "+scope)
	}
	return tok, nil
}

func healthz(r *web.Request) *web.Response {
	rep, err := entity.Bind(r, entity.EmbeddedModel())
	if err != nil {
		return apiErr(http.StatusServiceUnavailable, "db_error", err.Error())
	}
	status := http.StatusOK
	if !rep.OK {
		status = http.StatusServiceUnavailable
	}
	return web.JSON(map[string]any{
		"ok":          rep.OK,
		"fingerprint": rep.Fingerprint,
		"drift":       rep.DriftReasons,
	}).WithStatus(status)
}

func entityModel(r *web.Request) *web.Response {
	if _, resp := requireScope(r, "collections:read"); resp != nil {
		return resp
	}
	lm := entity.EmbeddedModel()
	return web.JSON(map[string]any{
		"schema":      lm.Model.Schema,
		"name":        lm.Model.Name,
		"version":     lm.Model.Version,
		"fingerprint": lm.Fingerprint,
		"collections": lm.Model.Collections,
	})
}

func entityStatus(r *web.Request) *web.Response {
	if _, resp := requireScope(r, "collections:read"); resp != nil {
		return resp
	}
	rep, err := entity.Bind(r, entity.EmbeddedModel())
	if err != nil {
		return apiErr(http.StatusInternalServerError, "bind_failed", err.Error())
	}
	return web.JSON(rep)
}

func listRecords(r *web.Request) *web.Response {
	colName := r.PathValue("collection")
	if _, resp := requireScope(r, tokens.RequiredScopeForCollection(colName, false)); resp != nil {
		return resp
	}
	col := entity.EmbeddedModel().Collection(colName)
	if col == nil {
		return apiErr(http.StatusNotFound, "not_found", "unknown collection: "+colName)
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 {
		limit = 50
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	orderBy := q.Get("sort")
	desc := false
	if strings.HasPrefix(orderBy, "-") {
		desc = true
		orderBy = strings.TrimPrefix(orderBy, "-")
	}
	res, err := entity.List(r, col, entity.ListParams{
		Limit:   limit,
		Offset:  offset,
		Status:  q.Get("status"),
		Search:  q.Get("q"),
		OrderBy: orderBy,
		Desc:    desc,
	})
	if err != nil {
		return mapStoreErr(err)
	}
	return web.JSON(res)
}

func getRecord(r *web.Request) *web.Response {
	colName := r.PathValue("collection")
	id := r.PathValue("id")
	if _, resp := requireScope(r, tokens.RequiredScopeForCollection(colName, false)); resp != nil {
		return resp
	}
	col := entity.EmbeddedModel().Collection(colName)
	if col == nil {
		return apiErr(http.StatusNotFound, "not_found", "unknown collection: "+colName)
	}
	row, err := entity.Get(r, col, id)
	if err != nil {
		return mapStoreErr(err)
	}
	if row == nil {
		return apiErr(http.StatusNotFound, "not_found", "record not found")
	}
	return web.JSON(map[string]any{"collection": col.Name, "item": row})
}

func createRecord(r *web.Request) *web.Response {
	colName := r.PathValue("collection")
	if _, resp := requireScope(r, tokens.RequiredScopeForCollection(colName, true)); resp != nil {
		return resp
	}
	lm := entity.EmbeddedModel()
	col := lm.Collection(colName)
	if col == nil {
		return apiErr(http.StatusNotFound, "not_found", "unknown collection: "+colName)
	}
	var payload map[string]any
	if err := decodeJSON(r.Body, &payload); err != nil {
		return apiErr(http.StatusBadRequest, "invalid_json", err.Error())
	}
	row, err := entity.Create(r, lm, col, payload)
	if err != nil {
		return mapStoreErr(err)
	}
	return web.JSON(map[string]any{"collection": col.Name, "item": row}).WithStatus(http.StatusCreated)
}

func updateRecord(r *web.Request) *web.Response {
	colName := r.PathValue("collection")
	id := r.PathValue("id")
	if _, resp := requireScope(r, tokens.RequiredScopeForCollection(colName, true)); resp != nil {
		return resp
	}
	lm := entity.EmbeddedModel()
	col := lm.Collection(colName)
	if col == nil {
		return apiErr(http.StatusNotFound, "not_found", "unknown collection: "+colName)
	}
	var payload map[string]any
	if err := decodeJSON(r.Body, &payload); err != nil {
		return apiErr(http.StatusBadRequest, "invalid_json", err.Error())
	}
	var expectedVersion *int64
	if ifMatch := strings.TrimSpace(r.Header.Get("If-Match")); ifMatch != "" {
		clean := strings.Trim(ifMatch, "\"")
		clean = strings.TrimPrefix(clean, "W/")
		clean = strings.Trim(clean, "\"")
		if v, err := strconv.ParseInt(clean, 10, 64); err == nil {
			expectedVersion = &v
		}
	}
	row, err := entity.Patch(r, lm, col, id, payload, expectedVersion)
	if err != nil {
		return mapStoreErr(err)
	}
	return web.JSON(map[string]any{"collection": col.Name, "item": row})
}

func deleteRecord(r *web.Request) *web.Response {
	colName := r.PathValue("collection")
	id := r.PathValue("id")
	if _, resp := requireScope(r, tokens.RequiredScopeForCollection(colName, true)); resp != nil {
		return resp
	}
	col := entity.EmbeddedModel().Collection(colName)
	if col == nil {
		return apiErr(http.StatusNotFound, "not_found", "unknown collection: "+colName)
	}
	deleted, err := entity.Delete(r, col, id)
	if err != nil {
		return mapStoreErr(err)
	}
	if !deleted {
		return apiErr(http.StatusNotFound, "not_found", "record not found")
	}
	return web.JSON(map[string]any{"deleted": true, "collection": col.Name, "id": id})
}

func listUsers(r *web.Request) *web.Response {
	if _, resp := requireScope(r, "users:read"); resp != nil {
		return resp
	}
	users, err := auth.ListUsers(r)
	if err != nil {
		return apiErr(http.StatusInternalServerError, "db_error", err.Error())
	}
	return web.JSON(map[string]any{"items": users})
}

func getUser(r *web.Request) *web.Response {
	if _, resp := requireScope(r, "users:read"); resp != nil {
		return resp
	}
	u, err := auth.FindByID(r, r.PathValue("id"))
	if err != nil {
		return apiErr(http.StatusInternalServerError, "db_error", err.Error())
	}
	if u == nil {
		return apiErr(http.StatusNotFound, "not_found", "user not found")
	}
	return web.JSON(map[string]any{"item": u})
}

func createToken(r *web.Request) *web.Response {
	tok, resp := requireScope(r, "tokens:write")
	if resp != nil {
		return resp
	}
	var req struct {
		Name   string   `json:"name"`
		Scopes []string `json:"scopes"`
	}
	if err := decodeJSON(r.Body, &req); err != nil {
		return apiErr(http.StatusBadRequest, "invalid_json", err.Error())
	}
	if strings.TrimSpace(req.Name) == "" {
		return apiErr(http.StatusBadRequest, "validation_error", "name is required")
	}
	created, raw, err := tokens.CreateToken(r, req.Name, req.Scopes, tok.UserID)
	if err != nil {
		return apiErr(http.StatusInternalServerError, "db_error", err.Error())
	}
	return web.JSON(map[string]any{
		"id":         created.ID,
		"name":       created.Name,
		"scopes":     created.Scopes,
		"created_at": created.CreatedAt,
		"token":      raw,
	}).WithStatus(http.StatusCreated)
}

func deleteToken(r *web.Request) *web.Response {
	if _, resp := requireScope(r, "tokens:write"); resp != nil {
		return resp
	}
	ok, err := tokens.DeleteToken(r, r.PathValue("id"))
	if err != nil {
		return apiErr(http.StatusInternalServerError, "db_error", err.Error())
	}
	if !ok {
		return apiErr(http.StatusNotFound, "not_found", "token not found")
	}
	return web.JSON(map[string]any{"deleted": true})
}

// --- Native JSON-RPC 2.0 MCP endpoint ---

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func mcpHandler(r *web.Request) *web.Response {
	tok, resp := requireScope(r, "collections:read")
	if resp != nil {
		return resp
	}
	var req mcpRequest
	if err := decodeJSON(r.Body, &req); err != nil {
		return web.JSON(map[string]any{
			"jsonrpc": "2.0",
			"id":      nil,
			"error":   map[string]any{"code": -32700, "message": "parse error: " + err.Error()},
		})
	}
	result, rpcErr := dispatchMCP(r, tok, req)
	if rpcErr != nil {
		return web.JSON(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": rpcErr})
	}
	return web.JSON(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
}

func dispatchMCP(ctx context.Context, tok *tokens.APIToken, req mcpRequest) (any, map[string]any) {
	lm := entity.EmbeddedModel()
	switch req.Method {
	case "initialize":
		return map[string]any{
			"protocolVersion": "2024-11-05",
			"serverInfo":      map[string]any{"name": "laravel-starter-entity-v3", "version": "0.3.0"},
			"capabilities":    map[string]any{"tools": map[string]any{}},
		}, nil
	case "tools/list":
		return map[string]any{
			"tools": []map[string]any{
				{"name": "entity_model", "description": "Return the Entity v3 model and canonical fingerprint"},
				{"name": "entity_status", "description": "Run Entity v3 bind() and schema drift check"},
				{"name": "collection_list", "description": "List records from an Entity v3 collection"},
				{"name": "collection_get", "description": "Get one record by id from an Entity v3 collection"},
				{"name": "collection_create", "description": "Create a record in an Entity v3 collection"},
				{"name": "collection_update", "description": "Update a record in an Entity v3 collection"},
				{"name": "collection_delete", "description": "Delete a record from an Entity v3 collection"},
			},
		}, nil
	case "tools/call":
		var call struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &call); err != nil {
			return nil, map[string]any{"code": -32602, "message": "invalid params"}
		}
		if call.Arguments == nil {
			call.Arguments = map[string]any{}
		}
		out, err := callMCPTool(ctx, lm, tok, call.Name, call.Arguments)
		if err != nil {
			return nil, map[string]any{"code": -32000, "message": err.Error()}
		}
		b, _ := json.Marshal(out)
		return map[string]any{
			"content": []map[string]any{{"type": "text", "text": string(b)}},
		}, nil
	default:
		return nil, map[string]any{"code": -32601, "message": "method not found: " + req.Method}
	}
}

func callMCPTool(ctx context.Context, lm *entity.LoadedModel, tok *tokens.APIToken, name string, args map[string]any) (any, error) {
	colName, _ := args["collection"].(string)
	switch name {
	case "entity_model":
		return map[string]any{
			"name":        lm.Model.Name,
			"version":     lm.Model.Version,
			"fingerprint": lm.Fingerprint,
			"collections": len(lm.Model.Collections),
		}, nil
	case "entity_status":
		return entity.Bind(ctx, lm)
	case "collection_list":
		scope := tokens.RequiredScopeForCollection(colName, false)
		if !tok.HasScope(scope) {
			return nil, errors.New("forbidden: missing scope " + scope)
		}
		col := lm.Collection(colName)
		if col == nil {
			return nil, errors.New("unknown collection: " + colName)
		}
		limit := 50
		if f, ok := args["limit"].(float64); ok && f > 0 {
			limit = int(f)
		}
		return entity.List(ctx, col, entity.ListParams{Limit: limit})
	case "collection_get":
		scope := tokens.RequiredScopeForCollection(colName, false)
		if !tok.HasScope(scope) {
			return nil, errors.New("forbidden: missing scope " + scope)
		}
		col := lm.Collection(colName)
		if col == nil {
			return nil, errors.New("unknown collection: " + colName)
		}
		id, _ := args["id"].(string)
		return entity.Get(ctx, col, id)
	case "collection_create":
		scope := tokens.RequiredScopeForCollection(colName, true)
		if !tok.HasScope(scope) {
			return nil, errors.New("forbidden: missing scope " + scope)
		}
		col := lm.Collection(colName)
		if col == nil {
			return nil, errors.New("unknown collection: " + colName)
		}
		data, _ := args["data"].(map[string]any)
		return entity.Create(ctx, lm, col, data)
	case "collection_update":
		scope := tokens.RequiredScopeForCollection(colName, true)
		if !tok.HasScope(scope) {
			return nil, errors.New("forbidden: missing scope " + scope)
		}
		col := lm.Collection(colName)
		if col == nil {
			return nil, errors.New("unknown collection: " + colName)
		}
		id, _ := args["id"].(string)
		data, _ := args["data"].(map[string]any)
		return entity.Patch(ctx, lm, col, id, data, nil)
	case "collection_delete":
		scope := tokens.RequiredScopeForCollection(colName, true)
		if !tok.HasScope(scope) {
			return nil, errors.New("forbidden: missing scope " + scope)
		}
		col := lm.Collection(colName)
		if col == nil {
			return nil, errors.New("unknown collection: " + colName)
		}
		id, _ := args["id"].(string)
		ok, err := entity.Delete(ctx, col, id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"deleted": ok}, nil
	default:
		return nil, errors.New("unknown tool: " + name)
	}
}

func mapStoreErr(err error) *web.Response {
	if errors.Is(err, entity.ErrNotFound) {
		return apiErr(http.StatusNotFound, "not_found", err.Error())
	}
	if errors.Is(err, entity.ErrVersionConflict) {
		return apiErr(http.StatusConflict, "conflict", err.Error())
	}
	return apiErr(http.StatusUnprocessableEntity, "validation_error", err.Error())
}

func decodeJSON(body io.Reader, dst any) error {
	dec := json.NewDecoder(body)
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if m, ok := dst.(*map[string]any); ok && *m != nil {
		normalizeNumbers(*m)
	}
	return nil
}

func normalizeNumbers(m map[string]any) {
	for k, v := range m {
		switch tv := v.(type) {
		case json.Number:
			if i, err := tv.Int64(); err == nil {
				m[k] = i
			} else if f, err := tv.Float64(); err == nil {
				m[k] = f
			}
		case map[string]any:
			normalizeNumbers(tv)
		}
	}
}
