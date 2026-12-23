<p align="center">
  <img src="assets/hadirku.png" width="112" height="112" alt="Logo Hadirku">
</p>

# Hadirku API

Hadirku API adalah layanan backend Hadirku. Layanan ini mencatat jam masuk dan pulang karyawan, mengelola pengajuan izin dan lembur dengan persetujuan bertahap, lalu mengekspor rekap ke Excel. Jam presensi berasal dari PostgreSQL dan tanggal kerja mengikuti zona Asia/Jakarta.

Dua klien memakai API ini:

| Repo | Untuk | Teknologi |
| --- | --- | --- |
| [hadirku-mobile](https://github.com/aribrilliantsyah/hadirku-mobile) | Semua karyawan: absen, izin, lembur tim | Flutter |
| [hadirku-dashboard](https://github.com/aribrilliantsyah/hadirku-dashboard) | Manajemen, IT, dan HRD | SvelteKit |

## Fitur

- Check-in dan check-out WFO dengan radius kantor, serta WFH sesuai izin akun.
- Setiap karyawan bisa punya atasan langsung. Izin diajukan karyawan sendiri, lembur diajukan atasan langsungnya.
- Pengajuan disetujui bertahap oleh setiap atasan, lalu HRD. Jatah cuti tahunan berkurang dari cuti yang disetujui.
- Dashboard kehadiran, unggahan file privat, dan laporan per periode dalam format Excel (XLSX).

## Alur persetujuan

```text
demo04 (HRD, puncak)
└─ demo05
   ├─ demo06
   │  ├─ demo07
   │  └─ demo08
   └─ demo09
      └─ demo10
```

Lembur `demo07` diajukan `demo06`, disetujui `demo05`, lalu `demo04`. Cuti `demo07` diajukan sendiri lalu melewati `demo06`, `demo05`, dan `demo04`. Jika ditolak di tahap mana pun, pengajuan selesai. Rincian aturan ada di [internal/attendance/README.md](internal/attendance/README.md).

## Daftar data

Setiap endpoint yang mengembalikan daftar memakai halaman, pencarian, dan urutan dengan parameter yang sama:

| Parameter | Isi |
| --- | --- |
| `limit` | 1 sampai 100 baris per halaman, default 20. |
| `offset` | Jumlah baris yang dilewati. Halaman berikutnya memakai `offset` + `limit`. |
| `q` | Cari teks tanpa membedakan huruf besar dan kecil. `%` dan `_` dibaca sebagai teks biasa. |
| `sort` | Salah satu urutan yang tersedia di endpoint itu. |

Respons berbentuk `{"items": [...], "total": n}`. `total` menghitung semua baris yang cocok dengan filter, sehingga klien bisa menampilkan nomor halaman (dashboard) atau berhenti memuat saat daftar habis (mobile). Daftar presensi tim dan pantau kehadiran juga mengirim `counts`, yaitu jumlah per status dengan pencarian yang sama. Nilai di luar ketentuan ditolak dengan `422`, misalnya `invalid_limit` atau `invalid_sort`. Filter tiap endpoint tercantum di [dokumentasi interaktif](http://127.0.0.1:8080/docs).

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
git clone https://github.com/aribrilliantsyah/hadirku-api.git
cd hadirku-api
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

Tanpa argumen, binary menjalankan `serve`, jadi panel cukup menjalankan berkas binary-nya. Untuk VPS, pasang binary ke `/usr/local/bin/presence`, simpan environment di `/etc/presence/presence.env` dengan izin `0600`, lalu gunakan [unit systemd](deploy/presence.service) dan [Caddyfile](deploy/Caddyfile). Arahkan domain ke VPS, isi `PRESENCE_DOMAIN` pada konfigurasi Caddy, lalu cek `GET /healthz`.

### Server tanpa Docker

Setiap tag versi (`v0.0.1`, `v0.0.2`, dan seterusnya) menerbitkan binary Linux AMD64 di [Releases](https://github.com/aribrilliantsyah/hadirku-api/releases) dan image GHCR dengan tag yang sama. Pasang atau perbarui dari server:

```sh
base=https://github.com/aribrilliantsyah/hadirku-api/releases/latest/download
curl -fLO "$base/hadirku-linux-amd64" -fLO "$base/hadirku-linux-amd64.sha256"
sha256sum -c hadirku-linux-amd64.sha256
sudo install -m 0755 hadirku-linux-amd64 /usr/local/bin/presence
/usr/local/bin/presence version
sudo systemctl restart presence
```

`serve` menjalankan migrasi sebelum menerima request, jadi restart sudah cukup. Untuk memasang versi tertentu, ganti `latest/download` dengan `download/v0.0.1`.

Membuat rilis baru: naikkan angka terakhir untuk perbaikan (`v0.0.2`), angka tengah untuk fitur baru (`v0.1.0`).

```sh
git tag v0.0.2
git push origin v0.0.2
```

## Binary dan image dari GitHub

Workflow **Build Hadirku** berjalan saat push ke `main`, saat membuat tag `v*`, atau secara manual dari tab Actions. Dari GitHub CLI:

```sh
gh workflow run build.yml --repo aribrilliantsyah/hadirku-api --ref main
gh run list --repo aribrilliantsyah/hadirku-api --workflow build.yml --limit 3
gh run download RUN_ID --repo aribrilliantsyah/hadirku-api --name hadirku-linux-amd64 --dir bin
chmod +x bin/hadirku-linux-amd64
```

Ganti `RUN_ID` dengan ID run yang selesai. Binary Linux AMD64 membaca environment proses. Untuk membangun sendiri, jalankan `scripts/build-linux.sh` lalu `docker build --platform linux/amd64 -t hadirku:local .`.

### Menjalankan container

Image GHCR tersedia dengan tag `latest` dari branch main, `sha-<commit lengkap>`, atau tag versi saat rilis. Pada panel, pilih image `ghcr.io/aribrilliantsyah/hadirku-api:latest`, port internal 8080, dan volume persisten di `/var/lib/hadirku/uploads`. Image menjalankan `serve` secara default.

Isi environment panel atau file `.env` berdasarkan `.env.example`. Atur `DATABASE_URL` ke host PostgreSQL yang dapat dijangkau dari container (misalnya nama service `postgres` pada Docker network yang sama). Sertakan `SEED_ADMIN_PASSWORD` pada startup pertama. Contoh untuk reverse proxy di host:

```sh
docker run -d --name hadirku --restart unless-stopped \
  --env-file .env \
  -e LISTEN_ADDR=0.0.0.0:8080 \
  -e UPLOAD_DIR=/var/lib/hadirku/uploads \
  -p 127.0.0.1:8080:8080 \
  -v hadirku-uploads:/var/lib/hadirku/uploads \
  ghcr.io/aribrilliantsyah/hadirku-api:latest
```

Jika PostgreSQL berada di network Docker terpisah dari network default, tambahkan `--network NAMA_NETWORK`. Kredensial database dan SMTP diberikan saat container dijalankan. Mengubah environment cukup dengan membuat ulang container menggunakan volume yang sama. Package GHCR privat memerlukan login registry dengan izin `read:packages`.
