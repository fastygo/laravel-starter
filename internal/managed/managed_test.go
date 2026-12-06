package managed

import (
	"testing"

	"go.laravel.com/config"
)

func env(vars map[string]string) *config.Env { return config.NewEnv(vars) }

func TestEnabledNeedsTheFlagAndPostgres(t *testing.T) {
	for _, c := range []struct {
		vars map[string]string
		want bool
	}{
		{map[string]string{}, false},
		{map[string]string{"BUILDY_MANAGED": "1"}, false},
		{map[string]string{"BUILDY_MANAGED": "1", "DATABASE_URL": "sqlite:///tmp/x.sqlite"}, false},
		{map[string]string{"DATABASE_URL": "postgres://u@127.0.0.1/p_x"}, false},
		{map[string]string{"BUILDY_MANAGED": "true", "DATABASE_URL": "postgres://u@127.0.0.1/p_x"}, false},
		{map[string]string{"BUILDY_MANAGED": "1", "DATABASE_URL": "postgres://u@127.0.0.1/p_x"}, true},
		{map[string]string{"BUILDY_MANAGED": "1", "DATABASE_URL": "postgresql://u@127.0.0.1/p_x"}, true},
	} {
		if got := Enabled(env(c.vars)); got != c.want {
			t.Errorf("Enabled(%v) = %v, want %v", c.vars, got, c.want)
		}
	}
}

func TestLocaleIsABCP47TagOrEnglish(t *testing.T) {
	for in, want := range map[string]string{"": "en", "ru": "ru", "en-US": "en-US", "RU": "en", "ru_RU": "en", "x": "en"} {
		if got := Locale(env(map[string]string{"BUILDY_LOCALE": in})); got != want {
			t.Errorf("Locale(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStampIsRFC3339(t *testing.T) {
	for in, want := range map[string]string{"2026-12-04T10:00:00Z": "2026-12-04T10:00:00Z", "2026-12-04 10:00:00": "2026-12-04T10:00:00Z",
		"2026-12-04": "2026-12-04T00:00:00Z", "2026-12-04T13:00:00+03:00": "2026-12-04T10:00:00Z", "soon": "", "": ""} {
		if got := stamp(in); got != want {
			t.Errorf("stamp(%q) = %q, want %q", in, got, want)
		}
	}
}
