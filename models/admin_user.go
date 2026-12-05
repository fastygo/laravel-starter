// Package models holds the application's models.
package models

import (
	"context"

	"go.laravel.com/auth"
)

// AdminUser is a panel account (table admin_users). Roles: admin (everything), editor (no
// deletes, no content types). Timestamps are ISO-8601 text, like every starter table.
type AdminUser struct {
	ID            string  `json:"id" db:",ulid"`
	Email         string  `json:"email"`
	Name          string  `json:"name"`
	Role          string  `json:"role"`
	Provider      string  `json:"provider"`
	ExternalID    *string `json:"external_id"`
	Password      string  `json:"-"`
	RememberToken *string `json:"-"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
}

// CurrentAdmin is the signed-in admin, or nil.
func CurrentAdmin(ctx context.Context) *AdminUser {
	return auth.User[AdminUser](ctx)
}
