package database

import (
	"database/sql"
	_ "embed"
	"fmt"
)

//go:embed schema.sql
var schemaSQL string

func MigrateAndSeed(db *sql.DB) error {
	if _, err := db.Exec(schemaSQL); err != nil {
		return fmt.Errorf("eksekusi schema.sql gagal: %w", err)
	}

	seedPackages := `
	INSERT OR IGNORE INTO packages (id, code, name, tagline, description, price, duration_days, thumbnail_url, status, sort_order) VALUES
	(1, 'silver', 'Silver Package', 'Digital Undangan Basic', 'Undangan digital siap pakai, tinggal isi data.', 100000, 30, '/static/img/pkg-silver.jpg', 'active', 1),
	(2, 'gold', 'Gold Package', 'Custom Domain + RSVP', 'Template premium yang dapat disesuaikan dengan karakter pasangan.', 175000, 90, '/static/img/pkg-gold.jpg', 'active', 2),
	(3, 'platinum', 'Platinum VIP', 'All-in-One Exclusive', 'Paket eksklusif lengkap (Coming Soon).', 300000, 365, '/static/img/pkg-platinum.jpg', 'coming_soon', 3);

	INSERT OR IGNORE INTO package_features (package_id, feature_key, feature_value) VALUES
	(1, 'max_gallery_photos', '10'),
	(1, 'max_videos', '1'),
	(1, 'max_events', '2'),
	(1, 'custom_theme', 'false'),
	(1, 'custom_slug', 'false'),
	(2, 'max_gallery_photos', '25'),
	(2, 'max_videos', '3'),
	(2, 'max_events', '5'),
	(2, 'custom_theme', 'true'),
	(2, 'custom_slug', 'true');

	INSERT OR IGNORE INTO templates (id, code, package_id, name, category, description, thumbnail_url, discount_percent, duration_days, is_featured, is_active) VALUES
	(1, 'S01', 1, 'Floral Elegant', 'Floral', 'Desain floral minimalis lembut siap pakai.', '/static/img/floral_elegant.jpeg', 20, 30, 1, 1),
	(2, 'S02', 1, 'Japanese Garden', 'Japanese', 'Estetika taman Jepang yang tenang dan bersih.', '/static/img/japanese-garden.png', 0, 30, 1, 1),
	(3, 'G01', 2, 'Kyoto Luxury Gold', 'Japanese', 'Tema mewah bernuansa Jepang dengan kustomisasi penuh.', '/static/img/tmpl-g01.jpg', 15, 90, 1, 1);
	`

	if _, err := db.Exec(seedPackages); err != nil {
		return fmt.Errorf("seeding paket awal gagal: %w", err)
	}

	// Thumbnail yang sudah diisi admin tidak ditimpa. Hanya baris kosong yang dilengkapi.
	const fillEmptyThumbnails = `
	UPDATE templates SET thumbnail_url = '/static/img/floral_elegant.jpeg'
	WHERE code = 'S01' AND (thumbnail_url IS NULL OR TRIM(thumbnail_url) = '');
	UPDATE templates SET thumbnail_url = '/static/img/japanese-garden.png'
	WHERE code = 'S02' AND (thumbnail_url IS NULL OR TRIM(thumbnail_url) = '');
	`
	if _, err := db.Exec(fillEmptyThumbnails); err != nil {
		return fmt.Errorf("melengkapi thumbnail kosong gagal: %w", err)
	}

	return nil
}
