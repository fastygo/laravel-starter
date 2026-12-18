package boot

import (
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
)

// Prepared holds the normalized CLI arguments and whether bare startup should auto-migrate+seed.
type Prepared struct {
	Args        []string
	AutoMigrate bool
}

// Prepare parses --port, --host, --data-dir into env vars and sets safe local defaults.
func Prepare(argv []string) (Prepared, error) {
	var rest []string
	for i := 1; i < len(argv); i++ {
		switch argv[i] {
		case "--port":
			if i+1 < len(argv) {
				_ = os.Setenv("SERVER_PORT", argv[i+1])
				i++
			}
		case "--host":
			if i+1 < len(argv) {
				_ = os.Setenv("SERVER_HOST", argv[i+1])
				i++
			}
		case "--data-dir":
			if i+1 < len(argv) {
				_ = os.Setenv("APP_DATA_DIR", argv[i+1])
				i++
			}
		default:
			rest = append(rest, argv[i])
		}
	}

	dir := os.Getenv("APP_DATA_DIR")
	if dir == "" {
		if _, err := os.Stat("go.mod"); err == nil {
			dir = filepath.Join("storage", "app")
		} else {
			dir = "data"
		}
	}
	_ = os.MkdirAll(dir, 0o755)

	if os.Getenv("APP_KEY") == "" {
		keyPath := filepath.Join(dir, ".app_key")
		if b, err := os.ReadFile(keyPath); err == nil && strings.TrimSpace(string(b)) != "" {
			_ = os.Setenv("APP_KEY", strings.TrimSpace(string(b)))
		} else {
			var raw [32]byte
			_, _ = rand.Read(raw[:])
			key := "base64:" + base64.StdEncoding.EncodeToString(raw[:])
			_ = os.WriteFile(keyPath, []byte(key), 0o600)
			_ = os.Setenv("APP_KEY", key)
		}
	}
	setDefault("APP_ENV", "local")
	setDefault("SESSION_DRIVER", "database")
	setDefault("CACHE_STORE", "array")
	if os.Getenv("DATABASE_URL") == "" {
		dbFile := filepath.Join(dir, "database.sqlite")
		if _, err := os.Stat(dbFile); err != nil {
			f, _ := os.Create(dbFile)
			if f != nil {
				_ = f.Close()
			}
		}
		setDefault("DB_CONNECTION", "sqlite")
		setDefault("DATABASE_URL", "sqlite://"+dbFile)
	}

	autoMigrate := false
	if len(rest) == 0 {
		rest = []string{"serve"}
		autoMigrate = !strings.EqualFold(os.Getenv("AUTO_MIGRATE"), "false")
	}
	return Prepared{Args: rest, AutoMigrate: autoMigrate}, nil
}

func setDefault(k, v string) {
	if os.Getenv(k) == "" {
		_ = os.Setenv(k, v)
	}
}
