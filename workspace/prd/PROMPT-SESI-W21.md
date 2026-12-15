Kamu melanjutkan proyek **SIAK Accounting** (folder `D:\Coding\apps\eraya_accounting`, komunikasi Indonesia, identifier Inggris). Baca `AGENTS.md`, `workspace/prd/ROADMAP-SIAK.md` (W19–20 dan keputusannya), `docs/AKUN-DEV.md`, PRD Pajak (FR-TX-300 dst.), lalu kode yang relevan saja.

## Keadaan sekarang (2026-12-14)
W1–W20 selesai, termasuk:
- **W19 valas lengkap + lanjutannya**: master mata uang, kurs provider 5×/hari, transaksi valas + selisih kurs, kurs pajak KMK (HTML/CSV), panel operator.
- **W20**: rekonsiliasi buku pembantu (`/reports/reconciliation`, `GET /api/reports/subledger-recon`), rekap PPN/PPh (`/reports/tax-recap`, `GET /api/reports/tax-recap`), PPh 23/4(2) dipotong saat bayar jasa (migration `00017`), revaluasi kurs + jurnal balik (`POST /api/fx/revalue`), laporan saldo valas (`/reports/fx`), impor kurs massal (`POST /api/fx/rates/import`), kas/bank valas (migration `00018`: `gl_accounts.currency` + `bank_fx_entries`).
- Migration terakhir **`00018_w20_fx_bank.sql`**. `go test ./...` hijau, `bun run check` dan `bun run build` hijau.
- Layar baru sudah dicoba di browser (login `penguji@example.test`, API :8084, Vite :5204 dengan proxy diarahkan ke :8084): `/settings/currency`, `/reports/fx`, `/reports/tax-recap`, `/reports/reconciliation`, `/purchase/payments`, `/purchase/settings`, `/banking`, `/accounts`. Formulir PPh dan kas valas **belum diisi sampai posted** lewat browser; logika ditutup tes backend.

## Keputusan yang mengikat
- Buku besar tetap IDR. Valas hanya di dokumen + tabel valas. Jurnal tetap rupiah.
- PPh 23/4(2) hanya untuk pembayaran **rupiah ber-tagihan**; tarif dari `tax_codes` yang berlaku pada tanggal bayar; kas keluar = jumlah − PPh; sisanya utang PPh (`purchase_settings.pph_account_id`).
- Revaluasi membuat **dua jurnal posted** (revaluasi + balik sehari sesudahnya); tidak mengubah dokumen. Perlu izin `journal.approve` dan akun laba/rugi kurs.
- Akun kas/bank bermata uang lewat `gl_accounts.currency`; transaksi valas dicatat di `bank_fx_entries`; transfer hanya antar akun dengan mata uang sama.
- Klaim yang **tidak boleh** dibuat tanpa verifikasi: semua `tax_codes` masih `needs_review` kecuali yang sudah ditandai operator; `docs/SPEK-HITUNG-MANUAL.md` sudah disetujui konsultan (2026-12-14) — jangan menambah klaim di luar itu.
- **Ditunda**: Excel KMK (butir di W20), deploy staging, provider kurs berbayar (P2, sebelum menagih), pembayaran langganan nyata (P7), email faktur dengan lampiran PDF.

## Yang belum (jangan dikerjakan tanpa diminta)
- Umur piutang/hutang valas per mata uang (laporan saldo sudah ada), laporan keuangan tampilan valas, pemakaian kurs KMK di dokumen pajak.
- Cabang/gudang, eliminasi antar perusahaan (FR-CO-12), PPnBM.
- PPh final UMKM, PPh 21/26 (R3b).
- Layar: peran viewer belum dicoba di browser pada modul baru.

## Tugas sesi ini — W21–22: dokumen faktur pajak keluaran
Lihat ROADMAP §6:
1. Dokumen faktur pajak keluaran: kode transaksi 01–10, identitas pembeli (NPWP/NIK 16 digit, NITKU), DPP/PPN per dokumen pajak, status NSFP (nomor seri dari Coretax), tanggal.
2. Hubungkan ke faktur penjualan yang sudah ada (`sales_invoices` menyimpan salinan kode pajak/tarif/aturan). Jangan ubah jurnal; dokumen pajak membaca faktur.
3. Nomor seri: tabel + validasi unik per perusahaan/tahun; tandai terpakai saat dokumen diterbitkan.
4. Layar `/tax/out` (atau nama konsisten project) + API di `internal/ledger` dengan izin modul `tax`/`sales` (pilih yang sudah ada di RBAC; jangan menambah modul baru tanpa alasan).
5. Uji: dokumen pajak mengikuti faktur, NSFP ganda ditolak, RLS dua perusahaan, viewer tidak menulis, faktur `needs_review` diberi peringatan.

## Titik sentuh kode
- Dokumen penjualan/pembelian: `internal/ledger/sales.go`, `purchase.go`; pola jurnal `postAuto`, `nextNumber`, `postDraft`.
- Pajak: `internal/ledger/tax.go` (kode & aturan), `internal/db/migrations/00010_w11_master_tax.sql` (skema `tax_rules`/`tax_codes`).
- Laporan/rekap: `internal/ledger/w20_reports.go`.
- Valas: `internal/ledger/fx.go`, `fx_reports.go`, `internal/fx/`.
- Web: rute di `source/web/src/routes/`, menu di `+layout.svelte`, teks id/en di `lib/i18n/`.

## Jebakan yang sudah ditemui
- `gofmt`/editor bisa mengubah akhir baris; repo memakai **CRLF** — jaga konsisten.
- `RowToStructByPos` menuntut urutan kolom = urutan field struct; tambah kolom berarti ubah `SELECT` dan struct bersama.
- FK ke tabel bertenant tidak tunduk RLS: periksa kepemilikan lewat SELECT.
- `resolveDocFX` menolak mata uang yang belum aktif; akun kas valas mengaktifkan kode lewat `enableCurrencyTx`.
- Jangan mengandalkan `process.env` di `vite.config.ts` (svelte-check gagal tanpa `@types/node`). Pola uji browser: ubah proxy sementara, uji, lalu kembalikan ke `http://localhost:8083`.
- Vite kedua perlu `--bypass-lock`; dev server user berjalan di `:5203` dengan proxy ke API lama `:8083`.
- Jangan mematikan proses milik pengguna; hentikan hanya proses yang kamu mulai.

## Cara menjalankan dan memeriksa
- Backend: `cd source/backend && set -a && . ../../.env && set +a && go test ./... -count=1`; API uji: `HTTP_ADDR=:8084 go run ./cmd/api`.
- Web: `cd source/web && bun run check && bun run build`; dev: `bunx vite dev --port 5204 --bypass-lock` (proxy perlu diarahkan ke :8084 untuk uji).
- DB dev: `docker exec siak-postgres-1 psql -U siak -d siak`. Akun uji: `penguji@example.test` / `Uji-SIAK-Lokal-2026`.
- Jangan commit kecuali diminta. Jangan sentuh `aciraba_newgen`, `sso_eraya`, atau folder lain di luar project.
