package feature_test

// Without the panel: a headless build (go test -tags headless,corporate,blog,shop) and a full build
// with ADMIN_ENABLED=false both answer 404 on /admin…, show no Admin button, and keep the public
// site, /media/{file} and the managed API (a token still writes).

import (
	"encoding/base64"
	"io/fs"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"app/internal/admin"
	"app/internal/presets"
	"app/internal/site"
	"app/resources"
	"app/tests"
)

// dotPNG is a 1×1 PNG.
const dotPNG = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\nIDATx\x9cc\x00\x01\x00\x00\x05\x00\x01\r\n-\xb4\x00\x00\x00\x00IEND\xaeB`\x82"

// A headless build embeds no panel view (resources/views_headless.go leaves admin/ out).
func TestHeadlessEmbedsNoPanelViews(t *testing.T) {
	_, err := fs.Stat(resources.Views, "admin/login.html")
	if admin.Headless && err == nil {
		t.Error("a headless build embeds resources/views/admin")
	}
	if !admin.Headless && err != nil {
		t.Errorf("a full build lacks the panel views: %v", err)
	}
}

func TestNoPanel(t *testing.T) {
	kinds := map[site.Preset]string{site.Corporate: "page", site.Blog: "post", site.Shop: ""}
	for _, p := range []site.Preset{site.Corporate, site.Blog, site.Shop} {
		if !presets.Compiled(p) {
			continue
		}
		t.Run(string(p), func(t *testing.T) {
			var with []laraveltest.Option
			if !admin.Headless {
				// A full build with the panel switched off at run time.
				with = append(with, laraveltest.Env(map[string]string{"ADMIN_ENABLED": "false"}))
			}
			client := tests.NewManaged(t, string(p), with...)
			for _, path := range []string{"/admin", "/admin/login", "/admin/r/settings"} {
				client.Get(path).AssertNotFound()
			}
			client.Post("/admin/login", url.Values{"email": {"a@example.com"}, "password": {"x"}}).AssertNotFound()
			client.Seed("database")
			client.Get("/").AssertOK().AssertDontSee(`href="/admin"`)
			client.Get("/healthz").AssertOK()
			client.Get("/api/v1/manifest").AssertOK()
			if admin.Headless {
				// db:seed creates no first admin: there is no panel to sign in to.
				client.AssertDatabaseEmpty("admin_users")
			}

			// A token writes: an image (served by the always-on /media route) and, where the
			// preset has content entries, an entry.
			token, _ := issue(t, client, "media:write,entries:read,entries:write", 1)
			api := client.WithToken(token)
			up := api.PostJSON("/api/v1/media", map[string]any{"filename": "dot.png", "data": base64.StdEncoding.EncodeToString([]byte(dotPNG))}).
				AssertCreated().JSON[map[string]any]()
			path, _ := up["url"].(string)
			if !strings.HasPrefix(path, "/media/") {
				t.Fatalf("upload url %q", path)
			}
			client.Get(path).AssertOK()
			if kind := kinds[p]; kind != "" {
				api.PostJSON("/api/v1/entries", map[string]any{"kind": kind, "title": "Headless entry"}).AssertCreated()
			}
		})
	}
}
