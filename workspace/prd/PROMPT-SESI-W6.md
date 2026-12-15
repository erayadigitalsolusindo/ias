Kamu melanjutkan proyek **SIAK Accounting**: software akuntansi & pajak online untuk UKM Indonesia (produk mandiri, setara Accurate Online). Folder kerja: `D:\Coding\apps\eraya_accounting`. Bahasa komunikasi: Indonesia; identifier kode: Inggris.

## Baca dulu (urut)
1. `AGENTS.md` (peta dokumen, keputusan terkunci, konvensi — wajib dipatuhi)
2. `docs/AKUN-DEV.md` dan `docs/DEV-ENV.md`
3. `workspace/prd/ROADMAP-SIAK.md` — tugasmu = **W6 (Operasional)**; baca blok "Keputusan W4" dan "Keputusan W5"
4. `workspace/prd/PRD-SIAK-Accounting.md` §8 (NFR: ketersediaan, backup, keamanan, observabilitas) dan bagian operator/langganan bila ada
5. Kode: `source/deploy/` (compose dev, initdb), `source/backend/cmd/api/main.go`, `internal/platform/httpx/` (health), `internal/db/`, `internal/config/`, `scripts/ci.ps1`

## Keadaan saat ini (W1–W5 selesai, semua teruji)
- Ada: login dua jalur, multi-perusahaan + RLS, peran/izin, log aktivitas, COA, periode (tutup/buka kembali), jurnal manual (draf → posting, balik, templat, posting massal), saldo awal, prefix nomor. Test integrasi butuh `TEST_DATABASE_URL`/`TEST_DATABASE_OWNER_URL` (di-SKIP bila tak ada: jangan menyatakan hijau tanpanya).
- Pola wajib tetap: akses tenant lewat `company.Service.Do`; tabel bertenant ber-RLS dengan `NULLIF(current_setting('app.company_id', true), '')::uuid`; log aktivitas di tx yang sama; aplikasi konek sebagai `siak_app` (non-pemilik).
- Pitfall: query ke `roles`/`role_permissions` di luar `db.WithCompany` kosong (RLS); import web `#lib/...`; i18n `id.ts` (sumber, LF) dan `en.ts` (CRLF) wajib sama kuncinya.

## Keputusan yang sudah dikunci
Semua di `AGENTS.md` dan blok keputusan W4/W5 di roadmap. Panel operator **terpisah dari peran perusahaan**: operator adalah akun platform (bukan anggota perusahaan); data lintas-tenant dibaca lewat jalur direktori/koneksi pemilik yang eksplisit, **tidak** dengan melonggarkan RLS tabel bertenant.

## Tugas sesi ini: W6 — Operasional
1. **Peran operator**: penanda akun operator (mis. tabel `platform_operators` atau flag, tanpa RLS = tabel direktori), middleware `RequireOperator`, semua aksi operator masuk log audit terpisah (append-only). Putuskan dan catat cara memberi/mencabut peran operator (CLI/SQL, bukan UI publik).
2. **Panel operator minimal** (`/operator`, hanya untuk operator): daftar organisasi/perusahaan (nama, tanggal dibuat, jumlah anggota, jumlah jurnal, aktivitas terakhir), status (aktif/ditangguhkan). Aksi **tangguhkan/aktifkan** perusahaan: perusahaan ditangguhkan ditolak di `company.Service.Do` (kode `COMPANY_SUSPENDED`, kunci i18n). Tanpa melihat isi pembukuan.
3. **Health check** diperkuat: `/healthz` (liveness) dan `/readyz` (DB + Redis + migration terbaru), tanpa membocorkan detail ke publik; test.
4. **Backup harian**: skrip `pg_dump` terjadwal (compose/cron) dengan retensi, plus **skrip uji pulih** (restore ke DB sementara, verifikasi jumlah baris tabel kunci dan RLS tetap aktif). Dokumentasikan RPO/RTO yang dicapai.
5. **Deploy staging**: compose/manifest untuk staging di `accounting.erayadigital.co.id` (atau subdomain staging), reverse proxy yang menyatukan origin web+API (`/api`, `/auth/eraya`), cookie refresh `siak_rt` Path=/api/auth, env contoh tanpa secret, migrasi otomatis sebelum API melayani. Jangan deploy sungguhan tanpa konfirmasi pengguna; siapkan artefak + panduan, uji `docker compose up` lokal.
6. **Cadangan libur akhir tahun + perbaikan**: catat bug/utang teknis W1–W5 yang ditemukan (daftar di roadmap), perbaiki yang kecil. Kandidat: pesan sisa ("Templat tersimpan") di form jurnal yang tidak hilang saat pindah halaman; laporan ke operator bila migration gagal.
7. **Test**: unit (aturan penangguhan, middleware operator); integrasi lewat `siak_app` (operator vs non-operator, perusahaan ditangguhkan ditolak, operator tak bisa membaca baris jurnal tenant lewat jalur panel, RLS tabel baru). Pakai awalan email unik per paket test (test antar-paket paralel pada DB yang sama).
8. CI lokal (`scripts/ci.ps1`) hijau dengan env test dimuat; i18n id/en lengkap; uji panel operator di browser.

**Di luar lingkup:** laporan keuangan dan kas/bank (W7–8); impor dan langganan berbayar (W9); penjualan/pembelian; pajak.

## Cara kerja
- Gunakan daftar tugas; kerjakan berurutan; verifikasi dengan build/test sungguhan dan laporkan hasil apa adanya (termasuk yang gagal/di-skip/belum diuji).
- Muat env test sebelum `go test` (lihat `docs/AKUN-DEV.md`); DB dev dan Docker sudah ada (`siak-postgres-1`, port 5440). Server dev di :8083/:5203 mungkin milik pengguna: jangan dihentikan; untuk uji browser jalankan API/Vite sendiri di port lain (mis. 8084/5204 dengan konfigurasi Vite sementara, hapus setelahnya) dan hentikan hanya proses yang kamu mulai.
- Jangan commit/push kecuali diminta. Repo ini belum git; tanyakan sebelum `git init`.
- Jangan menyentuh `D:\Coding\apps\aciraba_newgen` dan `D:\Coding\apps\sso_eraya` selain membaca.
- **Jangan mencetak secret ke chat/log/commit** (`.env`, `SSO_CLIENT_SECRET`, `SECRET_KEY`).
- Akhir sesi: perbarui centang W6 di `ROADMAP-SIAK.md`, tambah petunjuk "apa yang kini bisa dilihat" di `docs/AKUN-DEV.md`, tulis keputusan baru dan langkah berikutnya (W7–8 laporan & kas/bank), dan buat `PROMPT-SESI-W7.md`.
