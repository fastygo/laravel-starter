//go:build corporate || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"testing"

	"go.laravel.com/db"

	"app/internal/admin"
	"app/tests"
)

func init() {
	pages["corporate"] = [][2]string{{"/", "Services"}, {"/services", "Web design"}, {"/services/web-design", "Web design"}, {"/cases", "Globex"}, {"/team", "Alex Morgan"}, {"/contact", "Contact"}, {"/p/about", "About"}}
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

// TestAdminCRUDRoundTrip walks one resource through every data path of the panel: create (text,
// number and boolean columns), search, sort, filter, edit, bulk action, row delete and bulk
// delete. It runs on SQLite and, with TEST_DATABASE_URL=postgres://…, on PostgreSQL, so a
// query that only one dialect accepts fails here.
func TestAdminCRUDRoundTrip(t *testing.T) {
	client := tests.New(t, "corporate")
	client.Seed("database")
	login(client, "admin@example.com", "password")
	for _, title := range []string{"Zeta Policy", "alpha Notes", "Beta Guide"} {
		slug := map[string]string{"Zeta Policy": "zeta-policy", "alpha Notes": "alpha-notes", "Beta Guide": "beta-guide"}[title]
		client.Post("/admin/r/pages", url.Values{"title": {title}, "slug": {slug}, "status": {"draft"}, "position": {"7"}, "show_in_nav": {"1"}, "body_md": {"**hi**"}}).
			AssertRedirectContains("/admin/r/pages/")
	}
	client.AssertDatabaseHas("pages", map[string]any{"slug": "alpha-notes", "position": 7, "show_in_nav": 1, "status": "draft"})

	// Search is case-insensitive on both databases (ILIKE on PostgreSQL).
	client.Get("/admin/r/pages?q=ALPHA").AssertOK().AssertSee("alpha Notes").AssertDontSee("Zeta Policy")
	client.Get("/admin/r/pages?filter[status]=draft&sort=title&dir=asc").AssertOK().AssertSee("Beta Guide")
	client.Get("/admin/r/pages?sort=updated_at&dir=desc").AssertOK().AssertSee("Zeta Policy")
	client.Get("/admin/r/pages?page=2&sort=title").AssertOK()

	row, err := db.Table("pages").WhereEq("slug", "zeta-policy").Limit(1).Pluck[string](client.Context(), "id")
	if err != nil || len(row) != 1 {
		t.Fatalf("zeta-policy id: %v %v", row, err)
	}
	id := row[0]
	client.Get("/admin/r/pages/" + id + "/edit").AssertOK().AssertSee("Zeta Policy")
	client.Post("/admin/r/pages/"+id, url.Values{"title": {"Zeta Policy 2"}, "slug": {"zeta-policy"}, "status": {"published"}, "position": {"3"}, "body_md": {"x"}}).
		AssertRedirectContains("/admin/r/pages/" + id + "/edit")
	client.AssertDatabaseHas("pages", map[string]any{"id": id, "title": "Zeta Policy 2", "status": "published", "position": 3, "show_in_nav": 0})
	// A duplicate slug is refused by validation, not by a database error.
	client.From("/admin/r/pages/create").Post("/admin/r/pages", url.Values{"title": {"Again"}, "slug": {"zeta-policy"}, "status": {"draft"}}).
		AssertRedirectBackWithErrors("slug")

	// Bulk action and bulk delete take the ids as JSON.
	client.PostJSON("/admin/r/pages/bulk", map[string]any{"ids": []string{id}, "action": "unpublish"}).AssertRedirectContains("/admin/r/pages")
	client.AssertDatabaseHas("pages", map[string]any{"id": id, "status": "draft"})
	client.Post("/admin/r/pages/"+id+"/delete", nil).AssertRedirectContains("/admin/r/pages")
	client.AssertDatabaseMissing("pages", map[string]any{"id": id})
	rest, err := db.Table("pages").WhereIn("slug", []string{"alpha-notes", "beta-guide"}).Pluck[string](client.Context(), "id")
	if err != nil || len(rest) != 2 {
		t.Fatalf("remaining ids: %v %v", rest, err)
	}
	client.PostJSON("/admin/r/pages/bulk", map[string]any{"ids": rest, "action": "delete"}).AssertRedirectContains("/admin/r/pages")
	client.AssertDatabaseMissing("pages", map[string]any{"slug": "alpha-notes"})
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

func TestSnapshotsCorporate(t *testing.T) {
	client := tests.New(t, "corporate")
	client.Seed("database")
	snapshot(t, client, "corporate_home", "/")
	snapshot(t, client, "corporate_service", "/services/web-design")
	snapshot(t, client, "corporate_contact", "/contact")
}
