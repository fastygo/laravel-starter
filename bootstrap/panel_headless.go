//go:build headless

package bootstrap

import (
	"go.laravel.com/routing"

	"app/internal/site"
	"app/services"
)

// panelRoutes registers nothing: a headless build has no admin panel (/admin answers 404).
func panelRoutes(*routing.Router, *services.Services, site.Preset, string) {}
