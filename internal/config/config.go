package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

const (
	defaultAddr         = ":9000"
	defaultSQLitePath   = "./data/sukamoto.db"
	defaultCacheKB      = 2000
	defaultCookieName   = "sukamoto_session"
	defaultUploadDir    = "./data/uploads"
	defaultMaxUploadMB  = 8
	minProductionSecret = 32
	maxCacheKB          = 1 << 20 // 1 GiB, expressed in KiB
	maxUploadMB         = 100
)

// Config adalah konfigurasi proses. Nilai sensitif tidak punya default production.
type Config struct {
	App     AppConfig
	SQLite  SQLiteConfig
	Session SessionConfig
	Upload  UploadConfig
}

type AppConfig struct {
	Env  string
	Addr string
}

type SQLiteConfig struct {
	Path    string
	CacheKB int
}

type SessionConfig struct {
	Secret     string
	CookieName string
	// Secure mengikuti perilaku lama: COOKIE_SECURE=true, atau kosong saat APP_ENV=production.
	Secure bool
}

type UploadConfig struct {
	Dir         string
	MaxUploadMB int
}

func (u UploadConfig) MaxBytes() int64 {
	return int64(u.MaxUploadMB) << 20
}

// Load membaca .env bila ada (tanpa menimpa environment yang sudah disetel),
// mengunci izin file tersebut, lalu memvalidasi konfigurasi.
func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return Config{}, err
	}
	return FromEnv(os.Getenv)
}

// FromEnv membangun konfigurasi dari fungsi pembacaan environment.
// getenv yang mengembalikan string kosong dianggap tidak disetel.
func FromEnv(getenv func(string) string) (Config, error) {
	if getenv == nil {
		return Config{}, errors.New("pembaca environment kosong")
	}

	env := strings.ToLower(strings.TrimSpace(getenv("APP_ENV")))
	if env == "" {
		env = "development"
	}

	addr := strings.TrimSpace(getenv("APP_ADDR"))
	if addr == "" {
		addr = defaultAddr
	}

	sqlitePath := strings.TrimSpace(getenv("SQLITE_PATH"))
	if sqlitePath == "" {
		sqlitePath = defaultSQLitePath
	}

	cacheKB, err := envInt(getenv, "SQLITE_CACHE_KB", defaultCacheKB)
	if err != nil {
		return Config{}, err
	}

	uploadDir := strings.TrimSpace(getenv("UPLOAD_DIR"))
	if uploadDir == "" {
		uploadDir = defaultUploadDir
	}

	maxUpload, err := envInt(getenv, "MAX_UPLOAD_MB", defaultMaxUploadMB)
	if err != nil {
		return Config{}, err
	}

	cookieName := strings.TrimSpace(getenv("SESSION_COOKIE_NAME"))
	if cookieName == "" {
		cookieName = defaultCookieName
	}

	secret := strings.TrimSpace(getenv("SESSION_SECRET"))
	cookieSecureEnv := getenv("COOKIE_SECURE")
	secure := cookieSecureEnv == "true" || (cookieSecureEnv == "" && (env == "production" || env == "prod"))

	cfg := Config{
		App:     AppConfig{Env: env, Addr: addr},
		SQLite:  SQLiteConfig{Path: sqlitePath, CacheKB: cacheKB},
		Session: SessionConfig{Secret: secret, CookieName: cookieName, Secure: secure},
		Upload:  UploadConfig{Dir: uploadDir, MaxUploadMB: maxUpload},
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate menolak konfigurasi yang tidak aman atau tidak bisa dipakai.
// Pesan error tidak pernah menyertakan nilai secret.
func (c Config) Validate() error {
	switch c.App.Env {
	case "development", "test", "production", "prod", "staging":
	default:
		return fmt.Errorf("APP_ENV tidak dikenal")
	}
	if c.App.Addr == "" || strings.ContainsAny(c.App.Addr, " \r\n") {
		return errors.New("APP_ADDR tidak valid")
	}
	if c.SQLite.Path == "" || strings.ContainsAny(c.SQLite.Path, "\r\n?") {
		return errors.New("SQLITE_PATH tidak valid")
	}
	if c.SQLite.CacheKB <= 0 || c.SQLite.CacheKB > maxCacheKB {
		return errors.New("SQLITE_CACHE_KB tidak valid")
	}
	if !validCookieName(c.Session.CookieName) {
		return errors.New("SESSION_COOKIE_NAME tidak valid")
	}
	cleanUpload := filepath.Clean(c.Upload.Dir)
	if c.Upload.Dir == "" || cleanUpload == "." || cleanUpload == string(filepath.Separator) || strings.ContainsAny(c.Upload.Dir, "\r\n") {
		return errors.New("UPLOAD_DIR tidak valid")
	}
	if c.Upload.MaxUploadMB <= 0 || c.Upload.MaxUploadMB > maxUploadMB {
		return errors.New("MAX_UPLOAD_MB tidak valid")
	}
	if c.productionLike() && insecureSecret(c.Session.Secret) {
		return errors.New("SESSION_SECRET kosong atau tidak aman untuk environment ini")
	}
	if strings.ContainsAny(c.Session.Secret, "\r\n") {
		return errors.New("SESSION_SECRET tidak valid")
	}
	return nil
}

func (c Config) productionLike() bool {
	switch c.App.Env {
	case "development", "test":
		return false
	default:
		return true
	}
}

// PrepareRuntime membuat direktori upload dan mengunci izinnya.
func (c Config) PrepareRuntime() error {
	dir := filepath.Clean(c.Upload.Dir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("direktori upload: %w", err)
	}
	if err := os.Chmod(dir, 0o750); err != nil {
		return fmt.Errorf("izin direktori upload: %w", err)
	}
	return nil
}

func envInt(getenv func(string) string, key string, fallback int) (int, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s tidak valid", key)
	}
	return n, nil
}

func validCookieName(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func insecureSecret(secret string) bool {
	if len(secret) < minProductionSecret {
		return true
	}
	low := strings.ToLower(secret)
	switch low {
	case "secret", "changeme", "change-me", "change_me", "password", "sukamoto",
		"session", "session_secret", "session-secret", "dev", "development", "test",
		"admin", "your-secret", "your-secret-here", "replace-me", "placeholder",
		"changeme-please-replace-this-secret":
		return true
	}
	if strings.Contains(low, "changeme") || strings.Contains(low, "replace-me") || strings.Contains(low, "your-secret") {
		return true
	}
	allSame := true
	for i := 1; i < len(secret); i++ {
		if secret[i] != secret[0] {
			allSame = false
			break
		}
	}
	return allSame
}

// loadDotEnv mengisi environment dari file KEY=VALUE.
// Variabel yang sudah ada di proses tidak ditimpa. Isi file tidak dicatat ke log.
func loadDotEnv(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("membaca .env: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("izin .env: %w", err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if !validEnvKey(key) {
			continue
		}
		val = strings.TrimSpace(val)
		if len(val) >= 2 {
			if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		if err := os.Setenv(key, val); err != nil {
			return fmt.Errorf("menyetel environment: %w", err)
		}
	}
	return nil
}

func validEnvKey(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '_' || unicode.IsLetter(r) || (i > 0 && unicode.IsDigit(r)) {
			continue
		}
		return false
	}
	return true
}
