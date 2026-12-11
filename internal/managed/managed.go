// Package managed is the BuildY managed-mode add-on: the read-only contract REST API (Codex
// v0.4.0, https://schema.buildy.tw/) under /api/v1. The starter stays SQLite-first; the API is
// mounted only when the host switched the project to its own PostgreSQL database and turned the
// add-on on (BUILDY_MANAGED=1 with a postgres:// DATABASE_URL). Otherwise no route exists and
// /api/v1/... is a plain 404.
//
// The contract is the exchange format, the starter's tables stay the storage: adapter.go maps
// posts, pages, services, cases and runtime content records to entries, categories and tags to
// terms, approved comments to comments, the pages shown in the navigation to the primary menu and
// SITE_NAME to the settings title. Phase 1 serves the public surface only: published records,
// approved comments, no drafts, no private fields, no tokens. Every record carries the site's one
// locale (BUILDY_LOCALE, default en) and version 1 until the writes phase adds a real column.
package managed

import (
	"regexp"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/internal/admin"
	"app/internal/boot"
)

const (
	// Prefix is the path of the contract API (laravel.Routes.APIPrefix).
	Prefix = "/api/v1"
	// EnvManaged turns the add-on on ("1"); the host sets it with the project's DSN.
	EnvManaged = "BUILDY_MANAGED"
	// EnvLocale is the contract locale of every record (BCP 47, default DefaultLocale).
	EnvLocale = "BUILDY_LOCALE"
	// DefaultLocale is the locale when EnvLocale is empty or not a BCP 47 tag.
	DefaultLocale = "en"
	// CodexVersion is the contract version the records follow.
	CodexVersion = "0.4.0"
)

var localeRe = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// Enabled reports whether the add-on serves: BUILDY_MANAGED=1 and a PostgreSQL DATABASE_URL.
// A SQLite project never mounts the API, whatever its environment says.
func Enabled(env *config.Env) bool {
	return strings.TrimSpace(env.String(EnvManaged, "")) == "1" && boot.Driver(env.String("DATABASE_URL", "")) == boot.Postgres
}

// Locale is the contract locale: EnvLocale when it is a BCP 47 tag, else DefaultLocale.
func Locale(env *config.Env) string {
	if l := strings.TrimSpace(env.String(EnvLocale, "")); localeRe.MatchString(l) {
		return l
	}
	return DefaultLocale
}

// Site is what the adapter needs to know about the running site.
type Site struct {
	// Name is SITE_NAME or the preset's default name (settings title, manifest name).
	Name string
	// Locale is the contract locale of every record.
	Locale string
	// Version is the starter version (manifest version).
	Version string
	// DataDir is APP_DATA_DIR: upload_media writes to its media folder (the admin's /media/<file>).
	DataDir string
	// Strict turns on version checks on writes (409 on a stale version; BUILDY_STRICT_VERSIONS=1,
	// reserved for the Extended license). Off: last write wins, every save keeps a revision.
	Strict bool
	// Kinds are the entry kinds of the running preset: any of page, post, service, case (blog: post;
	// corporate: page, service, case). Every preset's tables exist in every database, so the kinds,
	// not the tables, say what the site serves. Runtime content types are added on top.
	Kinds []string
}

// has reports whether the running preset serves entries of kind.
func (s Site) has(kind string) bool { return slices.Contains(s.Kinds, kind) }

// sources are the source tables of the running preset's kinds.
func (a *api) sources() []source {
	out := make([]source, 0, len(sources))
	for _, src := range sources {
		if a.site.has(src.kind) {
			out = append(out, src)
		}
	}
	return out
}

// EnvStrict turns on strict version checks ("1").
const EnvStrict = "BUILDY_STRICT_VERSIONS"

// StrictVersions reports BUILDY_STRICT_VERSIONS=1.
func StrictVersions(env *config.Env) bool { return strings.TrimSpace(env.String(EnvStrict, "")) == "1" }

// Register mounts the API routes, the add-on's migrations and its console commands (bootstrap
// calls it only when Enabled).
func Register(app *laravel.Registrar, s Site) {
	app.Migrations(Migrations...)
	app.Migrations(commerceMigrations...)
	app.Commands(&TokenCreateCommand{}, &TokenListCommand{}, &TokenRevokeCommand{})
	a := &api{site: s}
	// Admin saves bump the version and keep a revision too (one history for every source).
	admin.Revise = a.adminRevise
	app.API(func(route *routing.Router, _ *config.Config) { a.routes(route) })
	app.Bare(func(route *routing.Router, _ *config.Config) { a.mcpRoutes(route) })
}

