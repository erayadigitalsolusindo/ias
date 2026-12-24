# SIAK Accounting — Agent Handoff

> Pintu masuk ringkas. Bahasa komunikasi: **Indonesia**; identifier kode: Inggris. Produk **berdiri sendiri** (tanpa ketergantungan ke produk lain).

## Peta dokumen
| Berkas | Isi |
|---|---|
| `workspace/prd/PRD-SIAK-Accounting.md` | PRD induk (§5 model, §6 auth, §8 NFR) |
| `workspace/prd/PRD-SIAK-Pajak.md` | Pajak (mulai R2) |
| `workspace/prd/ROADMAP-SIAK.md` | Jadwal + centang; perbarui di akhir sesi |
| `docs/DEVELOPER.md` | Panduan lengkap developer: arsitektur, aturan, modul, database, API, resep menambah fitur |
| `docs/DEV-ENV.md` | Menjalankan dev, port, test |
| `docs/PERALIHAN-LOGIN-HR.md` | Mengalihkan login ke Eraya HR (`SSO_PROVIDER=hr`) dan membatalkannya |
| `workspace/prd/PROMPT-SESI-W19.md` | Prompt W19 (multi-mata uang + kurs) — **selesai**; lihat *Keputusan W19* di ROADMAP |
| `workspace/prd/PROMPT-SESI-W21.md` | Prompt W21–22 (faktur pajak keluaran) — **selesai**; lihat *Keputusan W21–22* di ROADMAP |
| `docs/AKUN-DEV.md` | Kredensial dev + langkah menjalankan (git-ignored) |

## Keputusan terkunci
- Stack: Go (chi, pgx/v5, goose, slog) · PostgreSQL 16 + **RLS per `company_id`** · Redis · SvelteKit SPA (adapter-static) + TanStack Query + Tailwind v4 + bits-ui + zod · UI acuan Dreams Core · i18n id (sumber)/en.
- Model: Akun ─ Keanggotaan ─ Organisasi (langganan) ─ Perusahaan (satu set buku). NPWP opsional. Mata uang fungsional selalu IDR.
- Login dua jalur: Eraya SSO (OIDC + PKCE S256; identitas `(issuer, sub)`) dan akun SIAK sendiri (email+password, MFA TOTP); ditautkan lewat email terverifikasi, satu `sub` per issuer per akun (`auth.ResolveSSO`). Server SSO mengatur anggota dan logout lewat scope kunci API `members:write` (`company/api_members.go`, lihat DEVELOPER §8 dan API publik), dan izin tiap peran lewat `roles:write`. `SSO_PROVIDER=hr`: halaman login diteruskan ke HR (`hrLogin.ts`; sandi lokal di `/login?lokal=1`); sandi akun tertaut dihapus dan diatur di Eraya HR, kecuali pemilik perusahaan dan pengelola platform; jalur baru yang mengisi sandi atau melepas tautan wajib memeriksa `hrManaged` (`auth/hr_password.go`).
- Perusahaan dengan `SSO_PROVIDER=hr`: ditambah di Eraya HR, bukan di IAS (tombol Tambah Perusahaan membuka HR). HR memanggil `PUT /api/v1/hr/companies/{id}` (`company/api_companies.go`), ditandatangani `SSO_CLIENT_SECRET` (≥ 32 karakter), untuk membuat, menautkan, atau memperbarui; `companies.hr_company_id` unik. Nama, kode, dan NPWP perusahaan tertaut hanya diubah di HR (`MANAGED_BY_HR`). Tanpa `SSO_PROVIDER=hr` IAS berjalan sendiri seperti biasa.
- Whitelabel dengan `SSO_PROVIDER=hr`: diatur di Eraya HR, yang mengirimnya ke `PUT /api/v1/hr/brand` (tanda tangan sama); `PUT /api/operator/brand` menjawab 409 `BRAND_MANAGED_BY_HR`.
- IAS juga dijual tanpa HR (`SSO_PROVIDER` kosong): teks atau tombol yang menyebut Eraya HR wajib bersyarat `isHr()`/`portalUrl()`; dokumentasi API menyaringnya lewat `endpointsFor` dan `withoutHr`.

## Konvensi
- `company_id` & user dari token di server, bukan body. Akses data tenant hanya lewat `db.WithCompany`.
- Uang `NUMERIC(18,2)`; satu use-case = satu transaksi; aturan bisnis di service Go, bukan trigger; jurnal posted immutable; log aktivitas append-only dalam transaksi yang sama.
- Pengecualian sadar: **Danger Zone** (`ledger/clear.go`, khusus pemilik) menghapus data per modul termasuk jurnal posted dan mutasi stok, hanya lewat fungsi DB `clear_journals`/`clear_stock_moves`. Tabel dokumen atau jurnal otomatis baru wajib didaftarkan di `clearModules`.
- Tabel bertenant: `company_id uuid NOT NULL`, `ENABLE ROW LEVEL SECURITY`, policy memakai `NULLIF(current_setting('app.company_id', true), '')::uuid` (tanpa NULLIF, koneksi pool yang pernah dipakai error cast).
- Dua jenis tabel: **bertenant** (punya `company_id`, RLS, diakses lewat `db.WithCompany`/`company.Service.Do` yang juga memeriksa keanggotaan+izin) dan **direktori** (akun, organisasi, perusahaan, keanggotaan, undangan: tanpa RLS, dijaga service dengan filter akun/token). Perusahaan aktif ada di token (`cid`), diganti lewat `/api/session/company`.
- Log aktivitas: `activity.Log` di tx yang sama; tabel hanya boleh INSERT/SELECT.
- Aplikasi konek sebagai `siak_app` (non-pemilik); migration sebagai pemilik (`DATABASE_OWNER_URL`).
- Teks UI hanya lewat kamus `src/lib/i18n` (id.ts sumber). **Setiap teks baru wajib langsung diisi di lima bahasa** (id, en, ja, ko, zh), termasuk judul kolom CSV; kunci yang kurang atau teks yang ditulis langsung di halaman menggagalkan `bun run check` dan `i18n.test.ts`. Tanggal diformat dengan `i18n.locale`. Import web: `#lib/...` (SvelteKit 3, bukan `$lib`).
- Secret tidak boleh di repo/chat/log. `.env` git-ignored; contoh di `.env.example`.
- Jangan sentuh `aciraba_newgen` / `sso_eraya` kecuali baca.
