package main

import (
	"html/template"
	"log"
	"net/http"
	"os"
	"time"

	"sukamoto/internal/config"
	"sukamoto/internal/database"
	"sukamoto/internal/handlers"
	"sukamoto/internal/middleware"
	"sukamoto/internal/repository"
	"sukamoto/internal/services"
)

func main() {
	// 1. Load konfigurasi
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("konfigurasi tidak valid: %v", err)
	}
	if err := cfg.PrepareRuntime(); err != nil {
		log.Fatalf("runtime: %v", err)
	}

	// 2. Inisialisasi SQLite (menggunakan optimasi dari utama.go)
	db, err := database.Open(cfg.SQLite.Path, cfg.SQLite.CacheKB)
	if err != nil {
		log.Fatalf("gagal membuka SQLite: %v", err)
	}
	defer db.Close()

	if err := database.MigrateAndSeed(db); err != nil {
		log.Fatalf("gagal migrasi database: %v", err)
	}

	// 3. Load template HTML
	tmpl, err := template.ParseGlob("web/templates/*.html")
	if err != nil {
		log.Fatalf("gagal memuat template HTML: %v", err)
	}

	// 4. Setup repository & services
	repo := repository.New(db)
	auth := &services.Auth{Repo: repo}

	if err := auth.EnsureAdmin(os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_PASSWORD")); err != nil {
		log.Fatalf("gagal membuat admin awal: %v", err)
	}

	// 5. Background job: purge session expired
	go func() {
		for range time.Tick(time.Hour) {
			if err := repo.PurgeExpired(); err != nil {
				log.Printf("purge session: %v", err)
			}
		}
	}()

	// 6. Setup handler
	h := &handlers.Handler{
		Auth:           auth,
		Repo:           repo,
		Tpl:            tmpl,
		SecureCookie:   cfg.Session.Secure,
		SessionSecret:  cfg.Session.Secret,
		CookieName:     cfg.Session.CookieName,
		MaxUploadBytes: cfg.Upload.MaxBytes(),
	}

	// 7. HTTP server
	srv := &http.Server{
		Addr:         cfg.App.Addr,
		Handler:      routes(h),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	log.Printf(
		"SUKAMOTO server berjalan di %s (SQLite: %s, cache: %d KiB, upload: %s, batas upload: %d MB)",
		cfg.App.Addr, cfg.SQLite.Path, cfg.SQLite.CacheKB, cfg.Upload.Dir, cfg.Upload.MaxUploadMB,
	)

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

func routes(h *handlers.Handler) http.Handler {
	middleware.CookieName = h.CookieName

	mux := http.NewServeMux()

	// Static files
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))

	// Public routes
	mux.HandleFunc("/", handleHome(h.Tpl))
	mux.HandleFunc("/templates", h.Templates)
	mux.HandleFunc("GET /template-action", h.TemplateActionGet)
	mux.HandleFunc("POST /template-action", h.TemplateActionPost)
	mux.HandleFunc("/health", handleHealth)

	// Auth routes
	mux.HandleFunc("GET /login", h.LoginPage)
	mux.HandleFunc("POST /login", h.LoginPost)
	mux.HandleFunc("GET /register", h.RegisterPage)
	mux.HandleFunc("POST /register", h.RegisterPost)
	mux.HandleFunc("POST /logout", h.Logout)

	// Protected routes
	mux.Handle("GET /dashboard", middleware.RequireRole("customer", http.HandlerFunc(h.Dashboard)))
	mux.Handle("GET /admin", middleware.RequireRole("admin", http.HandlerFunc(h.Admin)))

	// Middleware stack: SameOrigin → LoadUser → mux
	return middleware.SameOrigin(middleware.LoadUser(h.Auth, h.CookieName, h.SessionSecret)(mux))
}

func handleHome(tmpl *template.Template) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if err := tmpl.ExecuteTemplate(w, "index.html", nil); err != nil {
			log.Printf("template error (index.html): %v", err)
			http.Error(w, "Gagal merender halaman", http.StatusInternalServerError)
		}
	}
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}