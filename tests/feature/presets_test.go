package feature_test

import (
	"testing"

	"app/internal/admin"
	"app/tests"
)

// pages lists the public pages every compiled preset must serve, with a text each must show.
// Each preset's test file (corporate_test.go, ...) adds its own entry.
var pages = map[string][][2]string{}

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
			if admin.Headless {
				client.Get("/admin/login").AssertNotFound()
			} else {
				client.Get("/admin/login").AssertOK().AssertSee("Sign in")
			}
		})
	}
}

func TestThemeToggleAndSecurityHeaders(t *testing.T) {
	client := tests.New(t, "")
	client.Get("/").AssertOK().
		AssertSee(`aria-pressed="false"`).
		AssertHeader("X-Content-Type-Options", "nosniff")
}

// Error statuses render the starter's own pages (kit primitives, tokens, the ui dictionary),
// not the framework's built-in page.
func TestBrandedErrorPages(t *testing.T) {
	client := tests.New(t, "")
	client.Get("/no-such-page").AssertNotFound().
		AssertSee(`id="error-title"`).
		AssertSee("Back to the home page").
		AssertSee("does not exist or was moved").
		AssertDontSee("laravel-error")
}
