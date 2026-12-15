# Uji unggah Coretax (W28)

Dokumen ini mencatat langkah uji unggah nyata. **Uji nyata belum dijalankan**: SIAK belum punya akun Coretax perusahaan uji dan kredensialnya. Semua yang bisa diuji tanpa akun sudah dicakup `GET /api/tax/coretax/preflight` dan `TestW28Preflight`.

## Yang sudah siap
- Ekspor XML faktur keluaran dan bukti potong per masa (`/tax/coretax`).
- Validasi sebelum ekspor (NSFP 17 digit, NPWP 16 digit, nama, DPP, pajak).
- Daftar periksa kesiapan: validasi faktur, validasi bupot, rekap = buku besar, setoran PPh = potongan, tidak ada hasil ditolak.
- Impor hasil unggah (`nomor,status,pesan`) dan tampilan status per dokumen.
- Templat berversi `siak-coretax-2026.1`.

## Yang belum bisa dikerjakan di sini
- Unggah ke aplikasi Coretax (butuh login DJP dan sertifikat/akun perusahaan uji).
- Validasi terhadap skema resmi DJP dan format Excel resmi (belum diunduh; P6 di ROADMAP).
- Konfirmasi nomor faktur dan bukti potong yang benar-benar diterima DJP.

## Langkah uji (butuh akun perusahaan uji)
1. **Siapkan perusahaan uji** yang bukan perusahaan produksi. Isi NPWP dan status PKP, lalu buat 1 faktur penjualan ber-PPN dan 1 tagihan jasa dengan PPh 23.
2. **Terbitkan** faktur pajak keluaran dengan NSFP asli dari Coretax. Buat bukti potong dari pembayaran ber-PPh. Catat setoran PPh dengan NTPN asli.
3. Buka `/tax/coretax`, pilih masa, klik **Kesiapan unggah**. Semua baris harus hijau. Bila merah, perbaiki dulu; jangan unggah.
4. Klik **Unduh XML** untuk faktur, lalu untuk bukti potong. Simpan berkas dan catat versi templat.
5. Masuk ke Coretax perusahaan uji dan unggah berkas faktur lewat menu impor faktur keluaran.
6. Catat hasil: jumlah diterima, jumlah ditolak, dan pesan tiap dokumen. Jangan mengubah data SIAK dulu.
7. Bila Coretax menolak semua berkas karena format, hentikan uji. Simpan berkas dan pesan galat, lalu perbaiki templat di W28 sebelum mencoba lagi.
8. Bila diterima, impor hasilnya di `/tax/coretax` dengan format:
   ```
   NSFP,accepted,
   NSFP,rejected,pesan dari Coretax
   ```
9. Ulangi langkah 4–8 untuk bukti potong.
10. Cocokkan angka: `/tax/spt` harus sama dengan rekap Coretax; `/tax/calendar` harus berstatus Selesai.

## Kriteria lulus
- Berkas faktur dan bupot diterima Coretax tanpa perubahan manual.
- Impor hasil menandai semua dokumen `accepted`.
- Angka PPN dan PPh di SPT sama dengan angka Coretax.
- Tidak ada jurnal yang berubah karena ekspor/impor.

## Bila gagal
- Simpan berkas XML, pesan galat Coretax, tanggal, dan versi templat.
- Perbaiki pemetaan kolom di `source/backend/internal/ledger/coretax.go`, naikkan `CoretaxTemplateVersion`, lalu ulangi dari langkah 4.
- Jangan menandai W28 selesai sebelum satu masa penuh (PPN + PPh 23) diterima.
