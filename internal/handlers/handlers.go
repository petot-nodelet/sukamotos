package handlers

import (
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"sukamoto/internal/middleware"
	"sukamoto/internal/pricing"
	"sukamoto/internal/repository"
	"sukamoto/internal/services"
)

type Handler struct {
	Auth           *services.Auth
	Repo           *repository.Repo
	Tpl            *template.Template
	SecureCookie   bool
	SessionSecret  string
	CookieName     string
	MaxUploadBytes int64
}

type orderView struct {
	Code            string
	TemplateName    string
	PackageName     string
	AmountFormatted string
	StatusLabel     string
}

type page struct {
	Title    string
	Error    string
	FullName string
	Email    string
	Phone    string
	Next     string
	User     *repository.User
	Orders   []orderView
}

func (h *Handler) cookieName() string {
	if h.CookieName != "" {
		return h.CookieName
	}
	return middleware.CookieName
}

func (h *Handler) render(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := h.Tpl.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("template error (%s): %v", name, err)
	}
}

func (h *Handler) setCookie(w http.ResponseWriter, token string, exp time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: h.cookieName(), Value: services.SealSessionCookie(h.SessionSecret, token), Path: "/",
		Expires: exp, HttpOnly: true, Secure: h.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) LoginPage(w http.ResponseWriter, r *http.Request) {
	if u := middleware.UserFrom(r); u != nil {
		http.Redirect(w, r, middleware.HomeFor(u.Role), http.StatusSeeOther)
		return
	}
	h.render(w, http.StatusOK, "login.html", page{Title: "Masuk", Next: safeNext(r.URL.Query().Get("next"))})
}

func (h *Handler) LoginPost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	email := r.PostFormValue("email")
	next := safeNext(r.PostFormValue("next"))
	u, token, exp, err := h.Auth.Login(email, r.PostFormValue("password"))
	if err != nil {
		status, msg := http.StatusUnauthorized, err.Error()
		if err != services.ErrBadLogin {
			log.Printf("login error: %v", err)
			status, msg = http.StatusInternalServerError, "Terjadi kesalahan server."
		}
		h.render(w, status, "login.html", page{Title: "Masuk", Error: msg, Email: email, Next: next})
		return
	}
	h.setCookie(w, token, exp)
	dest := middleware.HomeFor(u.Role)
	if next != "" {
		dest = next
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

func (h *Handler) RegisterPage(w http.ResponseWriter, r *http.Request) {
	if u := middleware.UserFrom(r); u != nil {
		http.Redirect(w, r, middleware.HomeFor(u.Role), http.StatusSeeOther)
		return
	}
	h.render(w, http.StatusOK, "register.html", page{Title: "Daftar", Next: safeNext(r.URL.Query().Get("next"))})
}

func (h *Handler) RegisterPost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	p := page{
		Title:    "Daftar",
		FullName: r.PostFormValue("full_name"),
		Email:    r.PostFormValue("email"),
		Phone:    r.PostFormValue("phone"),
		Next:     safeNext(r.PostFormValue("next")),
	}
	err := h.Auth.Register(p.FullName, p.Email, p.Phone, r.PostFormValue("password"))
	if err != nil {
		status, msg := http.StatusBadRequest, err.Error()
		if err != services.ErrInvalidInput && err != services.ErrEmailTaken {
			log.Printf("register error: %v", err)
			status, msg = http.StatusInternalServerError, "Terjadi kesalahan server."
		}
		p.Error = msg
		h.render(w, status, "register.html", p)
		return
	}
	http.Redirect(w, r, withNext("/login", p.Next), http.StatusSeeOther)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(h.cookieName()); err == nil {
		if token, ok := services.OpenSessionCookie(h.SessionSecret, c.Value); ok {
			h.Auth.Logout(token)
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name: h.cookieName(), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: h.SecureCookie, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	h.renderAccount(w, r, "dashboard.html", "Dashboard")
}

func (h *Handler) Admin(w http.ResponseWriter, r *http.Request) {
	h.renderAccount(w, r, "admin.html", "Admin")
}

func (h *Handler) renderAccount(w http.ResponseWriter, r *http.Request, tpl, title string) {
	u := middleware.UserFrom(r)
	orders, err := h.orderViews(u.ID)
	if err != nil {
		log.Printf("orders: %v", err)
		http.Error(w, "Gagal memuat pesanan", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, tpl, page{Title: title, User: u, Orders: orders})
}

func (h *Handler) orderViews(userID int64) ([]orderView, error) {
	rows, err := h.Repo.OrdersByUser(userID)
	if err != nil {
		return nil, err
	}
	out := make([]orderView, 0, len(rows))
	for _, row := range rows {
		out = append(out, orderView{
			Code:            row.Code,
			TemplateName:    row.TemplateName,
			PackageName:     row.PackageName,
			AmountFormatted: pricing.FormatRupiah(row.Amount),
			StatusLabel:     statusLabel(row.Status),
		})
	}
	return out, nil
}

func statusLabel(status string) string {
	switch status {
	case "pending_payment":
		return "Menunggu pembayaran"
	case "payment_submitted":
		return "Menunggu verifikasi"
	case "paid":
		return "Lunas"
	case "cancelled":
		return "Dibatalkan"
	default:
		return status
	}
}

func withNext(path, next string) string {
	if next == "" {
		return path
	}
	return path + "?next=" + url.QueryEscape(next)
}

// safeNext hanya mengizinkan path internal yang memang bagian alur aplikasi.
func safeNext(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 512 || strings.ContainsAny(raw, "\r\n\\") {
		return ""
	}
	if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.Scheme != "" || u.Path == "" {
		return ""
	}
	switch u.Path {
	case "/template-action", "/dashboard", "/admin":
	default:
		return ""
	}
	if u.RawQuery == "" {
		return u.Path
	}
	return u.Path + "?" + u.RawQuery
}
