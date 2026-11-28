package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
)

// SealSessionCookie menandatangani token sesi dengan SESSION_SECRET.
// Secret kosong (hanya development/test) menyimpan token mentah seperti perilaku lama.
func SealSessionCookie(secret, token string) string {
	if secret == "" {
		return token
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(token))
	return token + "." + hex.EncodeToString(mac.Sum(nil))
}

// OpenSessionCookie memverifikasi cookie. Token mentah ditolak bila secret diisi,
// supaya cookie yang tidak ditandatangani tidak bisa dipakai di production.
func OpenSessionCookie(secret, raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	if secret == "" {
		if strings.Contains(raw, ".") {
			return "", false
		}
		return raw, true
	}
	token, sig, ok := strings.Cut(raw, ".")
	if !ok || token == "" || strings.Contains(sig, ".") {
		return "", false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(token))
	expected := hex.EncodeToString(mac.Sum(nil))
	if len(sig) != len(expected) || subtle.ConstantTimeCompare([]byte(sig), []byte(expected)) != 1 {
		return "", false
	}
	return token, true
}
