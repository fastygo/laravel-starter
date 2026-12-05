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
	"app/internal/presets"
	"app/internal/site"
	"app/internal/ui8kit/blocks"
	"app/models"
	"app/resources"
	"app/services"
)

// Options are the application's options.
func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{Health: "/healthz"},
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
	handlers := &admin.Handlers{
		Panel:    presets.NewPanel(preset, name),
		Settings: admin.Settings{Driver: s.AdminAuth, Production: s.Production, DataDir: s.DataDir},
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
		admin.Routes(route, handlers)
		presets.Routes(route, preset)
	})
	return nil
}
