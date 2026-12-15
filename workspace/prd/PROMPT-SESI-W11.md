Kamu melanjutkan proyek **SIAK Accounting** (akuntansi & pajak online untuk UKM Indonesia, mandiri). Folder kerja: `D:\\Coding\\apps\\eraya_accounting`. Bahasa komunikasi: Indonesia; identifier kode: Inggris.

## Baca dulu (urut)
1. `AGENTS.md` (keputusan terkunci + konvensi), `docs/AKUN-DEV.md` (butir 32–36 = W10), `docs/DEV-ENV.md`
2. `workspace/prd/ROADMAP-SIAK.md` — "Keputusan W10" dan sisa W10
3. `docs/UJI-SKALA.md`, `docs/SPEK-HITUNG-MANUAL.md`, `docs/PANDUAN-PENGGUNA.md`
4. PRD Accounting §7, Lampiran A; PRD Pajak (R2) untuk W11–12
5. Kode: `source/backend/internal/ledger/` (`closing.go`, `equity.go`, `equity_http.go`), `internal/group/`, `internal/company/` (`tax_enabled`), migration `00009_w10_equity_closing_group.sql`.

## Keadaan saat ini
W1–W9 selesai. **W10 backend selesai** (jurnal penutup tahun, ekuitas/pemegang saham, COA grup + laporan gabungan, `tax_enabled`, uji skala 1 juta jurnal, dokumen). Layar web W10 juga sudah ada (`/settings/periods` tombol penutup, `/equity`, `/group`) dan dicoba di browser. **Yang BELUM**: persetujuan akuntan atas `SPEK-HITUNG-MANUAL.md`, uji di browser, layar `tax_enabled`, pengujian layar dengan peran selain owner.

## Tugas sesi ini
1. **Poles layar W10**: ekspor CSV/cetak untuk laporan gabungan, hapus/nonaktifkan pemegang saham dan akun grup, tampilan akun yang belum dipetakan. Uji di browser pada port lain (API 8084, Vite 5204; vite.config perlu salinan sementara karena proxy 8083).
2. **W11–12**: master pelanggan/pemasok/barang-jasa/satuan/kategori, profil pajak perusahaan (NITKU), `tax_rules` + `tax_codes` bertanggal berlaku (status `needs_review`→`verified`), penomoran dokumen dapat diatur. Modul pajak hanya aktif bila `tax_enabled`.
3. Bila waktu: indeks/denormalisasi laporan sesuai `docs/UJI-SKALA.md`, eliminasi antar perusahaan pada laporan gabungan.

## Cara kerja & jebakan
Sama seperti prompt W10 (daftar tugas, verifikasi nyata, jujur soal yang gagal/di-skip). Env test: dari `source/backend`, muat `TEST_DATABASE_URL`/`TEST_DATABASE_OWNER_URL` dari `../../.env` lalu `go test ./... -count=1`. Jangan commit kecuali diminta; jangan sentuh `aciraba_newgen`/`sso_eraya`; jangan cetak secret. Server dev pengguna: API `127.0.0.1:8083`, web `localhost:5203`, PostgreSQL `siak-postgres-1` :5440 (DB uji `siak_test`).
- Klien API: `api<T>(path, body?)`, argumen ketiga = method. `bind:value` pada `<select>` baru berubah lewat interaksi nyata saat uji otomasi.
- Jebakan W10: `journals_kind_check`/`journals_kind_link` kini mengizinkan `closing`; laporan laba rugi dan `nominalBalances` mengecualikan jurnal penutup + pembaliknya; `group_account_map` tanpa `company_id` (tulis lewat transaksi perusahaan, baca dari pool).

## Akhir sesi
Perbarui centang di ROADMAP, tambah petunjuk di `docs/AKUN-DEV.md`, tulis keputusan + langkah berikutnya, buat `PROMPT-SESI-W13.md` bila perlu.
