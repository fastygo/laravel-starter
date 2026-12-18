//go:build headless

package admin

import "go.laravel.com/routing"

// Routes is a no-op in headless builds.
func Routes(_ *routing.Router) {}
