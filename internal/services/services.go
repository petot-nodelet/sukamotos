package services

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/mail"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"sukamoto/internal/repository"
)

const SessionTTL = 7 * 24 * time.Hour

var (
	ErrInvalidInput = errors.New("Data tidak valid. Password minimal 8 karakter.")
	ErrEmailTaken   = errors.New("Email sudah terdaftar.")
	ErrBadLogin     = errors.New("Email atau password salah.")
)

type Auth struct{ Repo *repository.Repo }

// Hash palsu supaya waktu respons login sama baik email ada maupun tidak.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password"), bcrypt.DefaultCost)

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func normEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// Register publik: role SELALU customer.
func (a *Auth) Register(fullName, email, phone, password string) error {
	fullName = strings.TrimSpace(fullName)
	email = normEmail(email)
	phone = strings.TrimSpace(phone)
	if fullName == "" || len(fullName) > 100 || len(phone) > 20 ||
		len(password) < 8 || len(password) > 72 { // bcrypt membaca maks 72 byte
		return ErrInvalidInput
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return ErrInvalidInput
	}
	exists, err := a.Repo.EmailExists(email)
	if err != nil {
		return err
	}
	if exists {
		return ErrEmailTaken
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = a.Repo.CreateUser(fullName, email, phone, string(hash), "customer")
	return err
}

// Login mengembalikan user, token mentah (untuk cookie), dan waktu kedaluwarsa.
func (a *Auth) Login(email, password string) (*repository.User, string, time.Time, error) {
	u, err := a.Repo.UserByEmail(normEmail(email))
	if err != nil {
		bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return nil, "", time.Time{}, ErrBadLogin
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return nil, "", time.Time{}, ErrBadLogin
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, "", time.Time{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	exp := time.Now().Add(SessionTTL)
	if err := a.Repo.CreateSession(HashToken(token), u.ID, exp); err != nil {
		return nil, "", time.Time{}, err
	}
	return u, token, exp, nil
}

func (a *Auth) Logout(token string) { a.Repo.DeleteSession(HashToken(token)) }

func (a *Auth) UserFromToken(token string) (*repository.User, error) {
	return a.Repo.UserBySession(HashToken(token))
}

// EnsureAdmin membuat admin pertama dari env bila emailnya belum ada.
func (a *Auth) EnsureAdmin(email, password string) error {
	email = normEmail(email)
	if email == "" || password == "" {
		return nil
	}
	exists, err := a.Repo.EmailExists(email)
	if err != nil || exists {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = a.Repo.CreateUser("Admin", email, "", string(hash), "admin")
	return err
}
