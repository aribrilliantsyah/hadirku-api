# Kehadiran dan pengajuan

Seluruh rute memakai Bearer token dan prefix `/api/v2`. Tanggal kerja mengikuti jam server dalam zona Asia/Jakarta. Manager berarti admin atau HRD.

| Metode dan rute | Input / hasil |
|---|---|
| GET /office | Konfigurasi kantor |
| PUT /office | Manager. Objek lengkap dengan name, latitude, longitude, radius_m, annual_leave, cutoff_day, starts dan ends (HH:MM). |
| GET /holidays | Kalender libur kantor |
| PUT atau DELETE /holidays/:date | Manager. Gunakan tanggal YYYY-MM-DD dan body {"name":"Libur kantor"} untuk PUT. |
| GET atau POST /absence-types | Daftar jenis atau buat jenis baru (manager) dengan name dan cut_annual_leave. |
| PUT /absence-types/:id | Manager. Isi name, cut_annual_leave, active. Arsipkan dengan active=false. |
| POST /attendance/check-in | mode (wfo atau wfh), latitude, longitude. WFO memerlukan lokasi dalam radius kantor. WFH memerlukan izin akun. |
| POST /attendance/check-out | latitude, longitude. Shift WFO memerlukan lokasi kantor. |
| GET /attendance | Riwayat pribadi, 366 entri terakhir |
| POST /submissions | kind (absence atau overtime), work_date, reason, attachment opsional. absence memerlukan absence_type_id. Satu pengajuan aktif per jenis dan tanggal. |
| GET /submissions | 500 entri terakhir. Manager melihat seluruh pengajuan, pengguna lain melihat miliknya. |
| POST /submissions/:id/decision | status approved atau rejected oleh manager lain, cancelled oleh pemohon. Hanya dari pending. |
| GET /leave-balance | Sisa cuti pribadi tahun berjalan. Persetujuan mengurangi saldo tahun tanggal izin. |
| POST /overtime/start | Memerlukan lembur disetujui untuk hari ini dan shift selesai. Pada akhir pekan atau tanggal libur kantor, dapat mulai tanpa shift. |
| POST /overtime/:id/end | Akhiri sesi lembur aktif milik sendiri. ID adalah ID pengajuan lembur. |

Ubah kalender melalui endpoint holidays. Seed bawaan membuat konfigurasi kantor dan jenis Sakit, Cuti Tahunan, Acara Keluarga. Perintah seed berikutnya mempertahankan perubahan manager.

Dashboard pribadi tersedia di GET /dashboard (jumlah hari izin/lembur disetujui dan sisa cuti tahun berjalan) dan GET /attendance/today (presensi serta semua pengajuan hari ini). Manager dapat menggunakan GET /attendance/monitor?date=YYYY-MM-DD untuk memantau seluruh karyawan aktif, termasuk yang belum masuk, dan GET /leave-balances?year=YYYY untuk sisa cuti per karyawan. Tanpa parameter, masing-masing menggunakan tanggal atau tahun saat ini.

Jam masuk, jam pulang, dan tanggal kerja ditetapkan oleh PostgreSQL saat permintaan diproses. Klien menampilkan nilai `check_in` dan `check_out` dari respons API. Permintaan yang tertunda saat perangkat offline dicatat saat diproses server.
