Kamu melanjutkan proyek **SIAK Accounting** (folder `D:\Coding\apps\eraya_accounting`, komunikasi Indonesia, identifier Inggris). Baca `AGENTS.md`, `docs/AKUN-DEV.md` (butir 46–48), `workspace/prd/ROADMAP-SIAK.md` ("Keputusan W13–14", W15–16), PRD Accounting (FR-PU-*).

## Keadaan
W1–W12 selesai; W13–14 (penjualan & piutang) selesai; layar diuji sebagian di browser (lihat ROADMAP). Email faktur teks tanpa PDF; PPnBM, cabang/gudang, indeks laporan, eliminasi antar perusahaan sengaja belum. Persetujuan akuntan atas `SPEK-HITUNG-MANUAL.md` dan verifikasi konsultan atas `tax_codes` (semua `needs_review`) masih menunggu.

## Tugas W15–16 (Pembelian & hutang)
PO + lacak status → tagihan; input biaya tanpa tagihan; pengaturan pembelian; faktur pembelian dengan PPN masukan (kreditabel/tidak, dari `tax_codes`, salinan di dokumen); pembayaran + alokasi, uang muka, nota debit, pembayaran tanpa tagihan; umur hutang, kartu hutang. Cermin `internal/ledger/sales.go` (`postAuto`, `lockInvoice`, `muldiv`, `nextNumber`).

## Pertama-tama
Lanjutkan uji browser W13–14 yang belum (nota kredit, alokasi uang muka, penawaran→faktur, kartu piutang, laporan penjualan, viewer) dengan `agent-browser` (terpasang global; `agent-browser skills get core`).

## Jebakan
FK ke tabel bertenant wajib dicek lewat SELECT di bawah RLS; jangan membuat uji bergantung pada status verifikasi `tax_codes`; tes: dari `source/backend` muat `../../.env` lalu `go test ./... -count=1`; web `bun run check`, `bun test src`. Jangan commit kecuali diminta; jangan sentuh `aciraba_newgen`/`sso_eraya`.
