package feature_test

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/internal/admin"
	"app/tests"
)

func login(c *laraveltest.Client, email, password string) {
	c.Post("/admin/login", url.Values{"email": {email}, "password": {password}})
}

func TestAdminLogin(t *testing.T) {
	client := tests.New(t, "corporate")
	client.Seed("database")
	client.From("/admin/login").Post("/admin/login", url.Values{"email": {"admin@example.com"}, "password": {"wrong-password"}}).
		AssertRedirectBackWithErrors("email")
	client.Post("/admin/login", url.Values{"email": {"admin@example.com"}, "password": {"password"}}).
		AssertRedirect("/admin").AssertSee("Dashboard").AssertSee("New leads")
	client.Get("/admin/r/services").AssertOK().AssertSee("Web design")
	client.Get("/admin/r/services/create").AssertOK().AssertSee(`name="title"`)
	client.Get("/admin/r/pages/create").AssertOK().AssertSee("data-md-editor")
	client.Get("/admin/types").AssertOK()
	client.Get("/admin/media").AssertOK()
	client.Post("/admin/logout", nil).AssertRedirect("/admin/login")
	client.Get("/admin").AssertRedirect("/admin/login")
}

func TestAdminCreateValidateAndDelete(t *testing.T) {
	client := tests.New(t, "corporate")
	client.Seed("database")
	login(client, "admin@example.com", "password")
	client.From("/admin/r/services/create").Post("/admin/r/services", url.Values{"title": {""}}).
		AssertRedirectBackWithErrors("title")
	client.Post("/admin/r/services", url.Values{"title": {"Hosting"}, "slug": {"hosting"}, "status": {"published"}, "summary": {"We run it."}}).
		AssertRedirectContains("/admin/r/services/")
	client.AssertDatabaseHas("services", map[string]any{"slug": "hosting"})
	client.Get("/services/hosting").AssertOK().AssertSee("Hosting")
}

func TestMarkdownPreview(t *testing.T) {
	client := tests.New(t, "blog")
	client.Seed("database")
	client.PostJSON("/admin/markdown/preview", map[string]any{"markdown": "**x**"}).AssertStatus(http.StatusUnauthorized)
	login(client, "admin@example.com", "password")
	client.PostJSON("/admin/markdown/preview", map[string]any{"markdown": "**x** <script>alert(1)</script>"}).
		AssertOK().AssertJSONPath("html", "<p><strong>x</strong> &lt;script&gt;alert(1)&lt;/script&gt;</p>\n")
}

func TestEditorsCannotDeleteOrManageTypes(t *testing.T) {
	client := tests.New(t, "corporate")
	client.Seed("database")
	if _, err := admin.UpsertLocalUser(client.Context(), "ed@example.com", "Ed", "editor-password", "editor"); err != nil {
		t.Fatal(err)
	}
	login(client, "ed@example.com", "editor-password")
	client.Get("/admin").AssertOK()
	client.Get("/admin/types").AssertForbidden()
	ids := idsOf(client.Get("/admin/r/services").AssertOK().Body, "services")
	if len(ids) == 0 {
		t.Fatal("no service rows")
	}
	client.Post("/admin/r/services/"+ids[0]+"/delete", nil).AssertForbidden()
	client.Get("/admin/r/services/" + ids[0] + "/edit").AssertOK().AssertDontSee("Delete service")
}

func idsOf(body, slug string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`/admin/r/`+slug+`/([0-9A-Z]{26})/edit`).FindAllStringSubmatch(body, -1) {
		if !slices.Contains(out, m[1]) {
			out = append(out, m[1])
		}
	}
	return out
}

func TestProductionRefusesTheDefaultPassword(t *testing.T) {
	dir := t.TempDir()
	client := tests.New(t, "corporate", laraveltest.Env(map[string]string{"APP_ENV": "production", "APP_DEBUG": "false", "APP_DATA_DIR": dir, "APP_URL": "http://localhost"}))
	client.Seed("database")
	data, err := os.ReadFile(filepath.Join(dir, "initial-admin-password"))
	if err != nil {
		t.Fatalf("no generated password: %v", err)
	}
	generated := strings.TrimSpace(string(data))
	if generated == "" || strings.Contains(generated, "password") && len(generated) < 24 {
		t.Fatalf("weak generated password %q", generated)
	}
	client.WithHeader("Host", "localhost").From("http://localhost/admin/login").
		Post("http://localhost/admin/login", url.Values{"email": {"admin@example.com"}, "password": {"password"}}).
		AssertRedirectBackWithErrors()
}

func TestCSRFAndThrottle(t *testing.T) {
	client := tests.New(t, "corporate")
	client.Seed("database")
	before, err := db.Table("leads").Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.WithHeader("Sec-Fetch-Site", "cross-site").Post("/contact", url.Values{"name": {"A"}, "email": {"a@example.com"}, "message": {"Hi"}}).
		AssertStatus(419)
	for range 5 {
		client.Post("/contact", url.Values{"name": {"Ann"}, "email": {"ann@example.com"}, "message": {"Hello there"}}).AssertRedirect("/contact")
	}
	client.WithoutRedirects().Post("/contact", url.Values{"name": {"Ann"}, "email": {"ann@example.com"}, "message": {"Hello there"}}).
		AssertStatus(http.StatusTooManyRequests)
	client.AssertDatabaseCount("leads", int(before)+5)
}
