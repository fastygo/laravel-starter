package feature_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
	"app/internal/entity"
	"app/internal/tokens"
)

func newClient(t *testing.T) *laraveltest.Client {
	t.Helper()
	c := laraveltest.New(t, bootstrap.Options(), laraveltest.RefreshDatabase, laraveltest.Env(map[string]string{
		"DATABASE_URL":   "sqlite:" + filepath.Join(t.TempDir(), "test.sqlite"),
		"CACHE_STORE":    "memory",
		"SESSION_DRIVER": "database",
	}))
	c.Seed("DatabaseSeeder")
	return c
}

func TestEntityV3BindAndDrift(t *testing.T) {
	c := newClient(t)
	ctx := c.Context()
	lm := entity.EmbeddedModel()

	rep, err := entity.Bind(ctx, lm)
	if err != nil {
		t.Fatalf("bind: %v", err)
	}
	if !rep.OK {
		t.Fatalf("expected bind OK, got drift: %+v", rep)
	}
	if rep.Fingerprint != "3:ce34d2f6db625210ab7b8acc4fdfc582e0b1d0e87eef3dd11f999340be3c8b7f" {
		t.Fatalf("unexpected fingerprint: %s", rep.Fingerprint)
	}

	// Simulate schema drift in _entity_meta
	if _, err := db.From(ctx).ExecContext(ctx, "UPDATE _entity_meta SET fingerprint = '3:0000000000000000000000000000000000000000000000000000000000000000' WHERE id = 1"); err != nil {
		t.Fatalf("tamper meta: %v", err)
	}
	rep2, err := entity.Bind(ctx, lm)
	if err != nil {
		t.Fatalf("bind after tamper: %v", err)
	}
	if rep2.OK {
		t.Fatalf("expected drift after fingerprint mismatch")
	}
	c.Get("/healthz").AssertStatus(http.StatusServiceUnavailable)
}

func TestEntityV3APIAndScopesAndMCP(t *testing.T) {
	c := newClient(t)
	ctx := c.Context()

	// Default agent token (collections:read, collections:write) — NO PII scopes
	_, agentRaw, err := tokens.CreateToken(ctx, "agent", nil, nil)
	if err != nil {
		t.Fatalf("create agent token: %v", err)
	}
	// Admin token with explicit PII scopes
	_, adminRaw, err := tokens.CreateToken(ctx, "admin", []string{
		"collections:read", "collections:write", "users:read", "orders:read", "tokens:write",
	}, nil)
	if err != nil {
		t.Fatalf("create admin token: %v", err)
	}

	// 1. /healthz OK
	c.Get("/healthz").AssertStatus(http.StatusOK)

	agent := c.WithToken(agentRaw)
	admin := c.WithToken(adminRaw)

	// 2. Default agent token CANNOT read /api/v1/users or /api/v1/collections/orders
	agent.Get("/api/v1/users").AssertStatus(http.StatusForbidden)
	agent.Get("/api/v1/collections/orders").AssertStatus(http.StatusForbidden)

	// 3. Explicit users:read works and NEVER leaks password_hash
	usersRes := admin.Get("/api/v1/users").AssertStatus(http.StatusOK)
	if strings.Contains(usersRes.Body, "password_hash") {
		t.Fatalf("password_hash leaked in /api/v1/users!")
	}

	// 4. CRUD + optimistic locking (versioned collection: posts)
	createRes := agent.PostJSON("/api/v1/collections/posts", map[string]any{
		"title":  "Entity v3 in Go",
		"slug":   "entity-v3-go",
		"bodyMd": "Hello from Go starter",
		"status": "draft",
	}).AssertStatus(http.StatusCreated)

	var created struct {
		Item map[string]any `json:"item"`
	}
	_ = json.Unmarshal([]byte(createRes.Body), &created)
	id, _ := created.Item["id"].(string)
	if id == "" {
		t.Fatalf("missing id in created post: %s", createRes.Body)
	}

	// Wrong If-Match version -> 409 Conflict
	agent.WithHeader("If-Match", "999").
		PatchJSON("/api/v1/collections/posts/"+id, map[string]any{"title": "Stale"}).
		AssertStatus(http.StatusConflict)

	// Matching If-Match version -> 200 OK
	agent.WithHeader("If-Match", "1").
		PatchJSON("/api/v1/collections/posts/"+id, map[string]any{"title": "Updated Go"}).
		AssertStatus(http.StatusOK)

	// 5. MCP JSON-RPC 2.0
	mcpRes := agent.PostJSON("/mcp", map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params":  map[string]any{"name": "entity_model", "arguments": map[string]any{}},
	}).AssertStatus(http.StatusOK)
	if !strings.Contains(mcpRes.Body, "3:ce34d2f6db625210ab7b8acc4fdfc582e0b1d0e87eef3dd11f999340be3c8b7f") {
		t.Fatalf("mcp entity_model missing fingerprint: %s", mcpRes.Body)
	}
}

func TestPublicSSRPages(t *testing.T) {
	c := newClient(t)
	for _, path := range []string{"/", "/blog", "/shop", "/contact", "/admin/login"} {
		c.Get(path).AssertStatus(http.StatusOK)
	}
}
