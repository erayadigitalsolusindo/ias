Kamu melanjutkan proyek **SIAK Accounting**: software akuntansi & pajak online untuk UKM Indonesia (produk mandiri, setara Accurate Online). Folder kerja: `D:\Coding\apps\eraya_accounting`. Bahasa komunikasi: Indonesia; identifier kode: Inggris.

## Baca dulu (urut)
1. `AGENTS.md` (peta dokumen, keputusan terkunci, konvensi — wajib dipatuhi)
2. `docs/AKUN-DEV.md` (cara menjalankan + kredensial dev) dan `docs/DEV-ENV.md`
3. `workspace/prd/ROADMAP-SIAK.md` (tugasmu = **W4**; perhatikan W5 dan W6 yang bergantung padanya)
4. `workspace/prd/PRD-SIAK-Accounting.md` §7.1 (FR-CO-05), §7.2 (FR-GL-01…05, FR-GL-08), §8 (NFR), **Lampiran A**
5. Kode yang sudah ada: `source/backend/internal/{auth,company,rbac,activity,db}`, `source/web/src` (terutama `routes/+layout.svelte`, `lib/api.ts`, `lib/company.svelte.ts`, `lib/i18n`)

## Keadaan saat ini (R0 W1–W3 selesai, semua teruji)
- Backend Go (chi, pgx/v5, goose tertanam + kunci sesi, slog), PostgreSQL 16 dengan **RLS per `company_id`**; aplikasi konek sebagai `siak_app` (non-pemilik). Migration terakhir: `00003_company_access.sql`.
- Login dua jalur (Eraya SSO OIDC+PKCE dan akun SIAK sendiri + MFA TOTP), sesi: access token 15 menit (membawa `sub`, `jti`=sesi, `cid`=perusahaan aktif) + refresh cookie httpOnly.
- Perusahaan/organisasi, pindah perusahaan, peran + matriks hak akses (modul `coa`, `journal`, `banking`, `reports`, `settings`, … × aksi `view/create/edit/delete/approve`), undangan, log aktivitas append-only (`activity.Log` di transaksi yang sama), kerangka onboarding (`company_onboarding`: langkah `coa`, `bank`, `period` masih `available=false` di `company/service.go` → aktifkan saat modulnya jadi).
- Pola wajib untuk fitur bertenant: `company.Service.Do(ctx, claims, modul, aksi, fn)` (cek keanggotaan + izin, transaksi dengan `app.company_id`), tabel baru ber-`company_id` + `ENABLE ROW LEVEL SECURITY` + policy `NULLIF(current_setting('app.company_id', true), '')::uuid`, tulis `activity.Log` untuk setiap perubahan.
- Web: SvelteKit 3 SPA (import `#lib/...`, bukan `$lib`), Tailwind v4, TanStack Query (kunci query memuat `co.active`), i18n id/en lewat `t()`/`te()`, template Dreams Core hanya sebagai CSS statis (`static/template/dreams.css`; `<html data-theme="light">` wajib). Layout saat ini masih header sederhana.

