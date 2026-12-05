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

	"go.laravel.com/laraveltest"

	"app/tests"
)

func login(c *laraveltest.Client, email, password string) {
	c.Post("/admin/login", url.Values{"email": {email}, "password": {password}})
}

func TestMarkdownPreview(t *testing.T) {
	client := tests.New(t, "")
	client.Seed("database")
	client.PostJSON("/admin/markdown/preview", map[string]any{"markdown": "**x**"}).AssertStatus(http.StatusUnauthorized)
	login(client, "admin@example.com", "password")
	client.PostJSON("/admin/markdown/preview", map[string]any{"markdown": "**x** <script>alert(1)</script>"}).
		AssertOK().AssertJSONPath("html", "<p><strong>x</strong> &lt;script&gt;alert(1)&lt;/script&gt;</p>\n")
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
	client := tests.New(t, "", laraveltest.Env(map[string]string{"APP_ENV": "production", "APP_DEBUG": "false", "APP_DATA_DIR": dir, "APP_URL": "http://localhost"}))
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
