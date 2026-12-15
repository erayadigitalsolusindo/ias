Kamu melanjutkan proyek **SIAK Accounting** (folder `D:\Coding\apps\eraya_accounting`, komunikasi Indonesia, identifier Inggris). Baca `AGENTS.md`, `docs/AKUN-DEV.md` (butir 46–56), `workspace/prd/ROADMAP-SIAK.md` ("Keputusan W11–12" s.d. "Keputusan W17–18", lalu W19–20), PRD Accounting (FR-MC-*, FR-IN-*), PRD Pajak.

## Keadaan
W1–W18 selesai: penjualan, pembelian, persediaan penuh (rata-rata/FIFO, stok minus opsional, batch/seri, konversi satuan, BOM, konsinyasi, penerimaan dari pemilik). Migration terakhir `00015`. Tes backend (`TestW17Inventory`, `TestW17Advanced`) dan `bun run check` hijau. Layar persediaan sudah dicoba di browser, kecuali **mengisi formulir `/inventory/docs`** dan **peran viewer** (hanya diuji backend).

Belum, dan bukan bagian W19: PPh dipotong saat bayar jasa (PPh 23/4(2)), email faktur dengan lampiran PDF, PPnBM, cabang/gudang antar perusahaan, eliminasi antar perusahaan (FR-CO-12), edit PO di UI, 3-way match, kapitalisasi PPN pada nota debit FIFO. Persetujuan akuntan atas `docs/SPEK-HITUNG-MANUAL.md` dan verifikasi konsultan atas `tax_codes` (semua `needs_review`) masih menunggu — jangan diverifikasi tanpa konsultan.

## Tugas W19 — Multi-mata uang + kurs
Lihat ROADMAP W19: master mata uang (IDR tetap fungsional), tabel kurs, adaptor `RateProvider` (`freecurrencyapi` dev/uji, `currencyapi.com` produksi), job 5×/hari (07/10/13/16/19 WIB; kurs harian terkunci 19:00, isi mundur, batas kuota), transaksi valas + selisih kurs terealisasi + kurs manual per dokumen, kurs pajak KMK mingguan (Excel/HTML) + peringatan gagal, panel operator (sisa kuota, tanggal kurs terakhir). API key provider tidak boleh di repo/chat/log (`.env`).

Titik sentuh: dokumen penjualan/pembelian/kas (`sales.go`, `purchase.go`, `banking.go`) menyimpan nilai dalam IDR; tambah mata uang + kurs di dokumen tanpa mengubah jurnal IDR. Stok/persediaan tetap IDR. Cermin pola `postAuto`, `muldiv` (big.Int, setengah-naik), `nextNumber`, salinan kurs di dokumen (seperti `TaxSnapshot`, NFR-TX-01).

## Pola persediaan yang perlu diketahui (W17–18)
- Semua pergerakan stok lewat `applyMove` (`internal/ledger/inventory.go`): satu transaksi dengan dokumen asal + jurnal (`postAuto`); ledger `stock_moves` hanya INSERT; saldo turunan `stock_balances` (kunci per barang, gudang, pemilik titipan) dan lapisan FIFO `stock_layers`. Urutan nilai = urutan pencatatan, bukan tanggal dokumen.
- Dokumen stok manual: `inventory_docs.go`. Konsinyasi/setoran: `consignment.go`. Satuan/BOM: `inventory_master.go`. Laporan: `inventory_reports.go`.
- Penguncian saldo wajib urut (barang lalu gudang) agar tak deadlock; uji konkuren di `w17_test.go`.

## Jebakan
FK ke tabel bertenant wajib dicek lewat SELECT di bawah RLS; `RowToStructByPos` menuntut urutan kolom = urutan field struct; jangan membuat uji bergantung pada status verifikasi `tax_codes`; shadowing variabel `order`/`err` di closure `createBill` pernah merusak INSERT. Tes: dari `source/backend` muat `../../.env` lalu `go test ./... -count=1`; web `bun run check`, `bun test src`. Uji browser: `docs/AKUN-DEV.md` (API 8084 + Vite 5204 dengan DB uji; daftar akun uji lewat `/api/auth/register` + verifikasi di Mailpit :8027; gunakan host `127.0.0.1` agar tidak menimpa sesi browser lain di `localhost`). Jangan commit kecuali diminta; jangan sentuh `aciraba_newgen`/`sso_eraya`; hentikan hanya proses yang kamu mulai.