// routes registers the contract routes on route (the API group under Prefix). Every route reads an
// optional Bearer token (auth): without one the public surface, with one what its scopes allow.
// Writes need the resource's :write scope.
func (a *api) routes(route *routing.Router) {
	route.Get("/manifest", auth(a.manifest)).Name("api.manifest")
	route.Get("/openapi.json", auth(a.openapi)).Name("api.openapi")
	route.Get("/mcp-tools.json", auth(a.mcpTools)).Name("api.mcp_tools")
	route.Get("/entries", auth(a.entries)).Name("api.entries")
	route.Post("/entries", require("entries:write", a.storeEntry)).Name("api.entries.store")
	route.Get("/entries/{id}", auth(a.entry)).Name("api.entries.show")
	route.Put("/entries/{id}", require("entries:write", a.putEntry)).Name("api.entries.update")
	route.Patch("/entries/{id}", require("entries:write", a.putEntry)).Name("api.entries.patch")
	route.Delete("/entries/{id}", require("entries:write", a.destroyEntry)).Name("api.entries.destroy")
	route.Get("/terms", auth(a.terms)).Name("api.terms")
	route.Post("/terms", require("terms:write", a.storeTerm)).Name("api.terms.store")
	route.Get("/terms/{id}", auth(a.term)).Name("api.terms.show")
	route.Put("/terms/{id}", require("terms:write", a.putTerm)).Name("api.terms.update")
	route.Delete("/terms/{id}", require("terms:write", a.destroyTerm)).Name("api.terms.destroy")
	route.Get("/taxonomies", auth(a.taxonomies)).Name("api.taxonomies")
	route.Get("/comments", auth(a.comments)).Name("api.comments")
	route.Get("/comments/{id}", auth(a.comment)).Name("api.comments.show")
	route.Post("/comments", require("comments:write", a.storeComment)).Name("api.comments.store")
	route.Put("/comments/{id}", require("comments:write", a.putComment)).Name("api.comments.update")
	route.Delete("/comments/{id}", require("comments:write", a.destroyComment)).Name("api.comments.destroy")
	route.Get("/menus", auth(a.menus)).Name("api.menus")
	route.Get("/menus/{id}", auth(a.menu)).Name("api.menus.show")
	route.Put("/menus/{id}", require("menus:write", a.putMenu)).Name("api.menus.update")
	route.Get("/settings", auth(a.settings)).Name("api.settings")
	route.Put("/settings", require("settings:write", a.putSettings)).Name("api.settings.update")
	route.Get("/settings/{key}", require("settings:read", a.settingKey)).Name("api.settings.key")
	route.Put("/settings/{key}", require("settings:write", a.putSettingKey)).Name("api.settings.key.update")
	route.Get("/content-types", require("types:read", a.contentTypes)).Name("api.content-types")
	route.Post("/content-types", require("types:write", a.storeContentType)).Name("api.content-types.store")
	route.Get("/content-types/{id}", require("types:read", a.showContentType)).Name("api.content-types.show")
	route.Put("/content-types/{id}", require("types:write", a.putContentType)).Name("api.content-types.update")
	route.Delete("/content-types/{id}", require("types:write", a.destroyContentType)).Name("api.content-types.destroy")
	route.Get("/dictionary", auth(a.dictionary)).Name("api.dictionary")
	route.Get("/revisions", require("revisions:read", a.revisions)).Name("api.revisions")
	route.Get("/revisions/{id}", require("revisions:read", a.revision)).Name("api.revisions.show")
	route.Post("/revisions/{id}/restore", require("entries:write", a.restore)).Name("api.revisions.restore")
	route.Get("/media", require("entries:read", a.media)).Name("api.media")
	route.Get("/graph", require("graph:read", a.graph)).Name("api.graph")
	route.Post("/media", require("media:write", a.storeMedia)).Name("api.media.store")
	route.Delete("/media/{id}", require("media:write", a.destroyMedia)).Name("api.media.destroy")
	route.Get("/users", require("users:read", a.users)).Name("api.users")
	route.Get("/users/{id}", require("users:read", a.user)).Name("api.users.show")
	route.Get("/roles", require("users:read", a.roles)).Name("api.roles")
	route.Get("/tokens", require("tokens:write", a.listTokens)).Name("api.tokens")
	route.Post("/tokens", require("tokens:write", a.createToken)).Name("api.tokens.store")
	route.Delete("/tokens/{id}", require("tokens:write", a.revokeToken)).Name("api.tokens.destroy")
	a.commerceRoutes(route)
}

// Routes registers the contract routes for s (tests and tools; Register uses the same).
func Routes(route *routing.Router, s Site) { (&api{site: s}).routes(route) }
