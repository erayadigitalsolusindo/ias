Kamu melanjutkan proyek **SIAK Accounting** (akuntansi & pajak online untuk UKM Indonesia, mandiri). Folder kerja: `D:\Coding\apps\eraya_accounting`. Bahasa komunikasi: Indonesia; identifier kode: Inggris.

## Baca dulu (urut)
1. `AGENTS.md`, `docs/AKUN-DEV.md` (butir 40–45 = W11–12), `docs/DEV-ENV.md`
2. `workspace/prd/ROADMAP-SIAK.md` — "Keputusan W11–12" dan W13–14
3. PRD Accounting (penjualan FR-SL-*), PRD Pajak (PPN, `tax_codes`)
4. Kode: `internal/ledger/master.go` (master + pola cek kepemilikan FK), `tax.go`, `numbering.go` (`nextNumber`), `partners.go`, `postDraft` di `journals.go`; migration `00010_w11_master_tax.sql`.

## Keadaan saat ini
W1–W10 selesai (persetujuan akuntan atas `SPEK-HITUNG-MANUAL.md` masih menunggu). **W11–12 selesai** kecuali cabang/gudang: master pelanggan/pemasok/barang/satuan/kategori, profil pajak + NITKU, `tax_rules`/`tax_codes` (semua `needs_review`), penomoran dokumen, poles layar W10.

## Tugas sesi ini (W13–14 Penjualan & piutang)
1. Penawaran, pengaturan penjualan (akun default, termin), faktur penjualan (diskon, PPN 12% × 11/12 dari `tax_codes`, jurnal otomatis lewat jalur posting yang sama), penerimaan pembayaran + alokasi, uang muka, retur/nota kredit, penerimaan tanpa faktur.
2. Umur piutang, kartu piutang, laporan penjualan; cetak/kirim faktur PDF.
3. Faktur menyimpan **salinan** tarif/kode/versi aturan (NFR-TX-01); kode pajak `needs_review` tampil dengan peringatan.
4. Bila waktu: cabang & gudang (ditunda dari W11–12), indeks laporan sesuai `docs/UJI-SKALA.md`, eliminasi antar perusahaan pada laporan gabungan.

## Cara kerja & jebakan
Daftar tugas, verifikasi nyata, jujur soal yang gagal/di-skip. Env test: dari `source/backend`, muat `TEST_DATABASE_URL`/`TEST_DATABASE_OWNER_URL` dari `../../.env` lalu `go test ./... -count=1`; web: `bun run check`, `bun test src`. Jangan commit kecuali diminta; jangan sentuh `aciraba_newgen`/`sso_eraya`; jangan cetak secret. Server dev pengguna: API `127.0.0.1:8083`, web `localhost:5203`, PostgreSQL `siak-postgres-1` :5440. Uji browser pada API 8084 / Vite 5204 (lihat AKUN-DEV butir 45).
- **FK tidak tunduk RLS**: tiap FK ke tabel bertenant dari input pengguna harus dicek kepemilikannya lewat SELECT di bawah RLS (lihat `SaveItem`).
- Klien API: `api<T>(path, body?, method?)`; `PATCH /api/company` (bukan PUT). `bind:value` pada `<select>` baru berubah lewat interaksi nyata saat uji otomasi (pakai `form_input`). Data kueri TanStack dibaca lewat `$derived` di tingkat atas, bukan di dalam baris tabel.
- Uji tes paralel antar paket memakai DB yang sama: jangan buat uji yang bergantung pada status verifikasi `tax_codes` (operator test mengubahnya sementara).

## Akhir sesi
Perbarui ROADMAP, tambah petunjuk di `docs/AKUN-DEV.md`, tulis keputusan + langkah berikutnya, buat `PROMPT-SESI-W15.md` bila perlu.
