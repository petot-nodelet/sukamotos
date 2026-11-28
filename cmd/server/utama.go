package main

import (
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"sukamoto/internal/config"
	"sukamoto/internal/database"

	_ "github.com/mattn/go-sqlite3"
)

type App struct {
	Cfg       config.Config
	DB        *sql.DB
	Templates *template.Template
}

type TemplateItem struct {
	ID                int
	Code              string
	Name              string
	Category          string
	ThumbnailURL      string
	BasePrice         int
	FinalPrice        int
	BasePriceFormatted  string
	PriceFormatted    string
	DurationLabel     string
	DiscountLabel     string
	DiscountPercent   int
}

type TemplatesPageData struct {
	Title       string
	PackageID   string
	PackageName string
	Templates   []TemplateItem
}

type TemplateActionData struct {
	Title       string
	PackageID   int
	PackageName string
	Template    TemplateItem
	NextURL     string
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("gagal memuat konfigurasi: %v", err)
	}
	if err := cfg.PrepareRuntime(); err != nil {
		log.Fatalf("gagal menyiapkan direktori runtime: %v", err)
	}

	db, err := initSQLite(cfg.SQLite.Path, cfg.SQLite.CacheKB)
	if err != nil {
		log.Fatalf("gagal membuka SQLite: %v", err)
	}
	defer db.Close()

	if err := database.MigrateAndSeed(db); err != nil {
		log.Fatalf("gagal migrasi database: %v", err)
	}

	tmpl, err := template.ParseGlob("web/templates/*.html")
	if err != nil {
		log.Fatalf("gagal memuat template HTML: %v", err)
	}

	app := &App{
		Cfg:       cfg,
		DB:        db,
		Templates: tmpl,
	}

	mux := http.NewServeMux()
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))
	mux.HandleFunc("/", app.handleHome)
	mux.HandleFunc("/templates", app.handleTemplates)
	mux.HandleFunc("/template-action", app.handleTemplateAction)
	mux.HandleFunc("/health", app.handleHealth)

	srv := &http.Server{
		Addr:         cfg.App.Addr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	log.Printf("SUKAMOTO server berjalan di %s (env=%s, SQLite=%s, cache=%dKB)",
		cfg.App.Addr, cfg.App.Env, cfg.SQLite.Path, cfg.SQLite.CacheKB)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

func initSQLite(path string, cacheKB int) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}

	dsn := "file:" + path + "?_foreign_keys=on&_journal_mode=WAL&_synchronous=NORMAL&_busy_timeout=5000"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}

	// Batasi koneksi agar konsumsi memori di STB HG680P tetap rendah
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(30 * time.Minute)

	if err := db.Ping(); err != nil {
		return nil, err
	}

	cachePragma := fmt.Sprintf("PRAGMA cache_size = -%d;", cacheKB)
	pragmas := []string{
		"PRAGMA temp_store = MEMORY;",
		cachePragma,
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			return nil, err
		}
	}

	return db, nil
}

func computeTemplatePrice(pkgPrice int, priceOverride sql.NullInt64, discountPercent int) (basePrice int, finalPrice int) {
	basePrice = pkgPrice
	if priceOverride.Valid && priceOverride.Int64 > 0 {
		basePrice = int(priceOverride.Int64)
	}
	if basePrice < 0 {
		basePrice = 0
	}

	finalPrice = basePrice
	if discountPercent > 0 && discountPercent < 100 && basePrice > 0 {
		finalPrice = (basePrice * (100 - discountPercent)) / 100
	}
	return basePrice, finalPrice
}

func (a *App) handleHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if err := a.Templates.ExecuteTemplate(w, "index.html", nil); err != nil {
		log.Printf("template error (index.html): %v", err)
		http.Error(w, "Gagal merender halaman", http.StatusInternalServerError)
	}
}

