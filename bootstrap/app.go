// Package bootstrap configures the Laravel Go application.
package bootstrap

import (
	"context"
	"html/template"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"app/commands"
	"app/database/migrations"
	"app/database/seeders"
	"app/internal/admin"
	"app/internal/managed"
	"app/internal/presets"
	"app/internal/site"
	"app/internal/ui8kit/blocks"
	"app/internal/version"
	"app/models"
	"app/resources"
	"app/services"
)

// Options are the application's options.
func Options() laravel.Options {
	return laravel.Options{
		// /api/v1 is the BuildY managed-mode API: its routes exist only on a managed project (register).
		Routes: laravel.Routes{Health: "/healthz", APIPrefix: managed.Prefix},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Global.Prepend(middleware.SecurityHeaders{})
			m.Web.Append(auth.Session[models.AdminUser]{})
		},
		Users: []laravel.UserProvider{laravel.Users[models.AdminUser](models.AdminUsers{})},
		Views: resources.Views,
		// The kit's functions exactly (ui8kit_render, ui8kit_block, ...); the app's own helpers
		// are added in Register through app.ViewFuncs.
		ViewFuncs: func(ctx context.Context) template.FuncMap { return blocks.Funcs() },

		// SQLite is the default; DATABASE_URL=postgres://… switches to PostgreSQL (both drivers are
		// pure Go, so one binary serves either).
		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver},
		Migrations: migrations.All,
		Seeders:    seeders.All,
		Commands:   commands.All,

		// DB_CONNECTION is checked against DATABASE_URL in boot.Prepare; the URL's scheme picks the
		// driver, so the framework's named-connection lookup is not used.
		Configure: func(cfg *config.Config, env *config.Env) { cfg.Database.Default = "" },
		Services:  laravel.BuildServices(services.New),
		Register:  register,
	}
}

func register(app *laravel.Registrar) error {
	s := services.Read(app.Env())
	preset, err := site.ParsePreset(s.Preset)
	if err != nil {
		return err
	}
	if _, err := presets.Get(preset); err != nil {
		return err
	}
	name := s.SiteName
	if name == "" {
		name = preset.DefaultName()
	}
	app.Middleware(func(m *laravel.Middleware) { m.Proxies = s.TrustedProxies })
	app.Assets("ui8kit", resources.Assets)
	app.Assets("ui", resources.Public)
	app.ViewFuncs(site.Funcs)
	// asset_path / ui_asset: root-relative asset URLs, prefixed with ASSET_URL when it is set.
	app.ViewFuncs(func(context.Context) template.FuncMap {
		return template.FuncMap{
			"asset_path": func(namespace, file string) string { return resources.AssetPath(s.AssetURL, namespace, file) },
			"ui_asset":   func(file string) string { return resources.UIAsset(s.AssetURL, file) },
		}
	})
	app.Web(func(route *routing.Router, cfg *config.Config) {
		// /media/{file} is always served; the panel only when ADMIN_ENABLED is not false (and never
		// in a headless build: panelRoutes is empty there).
		admin.SupportRoutes(route, s.DataDir)
		if s.AdminEnabled {
			panelRoutes(route, s, preset, name)
		}
		presets.Routes(route, preset)
	})
	// The BuildY managed-mode add-on (internal/managed): the read-only contract API, only when the
	// host switched this project to PostgreSQL and set BUILDY_MANAGED=1.
	if managed.Enabled(app.Env()) {
		managed.Register(app, ManagedSite(app.Env(), name))
	}
	return nil
}

// ManagedSite is what the managed-mode API knows about this site.
func ManagedSite(env *config.Env, name string) managed.Site {
	return managed.Site{Name: name, Locale: managed.Locale(env), Version: version.Version, DataDir: services.Read(env).DataDir,
		Strict: managed.StrictVersions(env), Kinds: managedKinds(services.Read(env).Preset)}
}

// managedKinds are the entry kinds the managed API serves for the preset (crates: managed_site).
func managedKinds(preset string) []string {
	p, _ := site.ParsePreset(preset)
	switch p {
	case site.Blog:
		return []string{"post"}
	case site.Corporate:
		return []string{"page", "service", "case"}
	}
	return nil
}
