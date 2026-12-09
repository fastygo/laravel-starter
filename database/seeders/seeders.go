// Package seeders seeds the first admin account and the running preset's demo data.
package seeders

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"os"
	"path/filepath"

	laravel "go.laravel.com"

	"app/internal/admin"
	"app/internal/boot"
	"app/internal/presets"
	"app/internal/site"
	"app/services"
)

// All are the seeders db:seed runs.
var All = []laravel.Seeder{
	{Name: "database", Run: Database, WithoutEvents: true},
}

// Database is `site db:seed`: the first admin account, then the preset's demo data. Safe to
// run again.
//
// In production (APP_ENV=production) the built-in default password is never used: when
// ADMIN_PASSWORD is unset, "password" or shorter than 12 characters, the first admin gets a
// random password, written to $APP_DATA_DIR/initial-admin-password (mode 0600) instead of the
// log. Change it with `site admin:user <email>` and delete the file.
func Database(ctx context.Context) error {
	s := services.From(ctx)
	// A headless build has no panel to sign in to: no first admin (`site admin:user` still
	// creates one for a later full build of the same database).
	has, err := site.HasRows(ctx, "admin_users")
	if err != nil {
		return err
	}
	if !has && !admin.Headless {
		password := s.AdminPassword
		if s.Production && !admin.StrongEnough(password) {
			if password, err = generatedAdminPassword(s.DataDir, s.AdminEmail); err != nil {
				return err
			}
		}
		if _, err := admin.UpsertLocalUser(ctx, s.AdminEmail, "Admin", password, "admin"); err != nil {
			return err
		}
	}
	if !s.SeedDemo {
		return nil
	}
	p, err := site.ParsePreset(s.Preset)
	if err != nil {
		return err
	}
	parts, err := presets.Get(p)
	if err != nil {
		return err
	}
	return parts.Seed(ctx)
}

// generatedAdminPassword makes a random first-admin password and saves it next to the
// database for the operator to read once.
func generatedAdminPassword(dir, email string) (string, error) {
	password, err := RandomPassword(24)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "initial-admin-password")
	if err := boot.WritePrivate(path, email+"\n"+password+"\n"); err != nil {
		return "", fmt.Errorf("could not write %s: %w", path, err)
	}
	fmt.Fprintf(os.Stderr, "ADMIN_PASSWORD is not set to a strong value, so the first admin %s got a random "+
		"password. Read it from %s (owner-only), then change it with `site admin:user %s` and delete the file.\n", email, path, email)
	return password, nil
}

// alphabet has no look-alike characters (0 O 1 l I).
const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// RandomPassword returns n characters from alphabet, each equally likely (crypto/rand).
func RandomPassword(n int) (string, error) {
	out := make([]byte, n)
	limit := big.NewInt(int64(len(alphabet)))
	for i := range out {
		k, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", fmt.Errorf("no random source: %w", err)
		}
		out[i] = alphabet[k.Int64()]
	}
	return string(out), nil
}