## Keputusan yang sudah dikunci (jangan diperdebatkan ulang)
- Semua keputusan di `AGENTS.md`. Tambahan dari pemilik produk (2026-12-14): **COA dan jurnal manual dipercepat** supaya akuntansi cepat terlihat; ops (panel operator, staging, backup) digeser ke W6.
- **Tujuan minimal produk** (roadmap §1): onboarding (identitas bisnis → COA → akun bank → periode/tahun buku), jurnal manual, lalu Sales dan Purchase. W4 menyiapkan dua pertama + fondasi UI.
- Aturan buku besar: uang `NUMERIC(18,2)`; mata uang fungsional IDR; **posted immutable** (koreksi lewat jurnal balik, nanti W5); posting ditolak bila Σdebit ≠ Σkredit (`JOURNAL_UNBALANCED`), periode tertutup (`PERIOD_CLOSED`), < 2 baris, atau akun tidak aktif/bukan akun buku; aturan di service Go, bukan trigger; satu use-case = satu transaksi; efek samping setelah commit.
- Lampiran A PRD boleh dipakai sebagai **titik awal** inti buku besar (`D:\Coding\apps\aciraba_newgen\source\backend\internal\accounting\` dan web `routes\(app)\accounting\`): **baca saja, jangan ubah folder itu**; salin lalu ganti `tenant_id` → `company_id`, buang semua rujukan di luar akuntansi (modul/produk lain), sesuaikan ke pola `company.Service.Do` + RLS + i18n di atas. Nilai dulu kualitasnya (test, aturan); tulis ulang bila tidak cocok. Template UI: `D:\Coding\apps\aciraba_newgen\reference\template` hanya acuan visual.

## Tugas sesi ini: W4 — Layout + COA + jurnal manual
1. **Layout aplikasi**: sidebar (menu per modul sesuai izin pengguna — sembunyikan yang tak punya `view`), header dengan pemilih perusahaan + menu pengguna, dasbor (kartu onboarding tetap ada), halaman profil/penautan login (`FR-AUTH-04`: tautkan/lepas Eraya ↔ akun SIAK, tidak boleh melepas cara masuk terakhir). Visual mengacu Dreams Core; tanpa JS bawaan template. Endpoint baru bila perlu: izin efektif pengguna (`GET /api/me/permissions` untuk perusahaan aktif).
2. **COA** (FR-GL-01): tabel `accounts_coa` (nama bebas, mis. `gl_accounts`) bertenant: kode unik per perusahaan, nama, kelas (aset, kewajiban, ekuitas, pendapatan, HPP, beban, pendapatan lain, beban lain), induk (grup) vs akun buku, saldo normal diturunkan dari kelas, flag kas/bank, aktif. Aturan: nonaktifkan; tidak boleh dihapus bila punya anak atau jurnal. **Templat COA UKM (dagang & jasa)** dalam bahasa Indonesia, dipilih saat onboarding atau dari halaman COA. UI pohon akun + form; izin modul `coa`.
3. **Jurnal manual** (FR-GL-03/04/05 dasar): tabel jurnal + baris; draf → posting; nomor dokumen otomatis (urut per perusahaan per tahun, bisa diatur prefix — dasar FR-CO-05, boleh sederhana dulu); validasi seimbang/periode/akun; posted tidak bisa diubah/dihapus (service **dan** pembatasan di DB, mis. policy RLS restriktif/revoke seperti `activity_log`); saat posting tulis log aktivitas. UI: daftar jurnal (paginasi keyset), form baris debit/kredit dengan total & selisih langsung, tombol simpan draf/posting. Izin modul `journal` (`approve` = posting).
4. **Periode & tahun buku (dasar)** (FR-GL-02 awal): periode bulanan dihasilkan dari `fiscal_year_start_month`, status buka/tutup; jurnal hanya boleh di periode terbuka. (Tutup buku/buka kembali lengkap = W5.)
5. **Onboarding aktif**: langkah `coa` (selesai saat COA terisi/templat dipilih) dan `period` (periode terbentuk) menjadi `available=true` dan ditandai selesai otomatis; langkah `bank` boleh tetap "segera hadir" (kas/bank = W7–8) tetapi flag akun kas/bank di COA sudah ada.
6. **Test**: unit test aturan jurnal (tidak seimbang, periode tertutup, < 2 baris, akun tak aktif, immutability posted, hapus akun berjurnal), test isolasi RLS untuk tabel baru (dua perusahaan, lewat `siak_app`), test izin (pengguna tanpa izin `journal.approve` tak bisa posting). Test integrasi di-SKIP bila `TEST_DATABASE_URL` tak ada — **jangan menyatakan hijau tanpa env itu**.
7. CI lokal (`scripts/ci.ps1`) hijau; i18n id/en lengkap; uji alur di browser (login → pilih templat COA → buat jurnal → posting).

**Di luar lingkup:** tutup buku/buka kembali, jurnal balik, templat jurnal, posting massal, saldo awal (W5); panel operator/staging/backup (W6); laporan, kas/bank (W7–8); penjualan/pembelian (R2); pajak; kurs; COA grup organisasi (W10).

## Cara kerja
- Gunakan daftar tugas; kerjakan berurutan; verifikasi dengan menjalankan build/test sungguhan dan laporkan hasil apa adanya (termasuk yang gagal/di-skip).
- Jangan commit/push kecuali diminta. Repo ini belum git; tanyakan sebelum `git init`.
- Jangan menyentuh `D:\Coding\apps\aciraba_newgen` dan `D:\Coding\apps\sso_eraya` selain membaca.
- **Jangan mencetak secret ke chat/log/commit** (`.env`, `SSO_CLIENT_SECRET`, `SECRET_KEY`). Kredensial dev ada di `docs/AKUN-DEV.md` (git-ignored); membaca berkas itu/`AKUN.md` untuk pengujian lokal perlu izin pengguna bila sistem menolaknya.
- Akhir sesi: perbarui centang W4 di `workspace/prd/ROADMAP-SIAK.md`, tambah petunjuk jalan ke `docs/AKUN-DEV.md` (apa yang kini bisa dilihat), tulis ringkasan keputusan baru dan langkah berikutnya (W5).
