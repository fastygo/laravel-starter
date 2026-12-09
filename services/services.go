// Package services holds the starter's own settings, read once from the environment (or .env).
package services

import (
	"context"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/internal/boot"
)

// Services are the starter settings every handler and seeder reads with [From].
type Services struct {
	// Preset is APP_PRESET: corporate, blog, shop, crm or kanban.
	Preset string
	// SiteName is SITE_NAME; empty means the preset's default name.
	SiteName string
	// AdminEmail and AdminPassword are the first admin account, created by db:seed.
	AdminEmail    string
	AdminPassword string
	// AdminEnabled is ADMIN_ENABLED (default true): false leaves the panel's routes out at run
	// time (/admin answers 404, the public header shows no Admin button); the API stays.
	AdminEnabled bool
	// AdminAuth is ADMIN_AUTH: local (passwords) or oidc (not implemented, answers 501).
	AdminAuth string
	// SeedDemo seeds the preset's demo content (SEED_DEMO, default true).
	SeedDemo bool
	// Production is APP_ENV=production.
	Production bool
	// DataDir is APP_DATA_DIR: the database, app.key, media/ and initial-admin-password.
	DataDir string
	// TrustedProxies are the reverse proxies whose X-Forwarded-* headers are trusted.
	TrustedProxies []string
	// AssetURL is ASSET_URL: an optional path prefix for CSS/JS URLs when a proxy serves the app
	// under a path (for example /p/abc), without a trailing slash. Empty at the domain root.
	AssetURL string
}

// New reads the settings.
func New(env *config.Env, app *laravel.App) Services {
	return *Read(env)
}

// Read reads the settings from env (also used before the application exists).
func Read(env *config.Env) *Services {
	var proxies []string
	for _, p := range strings.Split(env.String("TRUSTED_PROXIES", "127.0.0.1,::1"), ",") {
		if p = strings.TrimSpace(p); p != "" {
			proxies = append(proxies, p)
		}
	}
	dataDir := env.String("APP_DATA_DIR", "")
	if dataDir == "" {
		dataDir = boot.DataDir()
	}
	return &Services{
		Preset:         strings.ToLower(strings.TrimSpace(env.String("APP_PRESET", "corporate"))),
		SiteName:       strings.TrimSpace(env.String("SITE_NAME", "")),
		AssetURL:       strings.TrimRight(strings.TrimSpace(env.String("ASSET_URL", "")), "/"),
		AdminEmail:     strings.ToLower(strings.TrimSpace(env.String("ADMIN_EMAIL", "admin@example.com"))),
		AdminPassword:  env.String("ADMIN_PASSWORD", "password"),
		AdminEnabled:   env.Bool("ADMIN_ENABLED", true),
		AdminAuth:      strings.ToLower(env.String("ADMIN_AUTH", "local")),
		SeedDemo:       env.Bool("SEED_DEMO", true),
		Production:     env.String("APP_ENV", "production") == "production",
		DataDir:        dataDir,
		TrustedProxies: proxies,
	}
}

// From returns the settings of the running application.
func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
