//go:build !commerce

package managed

import (
	"go.laravel.com/db"
	"go.laravel.com/routing"
)

// A build without the commerce tag (the default): no commerce tables, routes or scope, and no
// order routes in openapi.json (commerce.go is the build with the tag).

var commerceScopes []string

var commercePaths = []string{"/orders", "/orders/{id}"}

var commerceMigrations []db.Migration

func (a *api) commerceRoutes(*routing.Router) {}
