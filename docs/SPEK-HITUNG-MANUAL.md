# Spesifikasi hitung manual (W10)

Status: **draf, menunggu persetujuan akuntan** (belum ditandatangani siapa pun). Setiap kasus punya angka yang dihitung tangan dan diuji otomatis; akuntan memeriksa angka dan aturannya, lalu menandatangani di bagian bawah.

Notasi: D = debit, K = kredit, nilai rupiah.

## Kasus 1 — Jurnal dan neraca saldo
| Transaksi | Jurnal |
|---|---|
| Penerimaan jasa tunai 1.000.000 | D Kas 1.000.000 / K Pendapatan Jasa 1.000.000 |
| Bayar gaji 300.000 | D Beban Gaji 300.000 / K Kas 300.000 |
| Penerimaan jasa tunai 50.000 | D Kas 50.000 / K Pendapatan Jasa 50.000 |

Hasil yang harus muncul (neraca saldo): Kas D 750.000; Pendapatan Jasa K 1.050.000; Beban Gaji D 300.000. Mutasi: ΣD = 1.000.000 + 300.000 + 50.000 = 1.350.000 = ΣK; saldo akhir menjumlah ke nol (750.000 + 300.000 − 1.050.000).

Aturan: jurnal ditolak bila ΣD ≠ ΣK, kurang dari 2 baris, akun grup/nonaktif, atau periode tutup.

## Kasus 2 — Laba rugi dan neraca
Dari kasus 1: laba bersih = 1.050.000 − 300.000 = **750.000**. Neraca: aset (Kas) 750.000 = kewajiban 0 + ekuitas (laba berjalan) 750.000.

## Kasus 3 — Tutup tahun (jurnal penutup)
Dibuat sebagai draf bertanggal hari terakhir tahun buku:
- D Pendapatan Jasa 1.050.000
- K Beban Gaji 300.000
- K Saldo Laba Ditahan (3103) 750.000

Aturan: satu jurnal penutup per tahun buku; hanya akun nominal (pendapatan, HPP, beban, pendapatan/beban lain); saldo akun nominal sesudah posting = 0; laba rugi tahun itu tetap 750.000 (jurnal penutup tidak dihitung); neraca tetap seimbang, laba berjalan 0 dan Saldo Laba Ditahan K 750.000. Bila ada transaksi baru sesudah draf dibuat, posting ditolak (`CLOSING_STALE`) dan draf harus dibuat ulang. Rugi: Saldo Laba Ditahan di sisi debit.

## Kasus 4 — Ekuitas pemegang saham
Budi: setor modal 5.000.000, prive 1.000.000, dividen 200.000, pinjam ke perusahaan 2.000.000, perusahaan melunasi 500.000.
Sub-ledger: modal disetor 5.000.000; prive 1.000.000; dividen 200.000; **hutang kepada pemilik 1.500.000** (2.000.000 − 500.000). Jurnal setoran yang dibalik keluar dari sub-ledger.

## Kasus 5 — Laporan gabungan 3 perusahaan (COA berbeda)
| Perusahaan | COA | Pendapatan | Beban |
|---|---|---|---|
| A | templat jasa | 1.000.000 | 400.000 |
| B | templat dagang | 2.000.000 | 500.000 |
| C | kode sendiri (A-1, R-1, E-1) | 300.000 | 100.000 |

Dipetakan ke akun grup Kas Gabungan, Pendapatan Gabungan, Beban Gabungan: pendapatan 3.300.000; beban 1.000.000; laba **2.300.000**; kas 2.300.000; neraca saldo seimbang. Akun yang belum dipetakan tetap dihitung dalam baris "Belum dipetakan" agar total tidak hilang, dan jumlahnya dilaporkan. Belum ada eliminasi transaksi antar perusahaan.

## Pemeriksaan akuntan
Dokumen ini dinyatakan sah hanya setelah diisi: nama, tanggal, catatan koreksi.

Disetujui oleh: ____________________   Tanggal: ____________
