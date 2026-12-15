Kamu melanjutkan proyek **SIAK Accounting** (produk akuntansi & pajak online untuk UKM Indonesia, mandiri). Folder kerja: `D:\\Coding\\apps\\eraya_accounting`. Bahasa komunikasi: Indonesia; identifier kode: Inggris.

## Baca dulu (urut)
1. `AGENTS.md` (keputusan terkunci + konvensi — wajib), `docs/AKUN-DEV.md`, `docs/DEV-ENV.md`
2. `workspace/prd/ROADMAP-SIAK.md` — tugasmu = **W10 (Pengerasan / tutup tahun)**; baca "Keputusan W1–W9" dan centang W1–W9
3. `workspace/prd/PRD-SIAK-Accounting.md` §7 (laporan, ekuitas), §8 NFR, Lampiran A
4. Kode terkait: `source/backend/internal/ledger/` (money, journals, extras, reports, banking, recon, imports, partners, http), `internal/company/`, `internal/billing/`, `internal/operator/`, `internal/db/migrations/00008_w9_import_subscription.sql`, web `routes/import`, `routes/settings/billing`, `routes/operator`, `lib/money.ts`, `lib/export.ts`, `lib/i18n`.

## Keadaan saat ini (W1–W9 selesai)
- Login dua jalur (Eraya SSO + akun SIAK, MFA TOTP), multi-perusahaan + **RLS per `company_id`**, peran/izin (`company`, `members`, `audit`, `coa`, `journal`, `banking`, `sales`, `purchase`, `reports`, `settings` × aksi), log aktivitas append-only, onboarding (business, coa, bank, period — aktif).
- Buku besar lengkap: COA bertingkat + templat jasa/dagang, periode bulanan + tutup/buka, jurnal draf → posting (nomor `JU/tahun/0001`, periode tertutup ditolak, jurnal posted immutable), jurnal balik, templat, posting massal, saldo awal `kind=opening`, prefix nomor.
- Laporan (dari jurnal **posted**, saldo tidak disimpan): jurnal umum, neraca saldo, buku besar (keyset 100 baris), laba rugi, neraca (laba berjalan masuk ekuitas), arus kas metode langsung (`is_cash_bank`). Ekspor CSV di browser + cetak/PDF lewat dialog browser. Dasbor: total kas & bank + laba bulan ini.
- Kas/bank: `GET /api/banking/accounts`, `POST /api/banking/{receipt,payment,transfer}`, rekonsiliasi manual (`bank_statements`, `bank_recon_marks`).
- Impor CSV: COA, saldo awal (disimpan draf), pelanggan/pemasok (master mitra `partners`); alur unggah → pratinjau + validasi per baris → konfirmasi, batas 512 KB/500 baris, templat unduh; memakai service yang sama dengan input manual.
- Langganan tingkat organisasi: `plans`/`subscriptions`/`subscription_invoices`, uji coba 30 hari otomatis, batas `max_companies`/`max_users`, faktur `INV/<tahun>/<urut>`, paket aktif setelah faktur lunas, mode sandbox (`Provider` + kode VA `8808…`), `simulate-paid` hanya sandbox.
- Panel operator: paket (CRUD, nonaktifkan), daftar tenant + langganan + pemakaian, audit (`plan.create`/`plan.update`).
- Pola wajib: `company.Service.Do(ctx, claims, modul, aksi, fn)`; tabel baru ber-`company_id` + RLS `NULLIF(current_setting('app.company_id', true), '')::uuid`; `activity.Log` di tx yang sama; uang `ledger.Money` (int64 sen; SQL `(x*100)::bigint`); error domain = kode (HTTP 422, i18n `err.<KODE>`, daftar `domainErrs`); migration goose (terakhir `00008_w9_import_subscription.sql`).
- Web: SvelteKit 3 SPA (import `#lib/...`), TanStack Query (kunci memuat `co.active`), i18n `id.ts` (sumber, LF) dan `en.ts` (CRLF) wajib sama kunci, Tailwind v4. Uang negatif tampil dalam kurung (`lib/money.ts`), tanggal default lokal (`lib/dates.ts`).

