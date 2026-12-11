//lint:file-ignore U1000 helpers shared by the per-preset managed tests; an exported preset keeps only its own tests
package feature_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.laravel.com/laraveltest"

	"app/internal/managed"
	"app/tests"
)

// The BuildY managed-mode API (internal/managed): absent unless the project is managed, and every
// answer valid against the Codex v0.4.0 schemas of https://schema.buildy.tw/ (testdata/codex).

var codexSchemas = []string{"entry", "term", "taxonomy", "comment", "menu", "settings", "dictionary", "manifest", "revision"}

var (
	codexOnce     sync.Once
	codexCompiled map[string]*jsonschema.Schema
	codexErr      error
)

func codex(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	codexOnce.Do(func() {
		c := jsonschema.NewCompiler()
		c.AssertFormat()
		for _, s := range codexSchemas {
			raw, err := os.ReadFile(filepath.Join("testdata", "codex", s+".schema.json"))
			if err != nil {
				codexErr = err
				return
			}
			doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
			if err != nil {
				codexErr = err
				return
			}
			if err := c.AddResource("https://schema.buildy.tw/"+s+".schema.json", doc); err != nil {
				codexErr = err
				return
			}
		}
		codexCompiled = map[string]*jsonschema.Schema{}
		for _, s := range codexSchemas {
			sch, err := c.Compile("https://schema.buildy.tw/" + s + ".schema.json")
			if err != nil {
				codexErr = err
				return
			}
			codexCompiled[s] = sch
		}
	})
	if codexErr != nil {
		t.Fatalf("codex schemas: %v", codexErr)
	}
	return codexCompiled[name]
}

