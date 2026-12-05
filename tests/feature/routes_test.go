package feature_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"

	"app/bootstrap"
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

// TestRouteGuard lists the application's routes and checks that every panel and app route
// carries the auth middleware and turns a guest away.
func TestRouteGuard(t *testing.T) {
	for _, p := range site.All {
		if !presets.Compiled(p) {
			continue // not in this build (go test -tags shop, or a single-preset export)
		}
		preset := string(p)
		t.Run(preset, func(t *testing.T) {
			t.Setenv("APP_ENV", "testing")
			t.Setenv("APP_KEY", "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
			t.Setenv("APP_PRESET", preset)
			t.Setenv("APP_DATA_DIR", t.TempDir())
			t.Setenv("DATABASE_URL", "sqlite://:memory:")
			t.Setenv("SESSION_DRIVER", "memory")
			t.Setenv("CACHE_STORE", "memory")
			app, err := laravel.New(bootstrap.Options())
			if err != nil {
				t.Fatal(err)
			}
			defer app.Close()
			client := tests.New(t, preset).WithoutRedirects()
			checked := 0
			for _, r := range app.Routes() {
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
			if checked < 15 {
				t.Errorf("only %d guarded routes found", checked)
			}
		})
	}
}
