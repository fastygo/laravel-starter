// Package commands lists the starter's console commands (besides Laravel's own).
package commands

import (
	laravel "go.laravel.com"

	"app/internal/admin"
)

// All are the application's commands.
var All = []laravel.Command{
	&admin.UserCommand{},
}
