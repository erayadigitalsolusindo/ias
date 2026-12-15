Kamu melanjutkan proyek **SIAK Accounting** (produk akuntansi & pajak online untuk UKM Indonesia, mandiri). Folder kerja: `D:\Coding\apps\eraya_accounting`. Bahasa komunikasi: Indonesia; identifier kode: Inggris.

## Baca dulu (urut)
1. `AGENTS.md` (keputusan terkunci + konvensi — wajib), `docs/AKUN-DEV.md`, `docs/DEV-ENV.md`
2. `workspace/prd/ROADMAP-SIAK.md` — tugasmu = **W9 (Impor & langganan)**; baca "Keputusan W7" dan centang W1–W8
3. `workspace/prd/PRD-SIAK-Accounting.md` — FR impor dan langganan, §8 NFR, Lampiran A
4. Kode terkait: `source/backend/internal/ledger/` (`accounts.go`, `journals.go`, `extras.go`, `reports.go`, `banking.go`, `recon.go`, `http.go`, `money.go`, `rules.go`, test `w7_test.go`/`banking_test.go`), `internal/company/` (peran, onboarding, panel operator `internal/operator`), web `routes/accounts`, `routes/journals`, `routes/reports/*`, `routes/banking`, `lib/money.ts`, `lib/export.ts`, `lib/i18n`.

## Keadaan saat ini (W1–W8 selesai)
- Login dua jalur (Eraya SSO + akun SIAK, MFA TOTP), multi-perusahaan + **RLS per `company_id`**, peran/izin (`company`, `members`, `audit`, `coa`, `journal`, `banking`, `sales`, `purchase`, `reports`, `settings` × `view/create/edit/delete/approve`), log aktivitas append-only, onboarding (business, coa, bank, period — semuanya aktif).
- Buku besar: COA bertingkat + templat jasa/dagang, periode bulanan + tutup/buka, jurnal draf → posting (nomor `JU/tahun/0001`, periode tertutup ditolak, jurnal posted immutable), jurnal balik, templat, posting massal, saldo awal `kind=opening`, prefix nomor.
- Laporan (semua dari jurnal **posted**, saldo tidak disimpan): jurnal umum, neraca saldo, buku besar (keyset 100 baris), laba rugi, neraca (laba berjalan masuk ekuitas), arus kas metode langsung (`is_cash_bank`). Ekspor CSV di browser + cetak/PDF lewat dialog browser (tanpa pustaka PDF). Dasbor beranda: total kas & bank + laba bulan ini.
- Kas/bank: `GET /api/banking/accounts`, `POST /api/banking/{receipt,payment,transfer}` (jurnal dibuat + diposting dalam satu transaksi lewat `postDraft`), rekonsiliasi manual (`bank_statements`, `bank_recon_marks`, `/banking/reconcile`).
- Pola wajib: `company.Service.Do(ctx, claims, modul, aksi, fn)`; tabel baru ber-`company_id` + RLS `NULLIF(current_setting('app.company_id', true), '')::uuid`; `activity.Log` di tx yang sama; uang `ledger.Money` (int64 sen; SQL `(x*100)::bigint`); error domain = kode (HTTP 422, i18n `err.<KODE>`, daftar `domainErrs`); migration goose `internal/db/migrations` (terakhir `00007_bank_recon.sql`).
- Web: SvelteKit 3 SPA (import `#lib/...`), TanStack Query (kunci memuat `co.active`), i18n `id.ts` (sumber, LF) dan `en.ts` (CRLF) wajib sama kunci, Tailwind v4. Uang negatif tampil dalam kurung (`lib/money.ts`), tanggal default lokal (`lib/dates.ts`).

## Tugas sesi ini: W9
1. **Impor Excel/CSV** (master saja): COA, saldo awal, pelanggan/pemasok. Putuskan pustaka dengan prinsip dependensi seminimal mungkin dan catat keputusannya. Minimal CSV (xlsx opsional bila pustaka Go ringan dipilih). Alur: unggah → pratinjau + validasi per baris (kode duplikat, akun induk tak ada, akun grup, saldo tidak balance) → konfirmasi → tulis lewat service yang sama dengan input manual (jangan bypass aturan). Batas ukuran file, jumlah baris, dan pesan galat per baris. Templat unduh (header + contoh).
2. **Langganan**: paket dinamis (nama, harga, batas perusahaan/pengguna, fitur), uji coba 30 hari, status langganan per organisasi, faktur langganan. Penyedia pembayaran **belum dipilih (P7)** — cari penyedia yang cocok (QRIS/VA Indonesia) sebelum menulis kode integrasi; bila belum ada kredensial, buat antarmuka + mode sandbox dan tandai jelas belum teruji ke penyedia nyata.
3. **Panel operator**: kelola paket, daftar tenant + langganan + status, audit. Perluas `internal/operator` dan `/operator` (halaman sudah ada untuk penangguhan perusahaan).
4. **Test**: unit aturan impor dan validasi langganan; integrasi lewat `siak_app` (RLS dua perusahaan, izin, impor tidak meninggalkan data separuh saat satu baris gagal — transaksi utuh atau laporan per baris); uji alur di browser.
5. **Dokumen**: centang W9 di roadmap + paragraf keputusan, butir baru di `docs/AKUN-DEV.md`, dan prompt sesi W10 (pengerasan / tutup tahun) bila perlu.

**Di luar lingkup:** penjualan/pembelian (W11+), pajak, impor mutasi bank, API publik, mobile.

## Cara kerja
- Kerjakan berurutan, verifikasi dengan build/test sungguhan, laporkan apa adanya (lulus/gagal/di-skip).
- Muat env test sebelum `go test` (dari root repo):
  `cd source/backend && while IFS='=' read -r k v; do case "$k" in TEST_DATABASE_URL|TEST_DATABASE_OWNER_URL) export "$k=${v%$'\r'}";; esac; done < ../../.env; go test ./internal/ledger/ -count=1`
- Server dev milik pengguna: API `127.0.0.1:8083`, web `localhost:5203`, PostgreSQL `siak-postgres-1` :5440. Restart API setelah perubahan backend (migration jalan saat start); jangan sentuh container pengguna lain.
- Jangan commit/push kecuali diminta (repo belum git). Jangan sentuh `aciraba_newgen`/`sso_eraya` selain membaca. Jangan cetak secret.

## Jebakan yang sudah ditemukan (jangan diulang)
- Klien API: `api<T>(path, body?)` — argumen ketiga adalah `method`. Jangan kirim `{method, body}` sebagai body (server menolak 400).
- `toCents`/`fmtCents`: negatif = kredit, tampil dalam kurung; jangan menambah format di tempat lain.
- Laporan: saldo berjalan harus dihitung di dalam CTE; cursor memakai baris ke-`limit` (bukan `limit+1`).
- `bind:value` pada `<select>` hanya berubah lewat interaksi pengguna nyata; saat uji otomasi, klik elemen lalu pakai tombol panah/Enter.
- Rekonsiliasi: kolom `numeric` harus dibaca `(x*100)::bigint`; kotak centang baca `e.currentTarget.checked`.
- Onboarding: langkah dituntaskan dengan `UPDATE company_onboarding ... done_at`, bukan status di kode.
- Web: file uji `*.test.ts` dikecualikan dari `svelte-check`; jalankan `bun test src`.
