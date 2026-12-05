package feature_test

import (
	"testing"

	"app/tests"
)

// pages lists the public pages every preset must serve, with a text each must show.
var pages = map[string][][2]string{
	"corporate": {{"/", "Services"}, {"/services", "Web design"}, {"/services/web-design", "Web design"}, {"/cases", "Globex"}, {"/team", "Alex Morgan"}, {"/contact", "Contact"}, {"/p/about", "About"}},
	"blog":      {{"/", "SQLite"}, {"/posts/sqlite-is-enough", "Comments"}, {"/categories", "Categories"}, {"/tags/go", "Tag: Go"}},
	"shop":      {{"/", "Gopher T-shirt"}, {"/products/gopher-tshirt", "Add to cart"}, {"/cart", "Your cart is empty."}},
	"crm":       {{"/", "Open pipeline"}},
	"kanban":    {{"/", "Open boards"}},
}

func TestPresetPages(t *testing.T) {
	for preset, list := range pages {
		t.Run(preset, func(t *testing.T) {
			client := tests.New(t, preset)
			client.Seed("database")
			for _, p := range list {
				client.Get(p[0]).AssertOK().AssertSee(p[1])
			}
			client.Get("/ui8kit").AssertOK().AssertSee("UI8Kit showcase").AssertSee(`data-ui8kit="theme-toggle"`)
			client.Get("/healthz").AssertOK()
			client.Get("/no-such-page").AssertNotFound()
			client.Get("/admin/login").AssertOK().AssertSee("Sign in")
		})
	}
}

func TestThemeToggleAndSecurityHeaders(t *testing.T) {
	client := tests.New(t, "corporate")
	client.Get("/").AssertOK().
		AssertSee(`aria-pressed="false"`).
		AssertHeader("X-Content-Type-Options", "nosniff")
}

func TestUnpublishedContentIsHidden(t *testing.T) {
	client := tests.New(t, "shop")
	client.Seed("database")
	client.Get("/products/nope").AssertNotFound()
	client.Get("/orders/FG-UNKNOWN").AssertNotFound()
}

// Error statuses render the starter's own pages (kit primitives, tokens, the ui dictionary),
// not the framework's built-in page.
func TestBrandedErrorPages(t *testing.T) {
	client := tests.New(t, "corporate")
	client.Get("/no-such-page").AssertNotFound().
		AssertSee(`id="error-title"`).
		AssertSee("Back to the home page").
		AssertSee("does not exist or was moved").
		AssertDontSee("laravel-error")
}
