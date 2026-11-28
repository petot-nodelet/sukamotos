# Audit & Status Development SUKA MOTO

Tanggal pemeriksaan: 2026-11-23

## Cakupan

Audit mencakup kode Go, konfigurasi, migrasi/schema SQLite, template aktif, aset statis, dan database lokal tanpa membaca data pengguna. Folder `bak` dikecualikan. Folder `sukamoto-auth` tidak ada pada workspace saat pemeriksaan.

File lampiran `cmd/server/main.go` dan `cmd/server/server_test.go` cocok dengan versi yang ada di root. Root workspace tidak memiliki metadata `.git`, jadi status tracked/untracked tidak dapat diverifikasi. `.gitignore` tersedia dan mengecualikan `.env`, database SQLite, jurnal, upload, serta artefak build.

## Status

**Layak menjadi baseline untuk development lanjutan.** Seluruh test dan pemeriksaan statis Go yang dijalankan lulus. Ini bukan pernyataan bahwa aplikasi sudah siap produksi; bagian pembayaran, upload, moderasi, serta fitur admin lanjutan masih perlu dibangun dan diuji.

## Arsitektur

- Server dan registrasi route: `cmd/server/main.go`.
- Config/env dan validasi runtime: `internal/config`.
- SQLite, schema, dan seed: `internal/database`.
- Autentikasi, katalog, order, pricing, dan repository: `internal/handlers`, `internal/services`, `internal/pricing`, dan `internal/repository`.
- UI Go templates dan aset: `web/templates` dan `web/static`.

## Temuan dan Tindak Lanjut

### Sedang: izin `.env` masih longgar sebelum startup

`.env` terdeteksi dengan mode `664`. `config.Load()` mengubah izinnya menjadi `600` saat aplikasi mulai, dan `.gitignore` sudah mengecualikannya, tetapi file masih dapat dibaca/ditulis oleh grup sebelum proses startup memperbaiki izin. Isi file tidak dibaca dan rahasia tidak dicantumkan.

Tindak lanjut: set izin `.env` ke `600` segera setelah dibuat, bukan hanya saat aplikasi dijalankan. Rotasi kredensial admin yang pernah diketik langsung pada perintah terminal tetap disarankan.

### Sedang: kemungkinan order ganda pada request paralel

`internal/handlers/catalog.go` mencari order pending lalu membuat order pada operasi terpisah. Skema `orders` hanya memastikan `order_code` unik; tidak ada constraint/idempotency key untuk mencegah dua request bersamaan membuat order pending yang sama. Test saat ini hanya memeriksa pengulangan berurutan.

Tindak lanjut: tambahkan perlindungan idempotensi/constraint yang sesuai dan test konkurensi sebelum mengandalkan alur order untuk transaksi nyata.

### Sedang: autentikasi belum dibatasi lajunya

Login dan registrasi publik belum memiliki rate limit atau mekanisme penanganan penyalahgunaan. bcrypt memperkuat penyimpanan password, tetapi request login yang berlebihan dapat membebani CPU dan endpoint registrasi dapat disalahgunakan untuk membuat akun massal.

Tindak lanjut: terapkan rate limit yang sesuai di reverse proxy atau middleware, logging aman, dan kebijakan operasional untuk pendaftaran publik.

### Rendah: halaman kategori snapshot masih berada di template aktif

`silver.html`, `gold.html`, dan `platinum.html` berisi markup hasil simpan halaman lama dengan URL `0.0.0.0:9000` dan referensi aset lokal relatif. Katalog dinamis aktif menggunakan `templates.html`; ketiga snapshot tersebut tidak didaftarkan sebagai route khusus.

Tindak lanjut: arsipkan atau hapus snapshot yang tidak dipakai, atau ubah menjadi template dinamis bila memang akan menjadi halaman produk.

### Rendah: beberapa bagian UI masih berupa placeholder

Dashboard menampilkan pesanan yang ada, tetapi belum mengelola undangan atau pembayaran. Panel admin masih berupa ringkasan akun dan order, belum menyediakan pengelolaan paket, template, pembayaran, maupun pengguna. Beranda juga masih menampilkan placeholder untuk daftar template unggulan.

Tindak lanjut: jadikan area-area tersebut milestone development berikutnya dan jangan menganggap skema database saja sebagai fitur pengguna yang selesai.

## Fondasi yang Sudah Berfungsi

- Konfigurasi memiliki default, validasi, pemuatan `.env`, penguncian izin `.env`, dan persiapan direktori runtime.
- SQLite menggunakan foreign key, WAL, busy timeout, cache yang dapat dikonfigurasi, batas koneksi, serta izin file database `600`.
- Password memakai bcrypt; token sesi acak disimpan sebagai hash dan cookie sesi ditandatangani dengan HMAC.
- Cookie memakai `HttpOnly`, `SameSite=Lax`, dan opsi `Secure`; route akun dilindungi role middleware.
- Redirect `next` dibatasi ke path internal yang diizinkan.
- Harga katalog dan order dihitung di server melalui satu modul pricing; input harga dari browser tidak dipercaya.
- Seed memakai `INSERT OR IGNORE` dan hanya mengisi thumbnail yang kosong, sehingga perubahan admin tidak ditimpa saat restart.
- Test integrasi memeriksa harga, override, order, validasi input, status paket, autentikasi cookie, dan open redirect.

## Verifikasi

- `go test ./...`: lulus untuk seluruh package.
- `go vet ./...`: lulus tanpa temuan.
- `gofmt -l cmd/server internal`: tidak menghasilkan daftar file.
- Test route server memastikan halaman publik, health, path 404, serta redirect dashboard tanpa sesi.
- Isi akun pada database lokal tidak diperiksa.

## Langkah Berikutnya

1. Kunci izin `.env` ke `600` dan rotasi kredensial yang pernah terpapar.
2. Tambahkan idempotensi order dan test untuk request paralel.
3. Terapkan rate limit pada login dan registrasi.
4. Lanjutkan fitur dashboard, pembayaran, upload, dan panel admin dengan test per alur.
5. Hapus/arsipkan template snapshot yang tidak digunakan dan hubungkan daftar unggulan ke data katalog.