// assertCodex validates one record (a JSON value) against schema name.
func assertCodex(t *testing.T, name string, record any) {
	t.Helper()
	raw, err := jsonMarshal(record)
	if err != nil {
		t.Fatal(err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if err := codex(t, name).Validate(inst); err != nil {
		t.Fatalf("%s is not a valid Codex %s: %v\n%s", name, name, err, raw)
	}
}

type listAnswer struct {
	Data    []map[string]any `json:"data"`
	Page    int              `json:"page"`
	PerPage int              `json:"per_page"`
	Total   int              `json:"total"`
}

func getList(t *testing.T, client *laraveltest.Client, path, schema string) listAnswer {
	t.Helper()
	res := client.Get(path).AssertOK().AssertHeaderContains("Content-Type", "application/json")
	ans := res.JSON[listAnswer]()
	if ans.Data == nil {
		t.Fatalf("%s: no data array: %s", path, res.Body)
	}
	for _, rec := range ans.Data {
		assertCodex(t, schema, rec)
	}
	return ans
}

func TestManagedAPIIsAbsentOnAnUnmanagedProject(t *testing.T) {
	if strings.HasPrefix(os.Getenv("TEST_DATABASE_URL"), "postgres") {
		// On PostgreSQL the switch is the env var alone; without it nothing is mounted either.
		client := tests.New(t, "")
		client.Get("/api/v1/entries").AssertNotFound()
		return
	}
	// SQLite: even BUILDY_MANAGED=1 mounts nothing (the API needs the project's PostgreSQL).
	for _, env := range []map[string]string{{}, {"BUILDY_MANAGED": "1"}} {
		client := tests.New(t, "", laraveltest.Env(env))
		for _, p := range []string{"/api/v1/entries", "/api/v1/manifest", "/api/v1/entries?kind=post", "/api/v1/openapi.json"} {
			client.Get(p).AssertNotFound()
		}
	}
}

func TestManagedDiscoveryAndSiteRecords(t *testing.T) {
	client := tests.NewManaged(t, "")
	client.Seed("database")

	manifest := client.Get("/api/v1/manifest").AssertOK().JSON[map[string]any]()
	assertCodex(t, "manifest", manifest)
	if manifest["name"] != "Managed test" {
		t.Fatalf("manifest name: %v", manifest["name"])
	}

	settings := client.Get("/api/v1/settings").AssertOK().JSON[map[string]any]()
	assertCodex(t, "settings", settings)
	if settings["title"] != "Managed test" || settings["locale"] != "en" || settings["version"] != float64(1) {
		t.Fatalf("settings: %v", settings)
	}

	dict := client.Get("/api/v1/dictionary").AssertOK().JSON[map[string]any]()
	assertCodex(t, "dictionary", dict)
	client.Get("/api/v1/dictionary?locale=ru").AssertNotFound()

	menus := client.Get("/api/v1/menus").AssertOK().JSON[struct {
		Data []map[string]any `json:"data"`
	}]()
	if len(menus.Data) != 1 {
		t.Fatalf("menus: %v", menus)
	}
	assertCodex(t, "menu", menus.Data[0])
	assertCodex(t, "menu", client.Get("/api/v1/menus/primary").AssertOK().JSON[map[string]any]())
	client.Get("/api/v1/menus/footer").AssertNotFound()

	taxes := client.Get("/api/v1/taxonomies").AssertOK().JSON[struct {
		Data []map[string]any `json:"data"`
	}]()
	for _, tx := range taxes.Data {
		assertCodex(t, "taxonomy", tx)
	}

	all := getList(t, client, "/api/v1/entries", "entry")
	for _, e := range all.Data {
		if e["status"] != "published" || e["visibility"] != "public" || e["version"] != float64(1) || e["locale"] != "en" {
			t.Fatalf("entry is not a public published v1 record: %v", e)
		}
	}
	if len(all.Data) > 0 {
		id := all.Data[0]["id"].(string)
		assertCodex(t, "entry", client.Get("/api/v1/entries/" + id).AssertOK().JSON[map[string]any]())
	}
	client.Get("/api/v1/entries/01NOTANID").AssertNotFound()
	if got := getList(t, client, "/api/v1/entries?status=draft", "entry"); len(got.Data) != 0 {
		t.Fatalf("drafts without a token: %v", got.Data)
	}
	if got := getList(t, client, "/api/v1/entries?locale=ru", "entry"); len(got.Data) != 0 {
		t.Fatalf("another locale: %v", got.Data)
	}
	page := getList(t, client, "/api/v1/entries?per_page=1&page=1", "entry")
	if page.PerPage != 1 || page.Total != all.Total || len(page.Data) > 1 {
		t.Fatalf("paging: %+v (total %d)", page, all.Total)
	}

	doc := client.Get("/api/v1/openapi.json").AssertOK().JSON[map[string]any]()
	if doc["openapi"] != "3.1.0" {
		t.Fatalf("openapi: %v", doc["openapi"])
	}
	paths, _ := doc["paths"].(map[string]any)
	for _, p := range []string{"/manifest", "/entries", "/entries/{id}", "/terms", "/taxonomies", "/comments", "/menus", "/settings", "/dictionary"} {
		if _, ok := paths[p]; !ok {
			t.Fatalf("openapi has no %s", p)
		}
	}
	// The ui8kit/contract documents: servers /api/v1, no order routes, the implemented MCP tools.
	if fmt.Sprint(doc["servers"]) != "[map[url:/api/v1]]" || (paths["/orders"] != nil) != slices.Contains(managed.Scopes, "orders:read") ||
		paths["/media"].(map[string]any)["get"].(map[string]any)["operationId"] != "listMedia" {
		t.Fatalf("openapi servers, orders, operationId: %v", doc["servers"])
	}
	tools := client.Get("/api/v1/mcp-tools.json").AssertOK().JSON[map[string]any]()
	if list, _ := tools["tools"].([]any); len(list) != len(managed.Tools()) || tools["proposed"] != nil {
		t.Fatalf("mcp-tools.json: %d tools, proposed %v", len(list), tools["proposed"] != nil)
	}
	client.WithToken("bty_nope").Get("/api/v1/mcp-tools.json").AssertUnauthorized()
	client.Get("/api/v1/nothing").AssertNotFound()
}

func TestManagedLocaleComesFromTheSwitch(t *testing.T) {
	client := tests.NewManaged(t, "", laraveltest.Env(map[string]string{"BUILDY_LOCALE": "ru"}))
	client.Seed("database")
	s := client.Get("/api/v1/settings").AssertOK().JSON[map[string]any]()
	if s["locale"] != "ru" || s["language"] != "ru" {
		t.Fatalf("settings locale: %v", s)
	}
	for _, e := range getList(t, client, "/api/v1/entries", "entry").Data {
		if e["locale"] != "ru" {
			t.Fatalf("entry locale: %v", e)
		}
	}
}

// The vendored schemas are the published ones (network; MANAGED_LIVE_SCHEMAS=1).
func TestManagedSchemasMatchTheLiveSite(t *testing.T) {
	if os.Getenv("MANAGED_LIVE_SCHEMAS") != "1" {
		t.Skip("MANAGED_LIVE_SCHEMAS=1 compares testdata/codex with https://schema.buildy.tw/")
	}
	for _, s := range codexSchemas {
		res, err := http.Get("https://schema.buildy.tw/" + s + ".schema.json")
		if err != nil {
			t.Fatal(err)
		}
		live, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("%s: %v %d", s, err, res.StatusCode)
		}
		local, err := os.ReadFile(filepath.Join("testdata", "codex", s+".schema.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(bytes.TrimSpace(live), bytes.TrimSpace(local)) {
			t.Fatalf("%s.schema.json differs from https://schema.buildy.tw/%s.schema.json", s, s)
		}
	}
}

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }

// The schema check is real: a record without its locale or with a made-up status fails.
func TestManagedCodexCheckRejectsBadRecords(t *testing.T) {
	good := map[string]any{"id": "01J", "locale": "en", "kind": "post", "status": "published", "visibility": "public",
		"slug": "a", "title": "A", "version": 1, "created_at": "2026-12-04T00:00:00Z", "updated_at": "2026-12-04T00:00:00Z"}
	assertCodex(t, "entry", good)
	for _, change := range []func(m map[string]any){
		func(m map[string]any) { delete(m, "locale") },
		func(m map[string]any) { m["status"] = "hold" },
		func(m map[string]any) { m["version"] = 0 },
		func(m map[string]any) { m["created_at"] = "yesterday" },
		func(m map[string]any) { m["body_md"] = "x" },
	} {
		bad := map[string]any{}
		for k, v := range good {
			bad[k] = v
		}
		change(bad)
		raw, _ := json.Marshal(bad)
		inst, _ := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if codex(t, "entry").Validate(inst) == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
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
