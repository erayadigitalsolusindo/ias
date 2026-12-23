# Peralihan: login IAS lewat Eraya HR (`SSO_PROVIDER=hr`)

Untuk instalasi yang username dan kata sandinya dikelola Eraya HR. Tanpa `SSO_PROVIDER`, IAS bekerja seperti biasa dan dokumen ini tidak berlaku.

> **Tidak bisa dibalik:** kata sandi dan MFA lokal yang sudah dihapus tidak kembali saat `SSO_PROVIDER` dikosongkan.

## Yang berubah

- Membuka IAS tanpa sesi langsung diteruskan ke login Eraya HR. Form email dan kata sandi IAS ada di **`/login?lokal=1`**: beri tahu pemilik dan pengelola platform alamat ini untuk masuk saat HR mati. Halaman login IAS juga tetap tampil bila login gagal, setelah keluar dari sesi sandi lokal, dan untuk penerima undangan.
- Di halaman login itu ada satu tombol "Masuk lewat Eraya HR"; tombol Google hilang. Opsi whitelabel "sembunyikan masuk dengan Eraya" tidak berlaku.
- Saat anggota masuk lewat HR, sandi lokal, MFA lokal, kode pemulihan, dan sesi yang dibuka dengan sandi lokal dihapus.
- Akun itu tidak bisa membuat sandi lagi (lupa, reset termasuk tautan yang sudah terkirim, atau ganti sandi) dan tidak bisa melepas tautan HR: `managed_by_hr`. Halaman lupa kata sandi tetap memberi jawaban yang sama untuk semua email.
- Akun itu juga tidak bisa membuat perusahaan baru di IAS (`forbidden`), karena pembuatnya menjadi pemilik dan pemilik boleh punya sandi lokal. Perusahaan baru dibuat oleh pemilik yang sudah ada.
- **Dikecualikan:** pemilik perusahaan mana pun, dan semua baris `platform_operators`. Mereka memakai sandi lokal bila HR mati.
- Peran dibaca saat itu juga. Anggota yang menjadi pemilik langsung boleh membuat sandi lokal (Keamanan atau Lupa kata sandi). Pemilik yang diturunkan langsung ditolak login sandinya, dan sandinya dihapus saat login HR berikutnya.
- Akun yang belum pernah masuk lewat HR belum terpengaruh.

Mematikan akun di HR tidak mencabut pemilik atau pengelola platform: cabut perannya di IAS.

## Langkah

1. Cadangkan database. Pasang versi baru (migrasi `00060`) tanpa `SSO_PROVIDER`. Pastikan setiap pemilik dan pengelola platform punya sandi lokal yang sudah dicoba. Beri scope `members:write` dan `roles:write` ke kunci API milik HR (Pengaturan → API).
2. Beri akses IAS di HR (`/members`), lalu cari akun yang belum siap. Kedua skrip hanya membaca:

   ```bash
   psql "$HR_DATABASE_OWNER_URL" -qAt -f eraya_hr/scripts/akun-untuk-ias.sql > akun-hr.txt
   psql "$IAS_DATABASE_OWNER_URL" -q -v hr="$(cat akun-hr.txt)" -f eraya_accounting/scripts/akun-belum-di-hr.sql
   rm akun-hr.txt
   ```

   Hasil kosong = semua siap. Penautan memakai email yang sama dan terverifikasi di HR.
3. Nyalakan server OIDC HR dan `cmd/worker` HR (env di `eraya_hr/docs/PERALIHAN-LOGIN-IAS.md` langkah 3).
4. Isi `.env` IAS lalu mulai ulang API:

   ```
   SSO_PROVIDER=hr
   SSO_ISSUER=https://hr.contoh.id/api/oidc
   SSO_CLIENT_ID=ias
   SSO_CLIENT_SECRET=<sama dengan IAS_SSO_CLIENT_SECRET di HR>
   SSO_REDIRECT_URI=https://ias.contoh.id/auth/eraya/callback
   ```

   `SSO_ISSUER` harus sama persis dengan `<WEB_BASE_URL HR>/api/oidc`. `SSO_PROVIDER` selain `hr`, atau `hr` tanpa `SSO_ISSUER`/`SSO_CLIENT_ID`, menggagalkan start.
5. Uji satu anggota (masuk dari portal HR, logout dua arah, sandi lama ditolak) dan satu pemilik (sandi lokal), baru umumkan.

## Membatalkan

Kosongkan `SSO_PROVIDER`, kembalikan `SSO_*` lama, mulai ulang API. Di HR, kosongkan `OIDC_SIGNING_KEY`. Anggota yang sandinya sudah dihapus membuat sandi baru lewat Lupa kata sandi. Karyawan dengan email semu HR (`@tanpa-email.invalid`) tidak bisa menerima email reset; undang ulang dengan email asli.
