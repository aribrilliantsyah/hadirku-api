# Kehadiran dan pengajuan

Seluruh rute memakai Bearer token dan prefix `/api/v2`. Tanggal kerja mengikuti jam server dalam zona Asia/Jakarta. Manager berarti admin atau HRD.

| Metode dan rute | Input / hasil |
|---|---|
| GET /office | Konfigurasi kantor |
| PUT /office | Manager. Objek lengkap dengan name, latitude, longitude, radius_m, annual_leave, cutoff_day, starts dan ends (HH:MM). |
| GET /holidays | Kalender libur kantor, berhalaman. Filter `year`, cari nama dengan `q`. |
| PUT atau DELETE /holidays/:date | Manager. Gunakan tanggal YYYY-MM-DD dan body {"name":"Libur kantor"} untuk PUT. |
| GET atau POST /absence-types | Daftar jenis atau buat jenis baru (manager) dengan name dan cut_annual_leave. |
| PUT /absence-types/:id | Manager. Isi name, cut_annual_leave, active. Arsipkan dengan active=false. |
| POST /attendance/check-in | mode (wfo atau wfh), latitude, longitude. WFO memerlukan lokasi dalam radius kantor. WFH memerlukan izin akun. |
| POST /attendance/check-out | latitude, longitude. Shift WFO memerlukan lokasi kantor. |
| GET /attendance | Riwayat pribadi berhalaman. Filter `from`, `to`, `mode`; urutan `newest` atau `oldest`. |
| POST /submissions | kind (absence atau overtime), work_date, reason, attachment opsional. absence memerlukan absence_type_id dan selalu untuk diri sendiri. Atasan mengirim user_id anggota tim langsung untuk lembur. Satu pengajuan aktif per jenis dan tanggal. |
| GET /submissions | Berhalaman. Manager melihat seluruh pengajuan, pengguna lain melihat miliknya dan yang ia ajukan untuk tim. `scope=mine` hanya milik sendiri, `scope=filed` hanya yang diajukan untuk orang lain. Filter `kind`, `status`, `from`, `to`, `user_id`; `q` mencari nama, alasan, atau jenis izin. |
| GET /team | Anggota tim langsung beserta presensi dan izin hari ini, berhalaman. `q` mencari nama atau username, `state` menyaring status, `counts` memuat jumlah per status. Dipakai untuk memilih anggota saat mengajukan lembur. |
| GET /approvals | Pengajuan yang menunggu persetujuan pengguna, berhalaman, terlama lebih dulu. Filter `kind`, cari `q`. `total` adalah jumlah yang perlu diputuskan. |
| GET /approvals/decided | Tahap yang sudah diputuskan pengguna, terbaru lebih dulu. Filter `kind` dan `decision`, cari `q`. |
| GET /submissions/:id/approvals | Tahap persetujuan beserta status dan siapa yang memutuskan. |
| POST /submissions/:id/decision | approved atau rejected oleh penyetuju tahap yang sedang berjalan. cancelled oleh karyawan atau atasan yang mengajukan. Hanya dari pending. |
| GET /leave-balance | Jatah cuti pribadi tahun berjalan. Cuti yang disetujui mengurangi jatah tahun tanggal cuti. |
| POST /overtime/start | Memerlukan lembur disetujui untuk hari ini dan shift selesai. Pada akhir pekan atau tanggal libur kantor, dapat mulai tanpa shift. |
| POST /overtime/:id/end | Akhiri sesi lembur aktif milik sendiri. ID adalah ID pengajuan lembur. |

Ubah kalender melalui endpoint holidays. Seed bawaan membuat konfigurasi kantor dan jenis Sakit, Cuti Tahunan, Acara Keluarga. Perintah seed berikutnya mempertahankan perubahan manager.

Dashboard pribadi tersedia di GET /dashboard (jumlah hari izin/lembur disetujui dan jatah cuti tahun berjalan) dan GET /attendance/today (presensi serta semua pengajuan hari ini). Manager dapat menggunakan GET /attendance/monitor?date=YYYY-MM-DD untuk memantau seluruh karyawan aktif, termasuk yang belum masuk, dan GET /leave-balances?year=YYYY untuk jatah cuti per karyawan. Tanpa parameter, masing-masing menggunakan tanggal atau tahun saat ini. Keduanya berhalaman dan bisa dicari dengan `q`. Pantau kehadiran menerima `state` (`missing`, `late`, `present`, `leave`, `attended`) dan urutan `followup` (belum absen lebih dulu), `name`, `check_in`, atau `late`.

Jam masuk, jam pulang, dan tanggal kerja ditetapkan oleh PostgreSQL saat permintaan diproses. Klien menampilkan nilai `check_in` dan `check_out` dari respons API. Permintaan yang tertunda saat perangkat offline dicatat saat diproses server.

## Alur persetujuan bertahap

- Izin (sakit, cuti, dan jenis lain) diajukan karyawan sendiri.
- Lembur karyawan yang punya atasan diajukan atasan langsungnya. Atasan dan karyawan tanpa atasan mengajukan lembur sendiri.
- Pengajuan disetujui satu per satu oleh setiap atasan aktif di atas karyawan. Atasan yang mengajukan tidak perlu menyetujui lagi.
- Tahap akhir adalah HRD. Bila atasan paling atas adalah HRD atau admin, persetujuannya menjadi tahap akhir. Karyawan tanpa atasan langsung menunggu HRD atau admin yang tidak punya atasan.
- HRD atau admin tanpa atasan boleh menyetujui pengajuannya sendiri. HRD yang punya atasan menunggu persetujuan atasannya seperti karyawan lain.
- Jika ditolak di tahap mana pun, pengajuan selesai. Jatah cuti dan presensi diperiksa pada tahap akhir.

Pengajuan yang masih pending sebelum fitur ini menunggu satu keputusan HRD.
