# Akun dan autentikasi

Seed menyalin 20 profil contoh beserta kode pegawai, peran dan izin WFH. Setel SEED_ADMIN_PASSWORD (12–72 byte) untuk akun admin pada seed pertama. Akun lain memperoleh sandi acak tersendiri dan dapat menggunakan pemulihan melalui email atau sandi yang ditetapkan admin. Menjalankan seed lagi mempertahankan sandi dan profil yang telah ada.

Semua rute memakai awalan /api/v2. Kirim JSON dan gunakan Authorization Bearer pada rute privat.

| Metode dan rute | Akses dan isi |
|---|---|
| POST /auth/login | username, password, device_id jika diwajibkan. Mengembalikan access_token selama 12 jam. |
| POST /auth/logout | Mengakhiri sesi saat ini. |
| POST /auth/recovery | email. Mengirim token sekali pakai selama 15 menit, paling sering sekali per menit per akun. |
| POST /auth/recovery/confirm | token, new_password. Mengakhiri semua sesi. |
| GET /me | Profil sendiri. |
| PUT /me/password | current_password dan new_password. |
| GET /users | Admin. Daftar berhalaman; `q` mencari nama, username, email, atau kode pegawai. Filter `role`, `active`, dan `supervisor_id` (0 untuk tanpa atasan). Urutan `id`, `name`, atau `newest`. Setiap baris memuat nama atasan, status perangkat, dan jumlah anggota tim. |
| GET /users/hierarchy | Admin. Semua akun aktif yang punya atasan atau anggota tim, untuk bagan struktur atasan. |
| GET /users/{id} | Admin, HRD atau pemilik akun. |
| POST /users | Admin mengirim username, password, name, email, role, can_wfh, device_required dan supervisor_id (opsional). |
| PUT /users/{id} | Admin mengirim name, email, role, can_wfh, device_required, supervisor_id dan active. Pakai active=false untuk menonaktifkan. |
| PUT /users/{id}/password | Admin mengatur new_password. |
| DELETE /users/{id}/device | Admin mereset perangkat terdaftar dan mengakhiri sesi. |

Pemulihan email memerlukan SMTP_ADDRESS (host:port untuk STARTTLS), SMTP_FROM, dan bila perlu SMTP_USERNAME serta SMTP_PASSWORD. Peran yang tersedia adalah admin, hrd, karyawan. Sandi baru minimal 12 karakter dan maksimal 72 byte.

Profil pada GET /me, GET /users/{id}, dan daftar pengguna memuat `user_code`, `phone`, `address`, `description`, `started_work_at` (YYYY-MM-DD atau null), dan `profile_picture` (ID upload privat atau null). Admin dapat mengirim keenam field ini pada POST dan PUT pengguna. PUT mengganti seluruh profil. Field opsional yang kosong atau dihilangkan mengosongkan nilai sebelumnya. Kode pegawai harus unik, dan foto harus merujuk upload JPEG/PNG. Akun seed memuat profil contoh; foto default ditampilkan oleh klien saat profile_picture bernilai null.

## Atasan langsung

Setiap pengguna boleh punya satu atasan langsung (`supervisor_id`), dan atasan itu boleh punya atasan lagi. Peran tidak membatasi posisi dalam struktur atasan: karyawan, HRD, dan admin dapat berada di tingkat mana pun. Atasan harus akun aktif, bukan diri sendiri, dan tidak boleh membentuk lingkaran; pelanggaran mengembalikan `422 invalid_supervisor`. Kosongkan atau kirim 0 untuk menghapus atasan. Seed pertama memberi contoh struktur `demo04` (HRD) → `demo05` → `demo06` → `demo07`, `demo08`, serta `demo05` → `demo09` → `demo10`.
