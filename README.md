<p align="center">
  <img src="assets/hadirku.png" width="112" height="112" alt="Logo Hadirku">
</p>

# Hadirku

Hadirku adalah API presensi karyawan untuk mencatat jam masuk dan pulang, mengelola izin dan lembur, serta mengekspor rekap ke Excel. Jam presensi berasal dari PostgreSQL dan tanggal kerja mengikuti zona Asia/Jakarta.

## Fitur

- Check-in dan check-out WFO dengan radius kantor, serta WFH sesuai izin akun.
- Pengajuan izin dan lembur, persetujuan oleh HRD atau admin, dan saldo cuti tahunan.
- Dashboard kehadiran, unggahan privat, dan laporan per periode dalam format XLSX.

## Stack

| Bagian | Teknologi |
| --- | --- |
| HTTP dan validasi | Go, Echo v5, go-playground/validator |
| Database | PostgreSQL, pgx/v5 (pgxpool), sqlc |
| Migrasi dan konfigurasi | goose, caarlos0/env |
| Log dan dokumentasi | log/slog, OpenAPI 3.1, Scalar |
| Deployment | VPS Linux, systemd, Caddy |

## Mulai

Siapkan Go sesuai [go.mod](go.mod), Make, dan database PostgreSQL kosong. Role database perlu izin untuk membuat tabel.

```sh
git clone https://github.com/aribrilliantsyah/Hadirku.git
cd Hadirku
install -m 600 .env.example .env
```

Isi `DATABASE_URL` dan `SEED_ADMIN_PASSWORD` (12–72 byte) di `.env`. Dari Bash, muat konfigurasi lalu jalankan server.

```sh
set -a
. ./.env
set +a
make build
./bin/presence serve
```

Saat startup, Hadirku menerapkan migrasi yang tertunda dan mengisi data awal yang belum ada. Konfigurasi kantor dan akun yang sudah diubah tetap tersimpan.

Seed publik memakai profil contoh. Sesuaikan koordinat dan radius kantor melalui `PUT /api/v2/office` sebelum menggunakan WFO.

Buka [dokumentasi interaktif](http://127.0.0.1:8080/docs). Panggil `POST /api/v2/auth/login` dengan akun awal `admin` dan sandi bootstrap, lalu masukkan `access_token` ke kolom Bearer di Scalar. Spesifikasi juga tersedia di [openapi.json](internal/apidocs/openapi.json).

## Pengembangan

Jalankan `make test` untuk pengujian dan `make generate` setelah mengubah query sqlc. Untuk pengujian integrasi PostgreSQL, setel `TEST_DATABASE_URL` ke database pengujian yang mengizinkan pembuatan skema.

## Deployment

Pada panel, gunakan startup command `./bin/presence serve`. Untuk VPS, pasang binary ke `/usr/local/bin/presence`, simpan environment di `/etc/presence/presence.env` dengan izin `0600`, lalu gunakan [unit systemd](deploy/presence.service) dan [Caddyfile](deploy/Caddyfile). Arahkan domain ke VPS, isi `PRESENCE_DOMAIN` pada konfigurasi Caddy, lalu cek `GET /healthz`.