func (a *App) handleTemplates(w http.ResponseWriter, r *http.Request) {
	pkgID := r.URL.Query().Get("package_id")
	if pkgID == "" {
		pkgID = "1"
	}

	var pkgName string
	var pkgPrice int
	err := a.DB.QueryRow(`SELECT name, price FROM packages WHERE id = ?`, pkgID).Scan(&pkgName, &pkgPrice)
	if err != nil {
		pkgName = "Daftar Template"
		pkgPrice = 0
	}

	rows, err := a.DB.Query(`
		SELECT id, code, name, category, COALESCE(thumbnail_url, ''), price_override, duration_days, discount_percent
		FROM templates
		WHERE package_id = ? AND is_active = 1
		ORDER BY id ASC
	`, pkgID)
	if err != nil {
		log.Printf("query templates error: %v", err)
		http.Error(w, "Gagal memuat template", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var list []TemplateItem
	for rows.Next() {
		var t TemplateItem
		var override sql.NullInt64
		var days, disc int
		if err := rows.Scan(&t.ID, &t.Code, &t.Name, &t.Category, &t.ThumbnailURL, &override, &days, &disc); err != nil {
			continue
		}

		basePrice, finalPrice := computeTemplatePrice(pkgPrice, override, disc)
		t.BasePrice = basePrice
		t.FinalPrice = finalPrice
		t.BasePriceFormatted = formatRupiah(basePrice)
		t.PriceFormatted = formatRupiah(finalPrice)
		t.DurationLabel = formatHari(days)
		t.DiscountPercent = disc
		if disc > 0 && disc < 100 {
			t.DiscountLabel = formatDiskon(disc)
		}
		list = append(list, t)
	}

	data := TemplatesPageData{
		Title:       pkgName + " | SUKA MOTO",
		PackageID:   pkgID,
		PackageName: pkgName,
		Templates:   list,
	}

	if err := a.Templates.ExecuteTemplate(w, "templates.html", data); err != nil {
		log.Printf("template error (templates.html): %v", err)
		http.Error(w, "Gagal merender halaman template", http.StatusInternalServerError)
	}
}

func (a *App) handleTemplateAction(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("id")
	tmplID, err := strconv.Atoi(idStr)
	if err != nil || tmplID <= 0 {
		http.Error(w, "Template tidak valid", http.StatusBadRequest)
		return
	}

	var t TemplateItem
	var pkgID, pkgPrice, days, disc int
	var pkgName string
	var override sql.NullInt64

	err = a.DB.QueryRow(`
		SELECT t.id, t.code, t.name, t.category, COALESCE(t.thumbnail_url, ''), t.price_override,
		       t.duration_days, t.discount_percent, p.id, p.name, p.price
		FROM templates t
		JOIN packages p ON p.id = t.package_id
		WHERE t.id = ? AND t.is_active = 1
	`, tmplID).Scan(
		&t.ID, &t.Code, &t.Name, &t.Category, &t.ThumbnailURL, &override,
		&days, &disc, &pkgID, &pkgName, &pkgPrice,
	)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("query template-action error: %v", err)
		http.Error(w, "Gagal memuat detail template", http.StatusInternalServerError)
		return
	}

	basePrice, finalPrice := computeTemplatePrice(pkgPrice, override, disc)
	t.BasePrice = basePrice
	t.FinalPrice = finalPrice
	t.BasePriceFormatted = formatRupiah(basePrice)
	t.PriceFormatted = formatRupiah(finalPrice)
	t.DurationLabel = formatHari(days)
	t.DiscountPercent = disc
	if disc > 0 && disc < 100 {
		t.DiscountLabel = formatDiskon(disc)
	}

	data := TemplateActionData{
		Title:       t.Name + " | Pilih Template",
		PackageID:   pkgID,
		PackageName: pkgName,
		Template:    t,
		NextURL:     fmt.Sprintf("/login?next=/dashboard&template_id=%d&package_id=%d", t.ID, pkgID),
	}

	if err := a.Templates.ExecuteTemplate(w, "template_action.html", data); err != nil {
		log.Printf("template error (template_action.html): %v", err)
		http.Error(w, "Gagal merender halaman pemilihan template", http.StatusInternalServerError)
	}
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"ok"}`))
}

func formatRupiah(amount int) string {
	s := strconv.Itoa(amount)
	if len(s) <= 3 {
		return "Rp " + s
	}
	var out []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, byte(c))
	}
	return "Rp " + string(out)
}

func formatHari(days int) string {
	if days <= 0 {
		days = 30
	}
	return fmt.Sprintf("%d hari", days)
}

func formatDiskon(disc int) string {
	return fmt.Sprintf("%d%%", disc)
}