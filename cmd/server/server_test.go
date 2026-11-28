package main

import (
	"database/sql"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"sukamoto/internal/database"
	"sukamoto/internal/handlers"
	"sukamoto/internal/repository"
	"sukamoto/internal/services"
)

type fixture struct {
	handler http.Handler
	db      *sql.DB
	auth    *services.Auth
	secret  string
	cookie  string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	db, err := database.Open(filepath.Join(t.TempDir(), "app.db"), 2000)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.MigrateAndSeed(db); err != nil {
		t.Fatal(err)
	}
	tmpl, err := template.ParseGlob(filepath.Join(root, "web", "templates", "*.html"))
	if err != nil {
		t.Fatal(err)
	}
	repo := repository.New(db)
	auth := &services.Auth{Repo: repo}
	secret := "0123456789abcdef0123456789abcdef"
	h := &handlers.Handler{
		Auth:           auth,
		Repo:           repo,
		Tpl:            tmpl,
		SessionSecret:  secret,
		CookieName:     "sukamoto_session",
		MaxUploadBytes: 8 << 20,
	}
	return &fixture{handler: routes(h), db: db, auth: auth, secret: secret, cookie: h.CookieName}
}

func (f *fixture) do(method, target string, cookie *http.Cookie, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, body)
	req.Host = "sukamoto.test"
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func (f *fixture) login(t *testing.T) (sealed *http.Cookie, raw string) {
	t.Helper()
	if err := f.auth.Register("Sinta", "sinta@example.com", "", "password123"); err != nil {
		t.Fatal(err)
	}
	_, token, _, err := f.auth.Login("sinta@example.com", "password123")
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: f.cookie, Value: services.SealSessionCookie(f.secret, token)}, token
}

func TestPublicPages(t *testing.T) {
	f := newFixture(t)
	home := f.do(http.MethodGet, "/", nil, nil)
	if home.Code != http.StatusOK || !strings.Contains(home.Body.String(), "SUKA MOTO") {
		t.Fatalf("home %d", home.Code)
	}
	health := f.do(http.MethodGet, "/health", nil, nil)
	if health.Code != http.StatusOK || health.Body.String() != `{"status":"ok"}` {
		t.Fatalf("health %d %s", health.Code, health.Body.String())
	}
	if f.do(http.MethodGet, "/tidak-ada", nil, nil).Code != http.StatusNotFound {
		t.Fatal("path asing bukan 404")
	}
	if f.do(http.MethodGet, "/dashboard", nil, nil).Code != http.StatusSeeOther {
		t.Fatal("dashboard tanpa sesi harus ke login")
	}
}

