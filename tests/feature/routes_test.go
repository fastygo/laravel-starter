package feature_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/web"

	"app/bootstrap"
	"app/internal/admin"
	"app/internal/managed"
	"app/internal/presets"
	"app/internal/site"
	"app/tests"
)

// public lists the routes a guest may reach; every other route must sign in first.
var public = regexp.MustCompile(`^(/admin/login|/healthz|/ui8kit|/media/\{file\}|/vendor/.*|/c/.*|/up)$`)

// guarded reports whether uri belongs to the panel or a signed-in app area.
func guarded(preset, uri string) bool {
	if public.MatchString(uri) {
		return false
	}
	if strings.HasPrefix(uri, "/admin") {
		return true
	}
	return (preset == "crm" || preset == "kanban") && (uri == "/app" || strings.HasPrefix(uri, "/app/"))
}

var param = regexp.MustCompile(`\{[^}]+\}`)

// tokenAPI reports the managed contract API (/api/v1…, /mcp): Bearer tokens, no cookie session
// and no CSRF check, by design (a browser never sends the Authorization header cross-site).
func tokenAPI(uri string) bool {
	return uri == managed.Prefix || strings.HasPrefix(uri, managed.Prefix+"/") || uri == "/mcp" || strings.HasPrefix(uri, "/mcp/")
}

// routeTable builds preset's application (with the managed API mounted when withManaged) and
// returns its routes.
func routeTable(t *testing.T, preset string, withManaged bool) []web.Route {
	t.Helper()
	t.Setenv("APP_ENV", "testing")
	t.Setenv("APP_KEY", "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	t.Setenv("APP_PRESET", preset)
	t.Setenv("APP_DATA_DIR", t.TempDir())
	t.Setenv("DATABASE_URL", "sqlite://:memory:")
	t.Setenv("SESSION_DRIVER", "memory")
	t.Setenv("CACHE_STORE", "memory")
	opts := bootstrap.Options()
	if withManaged {
		register := opts.Register
		opts.Register = func(app *laravel.Registrar) error {
			if err := register(app); err != nil {
				return err
			}
			managed.Register(app, bootstrap.ManagedSite(app.Env(), "Route guard"))
			return nil
		}
	}
	app, err := laravel.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	return app.Routes()
}

// TestRouteGuard lists the application's routes and checks that every panel and app route
// carries the auth middleware and turns a guest away (a headless build has no panel route at all).
func TestRouteGuard(t *testing.T) {
	for _, p := range site.All {
		if !presets.Compiled(p) {
			continue // not in this build (go test -tags shop, or a single-preset export)
		}
		preset := string(p)
		t.Run(preset, func(t *testing.T) {
			routes := routeTable(t, preset, false)
			client := tests.New(t, preset).WithoutRedirects()
			checked := 0
			for _, r := range routes {
				if tokenAPI(r.URI) {
					continue // TestManagedRouteGuard
				}
				if admin.Headless && strings.HasPrefix(r.URI, "/admin") {
					t.Errorf("%v %s: a panel route in a headless build", r.Methods, r.URI)
				}
				if !guarded(preset, r.URI) {
					continue
				}
				checked++
				if !slices.ContainsFunc(r.Middleware, func(m string) bool { return strings.Contains(m, "Authenticate") }) {
					t.Errorf("%v %s has no auth middleware: %v", r.Methods, r.URI, r.Middleware)
				}
				uri := param.ReplaceAllString(r.URI, "x")
				switch {
				case slices.Contains(r.Methods, "GET"):
					client.Get(uri).AssertRedirect("/admin/login")
				case slices.Contains(r.Methods, "POST"):
					if status := client.Post(uri, nil).Status; status != 302 && status != 401 {
						t.Errorf("guest POST %s answered %d", uri, status)
					}
				}
			}
			if !admin.Headless && checked < 15 {
				t.Errorf("only %d guarded routes found", checked)
			}
		})
	}
}

// TestManagedRouteGuard checks the token API with the add-on mounted: no session or CSRF
// middleware on any of its routes, and no write without a token (401).
func TestManagedRouteGuard(t *testing.T) {
	for _, p := range site.All {
		if !presets.Compiled(p) {
			continue
		}
		preset := string(p)
		t.Run(preset, func(t *testing.T) {
			routes := routeTable(t, preset, true)
			client := tests.NewManaged(t, preset)
			mounted := false
			for _, r := range routes {
				if !tokenAPI(r.URI) {
					continue
				}
				mounted = mounted || strings.HasPrefix(r.URI, managed.Prefix+"/")
				for _, m := range r.Middleware {
					if strings.Contains(m, "StartSession") || strings.Contains(m, "CSRF") {
						t.Errorf("%v %s: %s on a token route", r.Methods, r.URI, m)
					}
				}
				uri := param.ReplaceAllString(r.URI, "x")
				for _, method := range r.Methods {
					if method == "GET" || method == "HEAD" || method+" "+r.URI == "DELETE /mcp" {
						// Reads may be public (published entries, the manifest); the MCP transport's
						// DELETE (session end) is not offered and answers 405 to everyone.
						continue
					}
					var status int
					switch method {
					case "POST":
						status = client.PostJSON(uri, map[string]any{}).Status
					case "PUT":
						status = client.PutJSON(uri, map[string]any{}).Status
					case "PATCH":
						status = client.PatchJSON(uri, map[string]any{}).Status
					case "DELETE":
						status = client.DeleteJSON(uri).Status
					default:
						t.Fatalf("the route guard does not know the method %s", method)
					}
					if status != 401 {
						t.Errorf("%s %s without a token answered %d", method, uri, status)
					}
				}
			}
			if !mounted {
				t.Error("the managed API is not mounted")
			}
		})
	}
}
