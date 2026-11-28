package middleware

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"sukamoto/internal/repository"
	"sukamoto/internal/services"
)

// CookieName bisa di-override dari main (SESSION_COOKIE_NAME).
var CookieName = "sukamoto_session"

type ctxKey struct{}

func UserFrom(r *http.Request) *repository.User {
	u, _ := r.Context().Value(ctxKey{}).(*repository.User)
	return u
}

// LoadUser membaca cookie dan menaruh user valid ke context. Tidak menolak request.
// cookieName kosong memakai CookieName. sessionSecret menandatangani cookie bila diisi.
// File statis dilewati agar tidak ada query DB per gambar/CSS (hemat untuk STB).
func LoadUser(auth *services.Auth, cookieName, sessionSecret string) func(http.Handler) http.Handler {
	if cookieName == "" {
		cookieName = CookieName
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.URL.Path, "/static/") {
				if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
					if token, ok := services.OpenSessionCookie(sessionSecret, c.Value); ok {
						if u, err := auth.UserFromToken(token); err == nil {
							r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, u))
						}
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func HomeFor(role string) string {
	if role == "admin" {
		return "/admin"
	}
	return "/dashboard"
}

func RequireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if UserFrom(r) == nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// RequireRole: belum login -> /login; role salah -> diarahkan ke halaman miliknya
// (admin yang buka /dashboard) atau 403 (customer yang buka /admin).
func RequireRole(role string, next http.Handler) http.Handler {
	return RequireLogin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := UserFrom(r)
		if u.Role != role {
			if u.Role == "admin" {
				http.Redirect(w, r, "/admin", http.StatusSeeOther)
				return
			}
			http.Error(w, "403 Forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// SameOrigin menolak POST lintas-origin (tambahan di atas SameSite=Lax).
// Membandingkan host saja, jadi aman di belakang proxy yang meneruskan header Host.
func SameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if o := r.Header.Get("Origin"); o != "" {
				if pu, err := url.Parse(o); err != nil || pu.Host != r.Host {
					http.Error(w, "403 Forbidden", http.StatusForbidden)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}
