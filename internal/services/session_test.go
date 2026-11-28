package services

import "testing"

func TestSessionCookieSeal(t *testing.T) {
	secret := "0123456789abcdef0123456789abcdef"
	token := "abc_token-1"
	sealed := SealSessionCookie(secret, token)
	if sealed == token || sealed == "" {
		t.Fatal("cookie tidak ditandatangani")
	}
	got, ok := OpenSessionCookie(secret, sealed)
	if !ok || got != token {
		t.Fatalf("buka cookie: %q %v", got, ok)
	}
	if _, ok := OpenSessionCookie(secret, token); ok {
		t.Fatal("token tanpa tanda tangan diterima")
	}
	tampered := sealed[:len(sealed)-1] + "0"
	if _, ok := OpenSessionCookie(secret, tampered); ok {
		t.Fatal("cookie yang diubah diterima")
	}
	if _, ok := OpenSessionCookie("lain-lain-lain-lain-lain-lain-lain", sealed); ok {
		t.Fatal("secret lain diterima")
	}

	raw := SealSessionCookie("", token)
	if raw != token {
		t.Fatal(raw)
	}
	got, ok = OpenSessionCookie("", raw)
	if !ok || got != token {
		t.Fatal("mode development")
	}
	if _, ok := OpenSessionCookie("", sealed); ok {
		t.Fatal("cookie bertanda tangan diterima tanpa secret")
	}
}
