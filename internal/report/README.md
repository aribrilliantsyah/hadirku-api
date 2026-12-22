# Laporan dan unggahan

Seluruh rute di bawah memakai prefix `/api/v2` dan autentikasi Bearer.

| Metode | Rute | Akses dan data |
|---|---|---|
| POST | /uploads | Multipart field `file`, JPEG/PNG/PDF sampai 8 MiB. Mengembalikan ID, tipe media, dan ukuran. |
| GET | /uploads/:id | Unduh lampiran sebagai pemilik berkas, pengguna yang memakai berkas tersebut sebagai foto profil, HRD atau admin. Berkas tersimpan di UPLOAD_DIR. |
| GET | /recap | Rekap pribadi. HRD/admin dapat memasukkan `user_id` karyawan. |
| POST | /reports | HRD/admin. JSON berisi `title` dan periode. Menyimpan ringkasan dan rincian seluruh karyawan sebagai snapshot. |
| GET | /reports | HRD/admin. Laporan terbaru lebih dulu, berhalaman dengan `limit` dan `offset`. `q` mencari judul, `year` menyaring tahun periode, `start_date` dan `end_date` mencari periode yang sama persis. |
| GET | /reports/:id | HRD/admin. Metadata dan snapshot laporan. |
| GET | /reports/:id/export | HRD/admin. Workbook Excel berisi lembar Summary dan Details. |

Periode untuk rekap atau laporan dapat berupa `start_date` dan `end_date` (YYYY-MM-DD, inklusif, maksimum 366 hari) atau `month` (YYYY-MM). Bulan menggunakan cut-off kantor. Dengan cut-off 25, periode Maret mencakup 25 Februari sampai 24 Maret. Untuk bulan pendek, tanggal cut-off maksimum adalah hari terakhir bulan itu.

Rincian memuat kehadiran harian, jenis izin disetujui, dan waktu lembur. Ringkasan menghitung hari kerja Senin–Jumat dengan pengecualian kalender libur kantor, jumlah WFH/WFO, keterlambatan, izin per jenis, hari kerja tanpa presensi atau izin, hari dengan durasi kerja penuh, dan menit lembur yang telah selesai. Simpan laporan sesudah periode berakhir agar hari mendatang tidak dihitung sebagai hari kerja kosong.

Uji integrasi menggunakan `TEST_DATABASE_URL` dan membuat skema PostgreSQL sementara. Jalankan `go test ./internal/report`.
