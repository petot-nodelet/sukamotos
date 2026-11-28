package database

import (
	"path/filepath"
	"testing"
)

func TestAdminThumbnailSurvivesRestart(t *testing.T) {
	db := openTestDB(t)
	if err := MigrateAndSeed(db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE templates SET thumbnail_url = ? WHERE code = 'S01'`, "/static/img/admin-custom.jpg"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE packages SET price = 222222 WHERE code = 'gold'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users (full_name, email, password_hash, role) VALUES ('A', 'a@example.com', 'x', 'customer')`); err != nil {
		t.Fatal(err)
	}

	if err := MigrateAndSeed(db); err != nil {
		t.Fatal(err)
	}
	if err := MigrateAndSeed(db); err != nil {
		t.Fatal(err)
	}

	var thumb string
	if err := db.QueryRow(`SELECT thumbnail_url FROM templates WHERE code = 'S01'`).Scan(&thumb); err != nil {
		t.Fatal(err)
	}
	if thumb != "/static/img/admin-custom.jpg" {
		t.Fatalf("thumbnail admin tertimpa: %s", thumb)
	}
	var price int
	if err := db.QueryRow(`SELECT price FROM packages WHERE code = 'gold'`).Scan(&price); err != nil {
		t.Fatal(err)
	}
	if price != 222222 {
		t.Fatalf("harga paket tertimpa: %d", price)
	}
	var users, templates int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&users); err != nil {
		t.Fatal(err)
	}
	if users != 1 {
		t.Fatalf("data pengguna hilang: %d", users)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM templates`).Scan(&templates); err != nil {
		t.Fatal(err)
	}
	if templates != 3 {
		t.Fatalf("seed menggandakan template: %d", templates)
	}
}

func TestEmptyThumbnailFilledWithoutClobber(t *testing.T) {
	db := openTestDB(t)
	if err := MigrateAndSeed(db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE templates SET thumbnail_url = '' WHERE code = 'S01'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE templates SET thumbnail_url = NULL WHERE code = 'S02'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE templates SET thumbnail_url = '/static/img/keep.jpg' WHERE code = 'G01'`); err != nil {
		t.Fatal(err)
	}
	if err := MigrateAndSeed(db); err != nil {
		t.Fatal(err)
	}
	assertThumb := func(code, want string) {
		t.Helper()
		var got string
		if err := db.QueryRow(`SELECT COALESCE(thumbnail_url, '') FROM templates WHERE code = ?`, code).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s thumbnail = %q, ingin %q", code, got, want)
		}
	}
	assertThumb("S01", "/static/img/floral_elegant.jpeg")
	assertThumb("S02", "/static/img/japanese-garden.png")
	assertThumb("G01", "/static/img/keep.jpg")
}

func TestSQLiteCacheAndFileMode(t *testing.T) {
	const cacheKB = 4096
	path := filepath.Join(t.TempDir(), "cache.db")
	db, err := Open(path, cacheKB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	var cache, page int
	if err := db.QueryRow(`PRAGMA cache_size`).Scan(&cache); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`PRAGMA page_size`).Scan(&page); err != nil {
		t.Fatal(err)
	}
	bytes := cache * page
	if cache < 0 {
		bytes = -cache * 1024
	}
	want := cacheKB * 1024
	if bytes < want-page || bytes > want+page {
		t.Fatalf("cache_size=%d page_size=%d (%d byte), ingin sekitar %d byte", cache, page, bytes, want)
	}

	info, err := statPerm(path)
	if err != nil {
		t.Fatal(err)
	}
	if info != 0o600 {
		t.Fatalf("izin database = %o", info)
	}
}
