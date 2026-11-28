package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// Open membuka SQLite dan menerapkan cache_size di setiap koneksi.
// Nilai cacheKB adalah kibibyte. SQLite memakai PRAGMA cache_size negatif
// untuk satuan KiB, dan driver meneruskan _cache_size langsung ke pragma itu.
func Open(path string, cacheKB int) (*sql.DB, error) {
	if cacheKB <= 0 {
		return nil, fmt.Errorf("SQLITE_CACHE_KB tidak valid")
	}
	if path == "" || strings.ContainsAny(path, "\r\n?") {
		return nil, fmt.Errorf("SQLITE_PATH tidak valid")
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}

	dsn := fmt.Sprintf(
		"file:%s?_foreign_keys=on&_journal_mode=WAL&_synchronous=NORMAL&_busy_timeout=5000&_cache_size=-%d",
		path, cacheKB,
	)
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(30 * time.Minute)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec("PRAGMA temp_store = MEMORY;"); err != nil {
		db.Close()
		return nil, err
	}
	if err := tightenDataFile(path); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func tightenDataFile(path string) error {
	if err := os.Chmod(path, 0o600); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("izin database: %w", err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		err := os.Chmod(path+suffix, 0o600)
		if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("izin database: %w", err)
		}
	}
	return nil
}
