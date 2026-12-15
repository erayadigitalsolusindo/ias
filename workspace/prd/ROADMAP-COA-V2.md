# Roadmap — Restrukturisasi COA (5 kategori tetap)

> Status: **rencana, belum dikerjakan**. Sumber: diskusi sesi; kode acuan `source/backend/internal/ledger/template.go`.

## Spesifikasi ringkas
- 1 Company = 1 COA. Tipe `group-company` wajib punya `group_company_name` dan mewarisi COA grup dengan flag `locked` (default tak bisa diubah/dihapus).
- Tipe akun hanya `Parent` (header) dan `Posting` (transaksi; masing-masing 1 `subledger`).
- 5 root tetap: 1000 Aset [D] · 2000 Utang [K] · 3000 Ekuitas [K] · 4000 Pendapatan [K] · 5000 Beban [D]. HPP, Pendapatan Lain, Beban Lain masuk ke 5 root ini.
- Akun must-have onboarding di bawah Aset (lihat tabel).

Legenda: `[P]` Parent · `[A]` Posting · `★` must-have · `(c)` contra · `(sys)` akun sistem.

## COA usulan
```
1000 Aset [D] [P]
 1100 Kas & Bank [P]
  1101 Kas ★ [A]                       saldo awal kas utama
  1102 Bank – <nama bank> ★ [A]        no. rek, nama rek, saldo awal, format mutasi (1 bank = 1 akun; 1103…)
 1200 Piutang [P]
  1201 Piutang Usaha ★ [A]             subledger: kontak
  1202 Cadangan Kerugian Piutang (c) [A]
 1300 Persediaan [P]
  1301 Persediaan Barang ★ [A]         subledger: item
 1400 Aset Tetap [P]
  1401 Tanah ★ [A]                     nilai, tgl & nilai beli; tanpa umur
  1402 Bangunan ★ [A]                  + umur; SL (default) / DDB / SYD
  1403 Peralatan & Mesin ★ [A]         milik perusahaan; + umur; SL / DDB / SYD
  1412 Akum. Penyusutan Bangunan (c) [A]
  1413 Akum. Penyusutan Peralatan & Mesin (c) [A]
 1500 Pembayaran di Muka [P]
  1501 Sewa Dibayar di Muka ★ [A]      aset non-milik (gedung/mesin/peralatan); amortisasi SL
  1502 Uang Muka Pembelian [A]
  1503 PPN Masukan [A]
2000 Utang [K] [P]
 2100 Utang Usaha [P] → 2101 Utang Usaha [A] (subledger: kontak)
 2200 Utang Pajak [P] → 2201 PPN Keluaran · 2202 Utang Pajak Lainnya
 2300 Utang Lain [P] → 2301 Utang Gaji · 2302 Uang Muka Diterima · 2303 Utang kepada Pemilik · 2304 Utang Pembiayaan
3000 Ekuitas [K] [P]
 3101 Modal Disetor · 3102 Prive (c) · 3103 Saldo Laba Ditahan (sys) · 3104 Laba Tahun Berjalan (sys) · 3105 Dividen (c)
4000 Pendapatan [K] [P]
 4100 Pendapatan Usaha [P] → 4101 Jasa · 4102 Penjualan Barang · 4103 Diskon Penjualan (c) · 4104 Retur Penjualan (c)
 4200 Pendapatan Lain [P] → 4201 Bunga · 4202 Lain-lain
5000 Beban [D] [P]
 5100 HPP [P] → 5101 HPP Barang Dagang · 5102 Pembelian · 5103 Retur Pembelian (c) · 5104 Ongkos Angkut · 5105 Selisih Persediaan
 5200 Beban Operasional [P] → 5201 Gaji · 5202 Sewa · 5203 Listrik/Air/Telepon · 5204 Perlengkapan Kantor · 5205 Penyusutan · 5206 Pemasaran · 5207 Administrasi & Umum
 5300 Beban Lain [P] → 5301 Bunga & Adm. Bank · 5302 Beban Lain-lain
```

## Keputusan desain
- Ekuitas tetap 3101–3105; yang bergeser hanya 1xxx, 2xxx, 4xxx, 5xxx.
- Kolom `pl_section` (`revenue|other_revenue|cogs|opex|other_expense`) menggantikan peran 8 kelas lama di laporan laba rugi; laporan tak bergantung nomor akun.
- Kolom `sys_key` (mis. `retained_earnings`, `owner_loan`) menggantikan kode hardcode di Go (`3103`, `2106`, `2107`, `8101`, dst.).
- `is_group` yang sudah ada = `Parent`; tidak perlu kolom baru.

## Tahapan
| # | Paket | Isi | Status |
|---|---|---|---|
| 1 | Skema | Migration: CHECK `class` → 5 nilai di `gl_accounts` & `group_accounts`; kolom `pl_section`, `is_contra`, `must_have`, `locked`, `sys_key`, `subledger`, `depr_method`; petakan data lama | [x] `00036_coa_v2.sql` (terpasang di siak_test; kode Go belum mengikuti → Paket 2–3) |
| 2 | Templat | Tulis ulang `template.go` (jasa/dagang); ganti kode hardcode di `closing.go`, `equity.go`, `financing.go` dengan `sys_key` | [x] templat 5 kelas + sys_key (`sysAccts` di `equity.go`) |
| 3 | Laporan & test | `reports.go` baca `pl_section`; perbarui ±58 kemunculan kode lama di test | [x] laporan via `pl_section`; test & UI (akun/grup/laporan kustom/anggaran) diperbarui; backend + web hijau |
| 4 | Aturan service | `must_have`/`locked` tak bisa dihapus/diubah; hanya Posting bisa dijurnal; 1 subledger per Posting | [x] `ErrAccountLocked`, `checkSubledger`, test `w40_test.go`; UI sembunyikan hapus/ubah |
| 5 | Group-company | `group_company_name`; anggota mewarisi COA grup dengan `locked` | [x] `00037_company_type.sql`; COA grup = templat bawaan dikunci saat `ApplyTemplate` (keputusan: bukan pohon COA organisasi); tipe ditentukan saat buat perusahaan |
| 6a | Aset tetap | Metode DDB & SYD (cek `assets.go` dulu) | [x] `00038_asset_methods.sql`; `deprSchedule` + UI aset. Belum: depr_method per akun COA belum dipakai sebagai default form aset |
| 6b | Prepayment | Amortisasi sewa SL | [x] `00039_prepayments.sql`, `prepayment.go`, halaman `/purchase/prepayments`; run bulanan → jurnal draf |
| 6c | Bank | Detail rekening + format mutasi; onboarding saldo awal Kas/Bank | [x] `00040_bank_accounts.sql`, `bank_detail.go`, halaman `/banking/accounts`; saldo awal digabung ke jurnal pembuka draf. Belum: impor mutasi memakai format tersimpan |

Paket 1–4 satu rangkaian; 5 dan 6 dapat dipisah.

## Keputusan terbuka
- Bahasa nama akun: Indonesia (usulan, selaras UI) atau Inggris.
- Perusahaan lama di DB dev: reset atau migrasi data COA.

## Belum dicek
`assets.go` (metode depresiasi saat ini), isi `reports.go`, skema `group_accounts` secara penuh.
