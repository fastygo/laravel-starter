// Package tests builds the test client: an in-memory SQLite database per client, migrated.
// TEST_DATABASE_URL=postgres://… runs the same tests on PostgreSQL instead (the framework derives
// numbered copies such as site_test_1 beside that database, so the user needs CREATEDB).
package tests

import (
	"cmp"
	"os"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
	"app/internal/managed"
	"app/internal/presets"
)

// New returns a test client for preset (the first compiled preset when empty, like the Rust
// twin's app::testing::configure()).
func New(t testing.TB, preset string, with ...laraveltest.Option) *laraveltest.Client {
	return newWith(t, bootstrap.Options(), preset, with...)
}

// NewManaged is New with the BuildY managed-mode API mounted (BUILDY_MANAGED=1, SITE_NAME
// "Managed test"). On PostgreSQL (TEST_DATABASE_URL) the starter mounts it itself, as on a switched
// project; on SQLite, where the starter never mounts it, the test mounts it so the adapter is tested
// on both engines.
func NewManaged(t testing.TB, preset string, with ...laraveltest.Option) *laraveltest.Client {
	opts := bootstrap.Options()
	register := opts.Register
	opts.Register = func(app *laravel.Registrar) error {
		if err := register(app); err != nil {
			return err
		}
		if !managed.Enabled(app.Env()) {
			managed.Register(app, bootstrap.ManagedSite(app.Env(), app.Env().String("SITE_NAME", "")))
		}
		return nil
	}
	env := map[string]string{"BUILDY_MANAGED": "1", "SITE_NAME": "Managed test"}
	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		// laraveltest migrates a given database once per URL; a distinct URL for the same database
		// makes it run the add-on's migrations too, whichever client comes first.
		sep := "?"
		if strings.Contains(url, "?") {
			sep = "&"
		}
		env["DATABASE_URL"] = url + sep + "application_name=managed_tests"
	}
	with = append([]laraveltest.Option{laraveltest.Env(env)}, with...)
	return newWith(t, opts, preset, with...)
}

func newWith(t testing.TB, opts laravel.Options, preset string, with ...laraveltest.Option) *laraveltest.Client {
	if preset == "" {
		preset = string(presets.First())
	}
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":          "testing",
			"APP_DEBUG":        "true",
			"APP_KEY":          "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
			"APP_PRESET":       preset,
			"APP_DATA_DIR":     t.TempDir(),
			"BCRYPT_ROUNDS":    "4",
			"CACHE_STORE":      "memory",
			"MAIL_MAILER":      "log",
			"QUEUE_CONNECTION": "sync",
			"SESSION_DRIVER":   "memory",
			"DATABASE_URL":     cmp.Or(os.Getenv("TEST_DATABASE_URL"), "sqlite://:memory:"),
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, opts, with...)
}