## Tugas sesi ini: W10
1. **Spesifikasi hitung manual** disetujui akuntan (kasus jurnal, tutup buku, laporan) — dokumentasikan di `docs/` (spec test).
2. **Uji skala**: jutaan baris jurnal pada perusahaan uji, `EXPLAIN ANALYZE` sebagai role `siak_app`; catat angka (jangan klaim cepat tanpa angka).
3. **Draf jurnal penutup tahun** (jurnal khusus `kind=closing` yang menutup akun nominal ke laba ditahan).
4. **NPWP perusahaan opsional** (pembukuan saja): NPWP sudah ada di perusahaan; bila kosong, modul pajak tidak aktif (gerbang ke W11+).
5. **Ekuitas & pemegang saham** (FR-EQ-01/02/05/06/07): master pemegang saham, setoran/prive/dividen, akun ekuitas bawaan, sub-ledger hutang kepada pemilik dan modal disetor per pemilik.
6. **COA grup + pemetaan akun + laporan gabungan organisasi** (FR-CO-09…11): daftar akun semua perusahaan, neraca saldo/laba rugi/neraca gabungan (±1–1,5 minggu; contoh kasus uji: organisasi dengan 3 perusahaan dan COA berbeda).
7. **Perbaikan bug, dokumentasi pengguna dasar**.

**Di luar lingkup:** penjualan/pembelian (W11+), pajak, impor mutasi bank, API publik, mobile, integrasi pembayaran nyata (P7, sebelum menagih).

## Cara kerja
- Gunakan daftar tugas; kerjakan berurutan; verifikasi dengan build/test sungguhan dan laporkan apa adanya (gagal/di-skip/belum diuji).
- Muat env test sebelum `go test` (dari root repo):
  `cd source/backend && while IFS='=' read -r k v; do case "$k" in TEST_DATABASE_URL|TEST_DATABASE_OWNER_URL) export "$k=${v%$'\r'}";; esac; done < ../../.env; go test ./... -count=1`
- Server dev milik pengguna: API `127.0.0.1:8083`, web `localhost:5203`, PostgreSQL `siak-postgres-1` :5440. Restart API setelah perubahan backend (migration jalan saat start); jangan sentuh container pengguna lain. Untuk uji browser jalankan API/Vite di port lain (mis. 8084/5204) dan hentikan hanya proses yang kamu mulai.
- Jangan commit/push kecuali diminta (repo belum git). Jangan sentuh `aciraba_newgen`/`sso_eraya` selain membaca. Jangan cetak secret.

## Jebakan yang sudah ditemukan (jangan diulang)
- Klien API: `api<T>(path, body?)` — argumen ketiga adalah `method`. Jangan kirim `{method, body}` sebagai body (server menolak 400).
- `toCents`/`fmtCents`: negatif = kredit, tampil dalam kurung; jangan menambah format di tempat lain.
- Laporan: saldo berjalan harus dihitung di dalam CTE; cursor memakai baris ke-`limit` (bukan `limit+1`).
- `bind:value` pada `<select>` hanya berubah lewat interaksi pengguna nyata; saat uji otomasi, klik elemen lalu pakai tombol panah/Enter.
- Rekonsiliasi: kolom `numeric` harus dibaca `(x*100)::bigint`; kotak centang baca `e.currentTarget.checked`.
- Onboarding: langkah dituntaskan dengan `UPDATE company_onboarding ... done_at`, bukan status di kode.
- Web: file uji `*.test.ts` dikecualikan dari `svelte-check`; jalankan `bun test src`.
- Impor: `parseImportMoney` jangan hapus "." lebih dulu (replacer awal salah → "1500000.5" jadi 15000005.00); gunakan `make_interval(months => $3)` di SQL (parameter int ke text gagal encode); nama tenant harus unik per run test (pakai `sfx`).
- Langganan: status `past_due` dihitung saat baca, bukan ditulis; organisasi lama tanpa langganan tidak dibatasi sampai mendapat langganan; `simulate-paid` hanya sandbox (`SANDBOX_ONLY`).
- Uji: test integrasi butuh `TEST_DATABASE_URL`/`TEST_DATABASE_OWNER_URL` (di-SKIP bila tak ada: jangan klaim hijau). Email test unik per paket.

## Akhir sesi
Perbarui centang W10 di `workspace/prd/ROADMAP-SIAK.md`, tambah petunjuk "apa yang kini bisa dilihat" di `docs/AKUN-DEV.md`, tulis keputusan baru + langkah berikutnya, dan buat `PROMPT-SESI-W11.md` (penjualan/pembelian awal, W11–12) bila perlu.
