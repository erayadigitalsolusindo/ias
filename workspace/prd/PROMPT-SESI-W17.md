Kamu melanjutkan proyek **SIAK Accounting** (folder `D:\Coding\apps\eraya_accounting`, komunikasi Indonesia, identifier Inggris). Baca `AGENTS.md`, `docs/AKUN-DEV.md` (butir 46–51), `workspace/prd/ROADMAP-SIAK.md` ("Keputusan W13–14", "Keputusan W15–16", W17–18), PRD Accounting (FR-IN-*).

## Keadaan
W1–W16 selesai (penjualan + pembelian, diuji backend dan browser). Belum: PPh dipotong saat bayar jasa (PPh 23/4(2)), email faktur dengan PDF, PPnBM, cabang/gudang, eliminasi antar perusahaan, edit PO di UI, 3-way match. Persetujuan akuntan atas `SPEK-HITUNG-MANUAL.md` dan verifikasi konsultan atas `tax_codes` (semua `needs_review`) masih menunggu.

## Tugas W17–18 (Persediaan)
Lihat ROADMAP W17–18: stok sebagai ledger per gudang, rata-rata bergerak, HPP otomatis, tidak minus, penyesuaian/opname/transfer/kartu stok/nilai persediaan, uji konkuren. Faktur penjualan dan tagihan pembelian sekarang memakai satu akun pendapatan/beban bawaan; persediaan akan menuntut akun per barang. Cermin pola `purchase.go`/`sales.go` (`postAuto`, `lockBill`, `muldiv`, `nextNumber`).

## Jebakan
FK ke tabel bertenant wajib dicek lewat SELECT di bawah RLS; jangan membuat uji bergantung pada status verifikasi `tax_codes`; tes: dari `source/backend` muat `../../.env` lalu `go test ./... -count=1`; web `bun run check`, `bun test src`. Uji browser: lihat `docs/AKUN-DEV.md` (port 8084/5204, DB uji, `agent-browser`). Jangan commit kecuali diminta; jangan sentuh `aciraba_newgen`/`sso_eraya`.
