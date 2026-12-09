//go:build corporate || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/tests"
)

func init() {
	pages["corporate"] = [][2]string{{"/", "Services"}, {"/services", "Web design"}, {"/services/web-design", "Web design"}, {"/cases", "Globex"}, {"/team", "Alex Morgan"}, {"/contact", "Contact"}, {"/p/about", "About"}}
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

func TestSnapshotsCorporate(t *testing.T) {
	client := tests.New(t, "corporate")
	client.Seed("database")
	snapshot(t, client, "corporate_home", "/")
	snapshot(t, client, "corporate_service", "/services/web-design")
	snapshot(t, client, "corporate_contact", "/contact")
}