func TestTemplatePricingAndAction(t *testing.T) {
	f := newFixture(t)

	silver := f.do(http.MethodGet, "/templates?package_id=1", nil, nil)
	if silver.Code != http.StatusOK {
		t.Fatal(silver.Code)
	}
	if !strings.Contains(silver.Body.String(), "Rp 80.000") || !strings.Contains(silver.Body.String(), "Rp 100.000") {
		t.Fatalf("harga silver tidak konsisten:\n%s", silver.Body.String())
	}
	gold := f.do(http.MethodGet, "/templates?package_id=2", nil, nil)
	if !strings.Contains(gold.Body.String(), "Rp 148.750") || !strings.Contains(gold.Body.String(), "Rp 175.000") {
		t.Fatalf("harga gold jatuh ke fallback:\n%s", gold.Body.String())
	}
	if strings.Contains(gold.Body.String(), "Rp 100.000") {
		t.Fatal("gold masih memakai fallback Rp 100.000")
	}
	if f.do(http.MethodGet, "/templates?package_id=abc", nil, nil).Code != http.StatusBadRequest {
		t.Fatal("package_id tidak valid")
	}

	loggedOut := f.do(http.MethodGet, "/template-action?id=1", nil, nil)
	if loggedOut.Code != http.StatusSeeOther || !strings.Contains(loggedOut.Header().Get("Location"), "/login?next=") {
		t.Fatalf("tamu: %d %s", loggedOut.Code, loggedOut.Header().Get("Location"))
	}
	if f.do(http.MethodGet, "/template-action", nil, nil).Code != http.StatusBadRequest {
		t.Fatal("id kosong")
	}
	if f.do(http.MethodGet, "/template-action?id=abc", nil, nil).Code != http.StatusBadRequest {
		t.Fatal("id huruf")
	}
	if f.do(http.MethodGet, "/template-action?id=0", nil, nil).Code != http.StatusBadRequest {
		t.Fatal("id nol")
	}
	if f.do(http.MethodGet, "/template-action?id=9999", nil, nil).Code != http.StatusNotFound {
		t.Fatal("id asing")
	}

	cookie, raw := f.login(t)
	if f.do(http.MethodGet, "/template-action?id=1", &http.Cookie{Name: f.cookie, Value: raw}, nil).Code != http.StatusSeeOther {
		t.Fatal("cookie tanpa tanda tangan diterima")
	}

	page := f.do(http.MethodGet, "/template-action?id=1", cookie, nil)
	if page.Code != http.StatusOK {
		t.Fatalf("login: %d %s", page.Code, page.Body.String())
	}
	body := page.Body.String()
	if !strings.Contains(body, "Floral Elegant") || !strings.Contains(body, "Rp 80.000") {
		t.Fatalf("halaman order tidak memakai harga server:\n%s", body)
	}
	if strings.Contains(body, `name="amount"`) || strings.Contains(body, `name="price"`) {
		t.Fatal("form mengirim harga dari browser")
	}

	post := func(id, amount string) *httptest.ResponseRecorder {
		form := url.Values{}
		form.Set("template_id", id)
		form.Set("amount", amount)
		form.Set("price", amount)
		return f.do(http.MethodPost, "/template-action", cookie, strings.NewReader(form.Encode()))
	}
	created := post("1", "1")
	if created.Code != http.StatusSeeOther || created.Header().Get("Location") != "/dashboard" {
		t.Fatalf("buat pesanan: %d %s", created.Code, created.Header().Get("Location"))
	}
	var amount int64
	var count int
	if err := f.db.QueryRow(`SELECT amount FROM orders WHERE template_id = 1`).Scan(&amount); err != nil {
		t.Fatal(err)
	}
	if amount != 80000 {
		t.Fatalf("harga pesanan mengikuti browser: %d", amount)
	}
	post("1", "1")
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM orders WHERE template_id = 1`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("pesanan ganda: %d", count)
	}
	dash := f.do(http.MethodGet, "/dashboard", cookie, nil)
	if dash.Code != http.StatusOK || !strings.Contains(dash.Body.String(), "Rp 80.000") || !strings.Contains(dash.Body.String(), "Menunggu pembayaran") {
		t.Fatalf("dashboard: %d %s", dash.Code, dash.Body.String())
	}

	if _, err := f.db.Exec(`UPDATE templates SET price_override = 250000 WHERE id = 2`); err != nil {
		t.Fatal(err)
	}
	over := f.do(http.MethodGet, "/templates?package_id=1", cookie, nil)
	if !strings.Contains(over.Body.String(), "Rp 250.000") {
		t.Fatal("price_override tidak tampil")
	}
	if post("2", "1").Code != http.StatusSeeOther {
		t.Fatal("order override")
	}
	if err := f.db.QueryRow(`SELECT amount FROM orders WHERE template_id = 2`).Scan(&amount); err != nil {
		t.Fatal(err)
	}
	if amount != 250000 {
		t.Fatalf("override tidak dipakai: %d", amount)
	}

	if _, err := f.db.Exec(`UPDATE templates SET price_override = 0, discount_percent = 0 WHERE id = 2`); err != nil {
		t.Fatal(err)
	}
	zero := f.do(http.MethodGet, "/template-action?id=2", cookie, nil)
	if !strings.Contains(zero.Body.String(), "Rp 100.000") {
		t.Fatalf("override nol tidak jatuh ke harga paket:\n%s", zero.Body.String())
	}
	if post("2", "1").Code != http.StatusSeeOther {
		t.Fatal("order override nol")
	}
	if err := f.db.QueryRow(`SELECT amount FROM orders WHERE template_id = 2 AND amount = 100000`).Scan(&amount); err != nil {
		t.Fatal(err)
	}

	res, err := f.db.Exec(`INSERT INTO templates (code, package_id, name, category, thumbnail_url, discount_percent, duration_days, is_active) VALUES ('P99', 3, 'Platinum Trial', 'Luxury', '', 0, 365, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := res.LastInsertId()
	soon := f.do(http.MethodGet, "/template-action?id="+itoa(pid), cookie, nil)
	if soon.Code != http.StatusOK || !strings.Contains(soon.Body.String(), "belum dibuka") {
		t.Fatalf("coming soon: %d %s", soon.Code, soon.Body.String())
	}
	if post(itoa(pid), "1").Code != http.StatusConflict {
		t.Fatal("coming soon tetap bisa dipesan")
	}

	pkg, err := f.db.Exec(`INSERT INTO packages (code, name, price, duration_days, status, sort_order) VALUES ('broken', 'Rusak', 0, 30, 'active', 9)`)
	if err != nil {
		t.Fatal(err)
	}
	pkgID, _ := pkg.LastInsertId()
	bad, err := f.db.Exec(`INSERT INTO templates (code, package_id, name, category, thumbnail_url, discount_percent, duration_days, is_active) VALUES ('X01', ?, 'Tanpa Harga', 'X', '', 0, 30, 1)`, pkgID)
	if err != nil {
		t.Fatal(err)
	}
	badID, _ := bad.LastInsertId()
	if post(itoa(badID), "100000").Code != http.StatusBadRequest {
		t.Fatal("harga tidak valid tetap membuat pesanan")
	}
}

func TestLoginNextIsInternalOnly(t *testing.T) {
	f := newFixture(t)
	cookie, _ := f.login(t)
	_ = cookie
	form := url.Values{}
	form.Set("email", "sinta@example.com")
	form.Set("password", "password123")
	form.Set("next", "/template-action?id=1")
	ok := f.do(http.MethodPost, "/login", nil, strings.NewReader(form.Encode()))
	if ok.Code != http.StatusSeeOther || ok.Header().Get("Location") != "/template-action?id=1" {
		t.Fatalf("next sah: %d %s", ok.Code, ok.Header().Get("Location"))
	}
	form.Set("next", "https://evil.example/phish")
	bad := f.do(http.MethodPost, "/login", nil, strings.NewReader(form.Encode()))
	if bad.Header().Get("Location") != "/dashboard" {
		t.Fatalf("open redirect: %s", bad.Header().Get("Location"))
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
