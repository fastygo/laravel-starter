package feature_test

// Embedded UI assets are served at /vendor/ui/… (scripts) and /vendor/ui8kit/… (the UI8Kit
// stylesheet), and templates link them with a root-relative path (asset_path / ui_asset), never
// an absolute URL with the request host. The Rust twin pins the same in tests/assets.rs.

import (
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

// assertNoAbsoluteAssetURLs checks that every href/src on <link> and <script> is root-relative
// (or prefixed), never a full http:// URL to the application host.
func assertNoAbsoluteAssetURLs(t *testing.T, html string) {
	t.Helper()
	lower := strings.ToLower(html)
	for _, tag := range []string{"<link ", "<script "} {
		rest := lower
		for {
			start := strings.Index(rest, tag)
			if start < 0 {
				break
			}
			chunk := rest[start:]
			end := strings.Index(chunk, ">")
			if end < 0 {
				end = len(chunk)
			}
			if tagHTML := chunk[:end]; strings.Contains(tagHTML, "http://") || strings.Contains(tagHTML, "https://") {
				t.Errorf("asset tag must not use an absolute URL: %s", tagHTML)
			}
			rest = chunk[len(tag):]
		}
	}
}

func TestPagesLinkRootRelativeUIAssets(t *testing.T) {
	html := tests.New(t, "").Get("/").AssertOK().
		AssertSee(`href="/vendor/ui8kit/ui8kit.css?id=`).
		AssertSee(`src="/vendor/ui/ui.js?id=`).
		AssertSee(`src="/vendor/ui/theme.js?id=`).Body
	assertNoAbsoluteAssetURLs(t, html)
}

func TestUI8KitShowcaseRendersRegistryBlocks(t *testing.T) {
	tests.New(t, "").Get("/ui8kit").AssertOK().
		AssertSee(`data-ui8kit="theme-toggle"`).
		AssertSee(`aria-pressed="false"`).
		AssertSee("Build the page, keep the content").
		AssertSee("Plans for every team")
}

func TestUIStylesheetIsServed(t *testing.T) {
	client := tests.New(t, "")
	page := client.Get("/").AssertOK().Body
	_, after, _ := strings.Cut(page, `rel="stylesheet" href="`)
	href, _, _ := strings.Cut(after, `"`)
	if !strings.HasPrefix(href, "/vendor/ui8kit/ui8kit.css?id=") {
		t.Fatalf("unexpected stylesheet href: %q", href)
	}
	client.Get(href).AssertOK().AssertHeaderContains("Content-Type", "text/css")
}

func TestAssetURLPrefixesStylesheetAndScript(t *testing.T) {
	client := tests.New(t, "", laraveltest.Env(map[string]string{"ASSET_URL": "/p/abc/"}))
	html := client.Get("/").AssertOK().
		AssertSee(`href="/p/abc/vendor/ui8kit/ui8kit.css?id=`).
		AssertSee(`src="/p/abc/vendor/ui/ui.js?id=`).Body
	assertNoAbsoluteAssetURLs(t, html)
	// The application still serves assets at the un-prefixed path; the proxy strips ASSET_URL.
	client.Get("/vendor/ui8kit/ui8kit.css").AssertOK().AssertHeaderContains("Content-Type", "text/css")
}
