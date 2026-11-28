package repository

import (
	"database/sql"
	"errors"
)

type TemplateOffer struct {
	ID              int
	Name            string
	ThumbnailURL    string
	PriceOverride   sql.NullInt64
	DiscountPercent int
	DurationDays    int
	PackageID       int
	PackageName     string
	PackagePrice    int64
	PackageDuration int
	PackageStatus   string
}

func (t TemplateOffer) Duration() int {
	if t.DurationDays > 0 {
		return t.DurationDays
	}
	return t.PackageDuration
}

type OrderSummary struct {
	Code         string
	TemplateName string
	PackageName  string
	Amount       int64
	Status       string
}

func (r *Repo) PackageName(id int) (string, error) {
	var name string
	err := r.DB.QueryRow(`SELECT name FROM packages WHERE id = ?`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "Daftar Template", nil
	}
	return name, err
}

func (r *Repo) TemplatesByPackage(packageID int) ([]TemplateOffer, error) {
	rows, err := r.DB.Query(`
		SELECT t.id, t.name, COALESCE(t.thumbnail_url, ''),
		       t.price_override, t.discount_percent, t.duration_days,
		       p.id, p.name, p.price, p.duration_days, p.status
		FROM templates t
		JOIN packages p ON p.id = t.package_id
		WHERE t.package_id = ? AND t.is_active = 1
		ORDER BY t.id ASC
	`, packageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []TemplateOffer
	for rows.Next() {
		item, err := scanOffer(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *Repo) TemplateByID(id int) (*TemplateOffer, error) {
	row := r.DB.QueryRow(`
		SELECT t.id, t.name, COALESCE(t.thumbnail_url, ''),
		       t.price_override, t.discount_percent, t.duration_days,
		       p.id, p.name, p.price, p.duration_days, p.status
		FROM templates t
		JOIN packages p ON p.id = t.package_id
		WHERE t.id = ? AND t.is_active = 1
	`, id)
	item, err := scanOffer(row)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanOffer(s scanner) (TemplateOffer, error) {
	var item TemplateOffer
	err := s.Scan(
		&item.ID, &item.Name, &item.ThumbnailURL,
		&item.PriceOverride, &item.DiscountPercent, &item.DurationDays,
		&item.PackageID, &item.PackageName, &item.PackagePrice, &item.PackageDuration, &item.PackageStatus,
	)
	return item, err
}

func (r *Repo) FindPendingOrder(userID int64, templateID int, amount int64) (string, bool, error) {
	var code string
	err := r.DB.QueryRow(`
		SELECT order_code FROM orders
		WHERE user_id = ? AND template_id = ? AND amount = ? AND status = 'pending_payment'
		ORDER BY id DESC LIMIT 1
	`, userID, templateID, amount).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return code, true, nil
}

func (r *Repo) CreateOrder(orderCode string, userID int64, packageID, templateID int, amount int64) error {
	_, err := r.DB.Exec(`
		INSERT INTO orders (order_code, user_id, package_id, template_id, amount, status)
		VALUES (?, ?, ?, ?, ?, 'pending_payment')
	`, orderCode, userID, packageID, templateID, amount)
	return err
}

func (r *Repo) OrdersByUser(userID int64) ([]OrderSummary, error) {
	rows, err := r.DB.Query(`
		SELECT o.order_code, t.name, p.name, o.amount, o.status
		FROM orders o
		JOIN templates t ON t.id = o.template_id
		JOIN packages p ON p.id = o.package_id
		WHERE o.user_id = ?
		ORDER BY o.id DESC
		LIMIT 20
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []OrderSummary
	for rows.Next() {
		var item OrderSummary
		if err := rows.Scan(&item.Code, &item.TemplateName, &item.PackageName, &item.Amount, &item.Status); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}
