//go:build !headless

package bootstrap

import (
	"go.laravel.com/routing"

	"app/internal/admin"
	"app/internal/presets"
	"app/internal/site"
	"app/services"
)

// panelRoutes registers the admin panel of preset (the headless build tag leaves it out).
func panelRoutes(route *routing.Router, s *services.Services, preset site.Preset, name string) {
	admin.Routes(route, &admin.Handlers{
		Panel:    presets.NewPanel(preset, name),
		Settings: admin.Settings{Driver: s.AdminAuth, Production: s.Production, DataDir: s.DataDir},
	})
}
