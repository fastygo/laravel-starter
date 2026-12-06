//go:build blog || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"app/internal/admin"
	"app/tests"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := 0; x < 8; x++ {
		img.Set(x, x, color.RGBA{200, 30, 30, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type rpc struct {
	Result map[string]any `json:"result"`
	Error  map[string]any `json:"error"`
}

func mcpCall(t *testing.T, c *laraveltest.Client, method string, params any) rpc {
	t.Helper()
	res := c.PostJSON("/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}).AssertOK()
	return res.JSON[rpc]()
}

// toolJSON calls a tool and answers its structured content (fails on a tool error unless wantErr).
func toolJSON(t *testing.T, c *laraveltest.Client, name string, args map[string]any, wantErr bool) map[string]any {
	t.Helper()
	r := mcpCall(t, c, "tools/call", map[string]any{"name": name, "arguments": args})
	if r.Error != nil {
		t.Fatalf("%s: rpc error %v", name, r.Error)
	}
	isErr, _ := r.Result["isError"].(bool)
	if isErr != wantErr {
		t.Fatalf("%s: isError %v: %v", name, isErr, r.Result)
	}
	sc, _ := r.Result["structuredContent"].(map[string]any)
	return sc
}

func TestManagedWritesAreLastWriteWinsWithRevisions(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	editor, _ := issue(t, client, "entries:write,terms:write,media:write,revisions:read", 30)
	reader, _ := issue(t, client, "entries:read", 30)
	ed := client.WithToken(editor)

	terms := getList(t, client, "/api/v1/terms?taxonomy=category", "term")
	cat := terms.Data[0]["id"].(string)

	// Images: PNG in, public URL out; other types and oversized files are refused.
	img := ed.PostJSON("/api/v1/media", map[string]any{"filename": "cover.png", "data": base64.StdEncoding.EncodeToString(pngBytes(t)), "alt": "A cover"}).
		AssertCreated().JSON[map[string]any]()
	url := img["url"].(string)
	if !strings.HasPrefix(url, "/media/") || img["mime"] != "image/png" || !strings.Contains(img["markdown"].(string), url) {
		t.Fatalf("upload: %v", img)
	}
	client.Get(url).AssertOK().AssertHeaderContains("Content-Type", "image/png")
	ed.PostJSON("/api/v1/media", map[string]any{"data": base64.StdEncoding.EncodeToString([]byte("<svg onload=alert(1)>"))}).AssertUnsupportedMediaType()
	ed.PostJSON("/api/v1/media", map[string]any{"data": base64.StdEncoding.EncodeToString(append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 6<<20)...))}).AssertStatus(http.StatusRequestEntityTooLarge)
	listed := ed.Get("/api/v1/media?q=cover").AssertOK().JSON[map[string]any]()
	if items, _ := listed["data"].([]any); len(items) != 1 || items[0].(map[string]any)["url"] != url {
		t.Fatalf("media list: %v", listed)
	}
	client.WithToken(reader).PostJSON("/api/v1/media", map[string]any{"data": base64.StdEncoding.EncodeToString(pngBytes(t))}).AssertForbidden()

	// Create: a published post with a category, a cover and an inline image.
	body := "## Hello\n\n![A cover](" + url + ")\n\nText."
	created := ed.PostJSON("/api/v1/entries", map[string]any{"kind": "post", "title": "Hello from the API", "content": body, "status": "published",
		"terms": []map[string]any{{"taxonomy": "category", "term_id": cat}}, "metadata": map[string]any{"cover_image": map[string]any{"value": url}}}).
		AssertCreated().JSON[map[string]any]()
	assertCodex(t, "entry", created)
	id := created["id"].(string)
	if created["slug"] != "hello-from-the-api" || created["version"] != float64(1) || created["content"] != body || created["published_at"] == nil {
		t.Fatalf("created: %v", created)
	}
	client.Get("/posts/hello-from-the-api").AssertOK().AssertSee(url)
	ed.PostJSON("/api/v1/entries", map[string]any{"kind": "post", "title": "Again", "nope": 1}).AssertStatus(422)
	ed.PostJSON("/api/v1/entries", map[string]any{"kind": "post", "title": "Bad", "status": "trashed"}).AssertStatus(422)
	client.WithToken(reader).PostJSON("/api/v1/entries", map[string]any{"kind": "post", "title": "x"}).AssertForbidden()
	client.PostJSON("/api/v1/entries", map[string]any{"kind": "post", "title": "x"}).AssertUnauthorized()

	// Last write wins: a save naming an old version still goes through and bumps the version.
	v2 := ed.PutJSON("/api/v1/entries/"+id, map[string]any{"title": "Second title", "version": 1}).AssertOK().JSON[map[string]any]()
	v3 := ed.PutJSON("/api/v1/entries/"+id, map[string]any{"title": "Third title", "version": 1}).AssertOK().JSON[map[string]any]()
	if v2["version"] != float64(2) || v3["version"] != float64(3) || v3["title"] != "Third title" || v3["content"] != body {
		t.Fatalf("versions: %v %v", v2, v3)
	}

	// The site admin's save lands in the same row and history.
	if err := (admin.Source{Table: "posts"}).Update(client.Context(), id, admin.Record{"title": "Admin title"}, true); err != nil {
		t.Fatal(err)
	}
	got := ed.Get("/api/v1/entries/" + id).AssertOK().JSON[map[string]any]()
	if got["title"] != "Admin title" || got["version"] != float64(4) {
		t.Fatalf("after the admin save: %v", got)
	}
	revs := getList(t, ed, "/api/v1/revisions?entry_id="+id, "revision")
	if revs.Total != 4 || !strings.Contains(revs.Data[0]["reason"].(string), "admin") || !strings.Contains(revs.Data[3]["reason"].(string), "created") {
		t.Fatalf("revisions: %v", revs.Data)
	}
	assertCodex(t, "revision", ed.Get("/api/v1/revisions/" + revs.Data[1]["id"].(string)).AssertOK().JSON[map[string]any]())
	client.WithToken(reader).Get("/api/v1/revisions").AssertForbidden()

	// Delete keeps the last snapshot.
	ed.Delete("/api/v1/entries/" + id).AssertNoContent()
	ed.Get("/api/v1/entries/" + id).AssertNotFound()
	if revs := getList(t, ed, "/api/v1/revisions?entry_id="+id, "revision"); revs.Total != 5 {
		t.Fatalf("revisions after delete: %d", revs.Total)
	}
}

func TestManagedStrictVersionsAnswer409WithADiff(t *testing.T) {
	client := tests.NewManaged(t, "blog", laraveltest.Env(map[string]string{"BUILDY_STRICT_VERSIONS": "1"}))
	client.Seed("database")
	editor, _ := issue(t, client, "entries:write", 30)
	ed := client.WithToken(editor)
	e := ed.PostJSON("/api/v1/entries", map[string]any{"kind": "post", "title": "Strict"}).AssertCreated().JSON[map[string]any]()
	id := e["id"].(string)
	ed.PutJSON("/api/v1/entries/"+id, map[string]any{"title": "A", "version": 1}).AssertOK()
	conflict := ed.PutJSON("/api/v1/entries/"+id, map[string]any{"title": "B", "version": 1}).AssertConflict().JSON[map[string]any]()
	details, _ := conflict["details"].(map[string]any)
	diff, _ := details["diff"].(map[string]any)
	if details["current_version"] != float64(2) || diff["title"] == nil {
		t.Fatalf("409: %v", conflict)
	}
	ed.WithHeader("If-Match", `W/"1"`).PutJSON("/api/v1/entries/"+id, map[string]any{"title": "B"}).AssertConflict()
	ed.PutJSON("/api/v1/entries/"+id, map[string]any{"title": "B", "version": 2}).AssertOK()
}

func TestManagedMCPReadsAndWritesTheSameRecords(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	editor, _ := issue(t, client, "entries:write,media:write", 30)
	reader, _ := issue(t, client, "terms:read", 30)
	ed := client.WithToken(editor)

	client.PostJSON("/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}).AssertUnauthorized()
	client.Get("/mcp").AssertMethodNotAllowed()
	ed.WithHeader("Origin", "https://evil.example").PostJSON("/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}).AssertForbidden()

	init := mcpCall(t, ed, "initialize", map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "t", "version": "1"}})
	if init.Result["protocolVersion"] != "2025-03-26" || init.Result["capabilities"] == nil {
		t.Fatalf("initialize: %v", init)
	}
	ed.PostJSON("/mcp", map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}).AssertAccepted()

	names := func(c *laraveltest.Client) []string {
		var out []string
		for _, tl := range mcpCall(t, c, "tools/list", map[string]any{}).Result["tools"].([]any) {
			out = append(out, tl.(map[string]any)["name"].(string))
		}
		return out
	}
	if n := strings.Join(names(ed), ","); !strings.Contains(n, "create_entry") || !strings.Contains(n, "upload_media") || strings.Contains(n, "list_revisions") {
		t.Fatalf("editor tools: %s", n)
	}
	ro := client.WithToken(reader)
	if n := strings.Join(names(ro), ","); strings.Contains(n, "create_entry") || !strings.Contains(n, "list_entries") {
		t.Fatalf("reader tools: %s", n)
	}
	toolJSON(t, ro, "create_entry", map[string]any{"entry": map[string]any{"kind": "post", "title": "x"}}, true)

	// Same records as REST.
	viaMCP := toolJSON(t, ed, "list_entries", map[string]any{"kind": "post", "per_page": 100}, false)
	viaREST := ed.Get("/api/v1/entries?kind=post&per_page=100").AssertOK().JSON[map[string]any]()
	a, _ := json.Marshal(viaMCP)
	b, _ := json.Marshal(viaREST)
	if string(a) != string(b) {
		t.Fatalf("MCP and REST differ:\n%s\n%s", a, b)
	}

	media := toolJSON(t, ed, "upload_media", map[string]any{"filename": "x.png", "data": base64.StdEncoding.EncodeToString(pngBytes(t)), "alt": "x"}, false)
	url := media["url"].(string)
	created := toolJSON(t, ed, "create_entry", map[string]any{"entry": map[string]any{"kind": "post", "title": "Via MCP", "status": "published",
		"content": "![x](" + url + ")"}}, false)
	assertCodex(t, "entry", created)
	id := created["id"].(string)
	updated := toolJSON(t, ed, "update_entry", map[string]any{"id": id, "entry": map[string]any{"excerpt": "Short"}}, false)
	if updated["version"] != float64(2) || updated["excerpt"] != "Short" {
		t.Fatalf("update via MCP: %v", updated)
	}
	got := toolJSON(t, ed, "get_entry", map[string]any{"id": id}, false)
	rest := ed.Get("/api/v1/entries/" + id).AssertOK().JSON[map[string]any]()
	if got["version"] != rest["version"] || got["content"] != rest["content"] {
		t.Fatalf("get_entry %v vs REST %v", got, rest)
	}
	toolJSON(t, ed, "get_entry", map[string]any{"id": "01NOPE"}, true)
	client.Get("/posts/via-mcp").AssertOK().AssertSee(url)
}

func TestManagedMCPIsAbsentOnAnUnmanagedProject(t *testing.T) {
	client := tests.New(t, "")
	client.PostJSON("/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}).AssertNotFound()
}

func TestManagedContentIsTrimmedLikeTheAdminForm(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	editor, _ := issue(t, client, "entries:write", 30)
	ed := client.WithToken(editor)
	e := ed.PostJSON("/api/v1/entries", map[string]any{"kind": "post", "title": "Trim", "content": "## Hi\n\nText.\n\n", "excerpt": " Short. \n"}).
		AssertCreated().JSON[map[string]any]()
	if e["content"] != "## Hi\n\nText." || e["excerpt"] != "Short." {
		t.Fatalf("trim: %q %q", e["content"], e["excerpt"])
	}
	// The admin form saves the same bytes back: no change, and the next API read is identical.
	id := e["id"].(string)
	if err := (admin.Source{Table: "posts"}).Update(client.Context(), id, admin.Record{"body_md": "## Hi\n\nText."}, true); err != nil {
		t.Fatal(err)
	}
	if got := ed.Get("/api/v1/entries/" + id).AssertOK().JSON[map[string]any](); got["content"] != e["content"] {
		t.Fatalf("after the admin save: %q", got["content"])
	}
}
