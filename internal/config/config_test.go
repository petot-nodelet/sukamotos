package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFromEnvDefaults(t *testing.T) {
	cfg, err := FromEnv(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.Env != "development" || cfg.App.Addr != ":9000" {
		t.Fatalf("app: %+v", cfg.App)
	}
	if cfg.SQLite.Path != "./data/sukamoto.db" || cfg.SQLite.CacheKB != 2000 {
		t.Fatalf("sqlite: %+v", cfg.SQLite)
	}
	if cfg.Session.Secret != "" || cfg.Session.CookieName != "sukamoto_session" || cfg.Session.Secure {
		t.Fatalf("session: %+v", cfg.Session)
	}
	if cfg.Upload.Dir != "./data/uploads" || cfg.Upload.MaxUploadMB != 8 || cfg.Upload.MaxBytes() != 8<<20 {
		t.Fatalf("upload: %+v", cfg.Upload)
	}
}

func TestFromEnvOverrides(t *testing.T) {
	env := map[string]string{
		"APP_ENV":             "test",
		"APP_ADDR":            ":9100",
		"SQLITE_PATH":         "data/app.db",
		"SQLITE_CACHE_KB":     "1234",
		"SESSION_SECRET":      "x",
		"SESSION_COOKIE_NAME": "custom_cookie",
		"UPLOAD_DIR":          "data/up",
		"MAX_UPLOAD_MB":       "12",
		"COOKIE_SECURE":       "true",
	}
	cfg, err := FromEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.Env != "test" || cfg.App.Addr != ":9100" || cfg.SQLite.CacheKB != 1234 {
		t.Fatalf("%+v", cfg)
	}
	if cfg.Session.Secret != "x" || cfg.Session.CookieName != "custom_cookie" || !cfg.Session.Secure {
		t.Fatalf("%+v", cfg.Session)
	}
	if cfg.Upload.MaxUploadMB != 12 {
		t.Fatal(cfg.Upload.MaxUploadMB)
	}
}

func TestProductionRejectsUnsafeSecret(t *testing.T) {
	secret := "short"
	_, err := FromEnv(func(k string) string {
		switch k {
		case "APP_ENV":
			return "production"
		case "SESSION_SECRET":
			return secret
		default:
			return ""
		}
	})
	if err == nil {
		t.Fatal("production menerima secret pendek")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatal("pesan error membocorkan secret")
	}

	for _, bad := range []string{"", "changeme", "password", strings.Repeat("a", 40), "please-changeme-this-secret-value"} {
		_, err := FromEnv(func(k string) string {
			switch k {
			case "APP_ENV":
				return "staging"
			case "SESSION_SECRET":
				return bad
			default:
				return ""
			}
		})
		if err == nil {
			t.Fatalf("secret tidak aman diterima: %q", bad)
		}
	}
}

func TestProductionAcceptsStrongSecret(t *testing.T) {
	cfg, err := FromEnv(func(k string) string {
		switch k {
		case "APP_ENV":
			return "production"
		case "SESSION_SECRET":
			return "0123456789abcdef0123456789abcdef"
		default:
			return ""
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Session.Secure {
		t.Fatal("cookie production harus secure secara default")
	}
	cfg, err = FromEnv(func(k string) string {
		switch k {
		case "APP_ENV":
			return "production"
		case "SESSION_SECRET":
			return "0123456789abcdef0123456789abcdef"
		case "COOKIE_SECURE":
			return "false"
		default:
			return ""
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Session.Secure {
		t.Fatal("COOKIE_SECURE=false harus bisa mematikan flag secure")
	}
}

func TestInvalidNumbers(t *testing.T) {
	cases := []map[string]string{
		{"SQLITE_CACHE_KB": "0"},
		{"SQLITE_CACHE_KB": "-1"},
		{"SQLITE_CACHE_KB": "abc"},
		{"MAX_UPLOAD_MB": "0"},
		{"UPLOAD_DIR": "/"},
		{"APP_ENV": "weird"},
		{"SESSION_COOKIE_NAME": "bad name"},
	}
	for _, env := range cases {
		_, err := FromEnv(func(k string) string { return env[k] })
		if err == nil {
			t.Fatalf("seharusnya ditolak: %+v", env)
		}
	}
}

func TestPrepareRuntimeUploadDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "uploads")
	cfg := Config{Upload: UploadConfig{Dir: dir, MaxUploadMB: 8}}
	if err := cfg.PrepareRuntime(); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o750 {
		t.Fatalf("izin upload = %o", st.Mode().Perm())
	}
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := cfg.PrepareRuntime(); err != nil {
		t.Fatal(err)
	}
	st, err = os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o750 {
		t.Fatalf("izin tidak dikunci ulang: %o", st.Mode().Perm())
	}
}

func TestLoadDotEnvDoesNotOverrideOrLeak(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	content := "# komentar\nexport APP_ADDR=\":7777\"\nSESSION_SECRET='super-secret-value'\nAPP_ENV=development\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ENV", "production")
	restore := stashEnv("APP_ADDR", "SESSION_SECRET")
	t.Cleanup(restore)

	if err := loadDotEnv(path); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("izin .env = %o", st.Mode().Perm())
	}
	if os.Getenv("APP_ENV") != "production" {
		t.Fatal("APP_ENV proses tertimpa")
	}
	if os.Getenv("APP_ADDR") != ":7777" {
		t.Fatal("APP_ADDR tidak terbaca dari .env")
	}
	if os.Getenv("SESSION_SECRET") == "" {
		t.Fatal("SESSION_SECRET tidak terbaca")
	}
}

func stashEnv(keys ...string) func() {
	type prev struct {
		ok bool
		v  string
	}
	saved := make(map[string]prev, len(keys))
	for _, k := range keys {
		v, ok := os.LookupEnv(k)
		saved[k] = prev{ok: ok, v: v}
		os.Unsetenv(k)
	}
	return func() {
		for k, p := range saved {
			if p.ok {
				os.Setenv(k, p.v)
			} else {
				os.Unsetenv(k)
			}
		}
	}
}
