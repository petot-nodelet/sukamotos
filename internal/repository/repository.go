package repository

import (
	"database/sql"
	"time"
)

type User struct {
	ID           int64
	FullName     string
	Email        string
	Phone        string
	PasswordHash string
	Role         string
}

type Repo struct{ DB *sql.DB }

func New(db *sql.DB) *Repo { return &Repo{DB: db} }

const userCols = `id, full_name, email, COALESCE(phone,''), password_hash, role`

func scanUser(row *sql.Row) (*User, error) {
	u := &User{}
	if err := row.Scan(&u.ID, &u.FullName, &u.Email, &u.Phone, &u.PasswordHash, &u.Role); err != nil {
		return nil, err
	}
	return u, nil
}

func (r *Repo) CreateUser(fullName, email, phone, hash, role string) (int64, error) {
	res, err := r.DB.Exec(
		`INSERT INTO users (full_name, email, phone, password_hash, role) VALUES (?, ?, NULLIF(?, ''), ?, ?)`,
		fullName, email, phone, hash, role)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UserByEmail hanya mengembalikan user aktif.
func (r *Repo) UserByEmail(email string) (*User, error) {
	return scanUser(r.DB.QueryRow(
		`SELECT `+userCols+` FROM users WHERE email = ? AND is_active = 1`, email))
}

func (r *Repo) EmailExists(email string) (bool, error) {
	var n int
	err := r.DB.QueryRow(`SELECT COUNT(1) FROM users WHERE email = ?`, email).Scan(&n)
	return n > 0, err
}

func (r *Repo) CreateSession(tokenHash string, userID int64, exp time.Time) error {
	_, err := r.DB.Exec(
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		tokenHash, userID, exp.Unix())
	return err
}

func (r *Repo) UserBySession(tokenHash string) (*User, error) {
	return scanUser(r.DB.QueryRow(`
		SELECT u.id, u.full_name, u.email, COALESCE(u.phone,''), u.password_hash, u.role
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ? AND u.is_active = 1`,
		tokenHash, time.Now().Unix()))
}

func (r *Repo) DeleteSession(tokenHash string) error {
	_, err := r.DB.Exec(`DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

func (r *Repo) PurgeExpired() error {
	_, err := r.DB.Exec(`DELETE FROM sessions WHERE expires_at <= ?`, time.Now().Unix())
	return err
}
