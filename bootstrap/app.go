package bootstrap

import (
	"context"
	"html/template"
	"os"
	"strings"

	laravel "go.laravel.com"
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
	"app/internal/api"
	"app/internal/ui8kit/blocks"
	"app/internal/web"
	"app/resources"
)

// Options configures the Laravel Go Entity v3 starter application.
func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{APIPrefix: ""},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Global.Prepend(middleware.SecurityHeaders{})
		},
		Views:      resources.Views,
		ViewFuncs:  func(_ context.Context) template.FuncMap { return blocks.Funcs() },
		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver},
		Migrations: migrations.All,
		Seeders:    seeders.All,
		Commands:   commands.All,
		Configure:  func(cfg *config.Config, _ *config.Env) { cfg.Database.Default = "" },
		Register:   register,
	}
}

func register(app *laravel.Registrar) error {
	assetURL := os.Getenv("ASSET_URL")
	adminEnabled := !strings.EqualFold(os.Getenv("ADMIN_ENABLED"), "false")

	app.Assets("ui8kit", resources.Assets)
	app.Assets("ui", resources.Public)
	app.ViewFuncs(web.Funcs)
	app.ViewFuncs(func(context.Context) template.FuncMap {
		return template.FuncMap{
			"asset_path": func(namespace, file string) string { return resources.AssetPath(assetURL, namespace, file) },
			"ui_asset":   func(file string) string { return resources.UIAsset(assetURL, file) },
		}
	})
	app.Bare(func(route *routing.Router, _ *config.Config) {
		api.Routes(route)
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		web.Routes(route)
		if adminEnabled {
			admin.Routes(route)
		}
	})
	return nil
}
