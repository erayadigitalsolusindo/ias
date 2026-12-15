# PRD — SIAK Accounting (software akuntansi & pajak online, produk mandiri)

| | |
|---|---|
| Versi | 0.4 (draf; + riset regulasi pajak, kurs 5×/hari, IDR saja) |
| Tanggal | 2026-12-14 |
| Repo | `D:\Coding\apps\eraya_accounting` |
| Domain | `accounting.erayadigital.co.id` (diputuskan 2026-12-14) |
| Posisi produk | Software akuntansi cloud untuk UKM Indonesia: penjualan, pembelian, persediaan, aset tetap, kas & bank, buku besar, laporan keuangan, dan **pajak**. Pembanding: [Accurate Online](https://accurate.id/online/) |
| Login | Eraya SSO (`D:\Coding\apps\sso_eraya`) **dan** akun SIAK sendiri |
| Stack | Go + PostgreSQL + Redis + SvelteKit SPA + Tailwind v4 (template UI Dreams Core), sama dengan produk Eraya lain |

> Dokumen ini berdiri sendiri. SIAK tidak punya ketergantungan ke produk lain mana pun. Integrasi dengan sistem eksternal (termasuk kasir/ERP Eraya) ditunda dan hanya disiapkan lewat API terbuka (§9).
> Bagian bertanda **[USULAN]** = rekomendasi. Bagian bertanda **[VERIFIKASI]** = fakta pasar/regulasi yang harus dicek ulang sebelum dikerjakan.

---

## 1. Ringkasan

SIAK adalah aplikasi akuntansi berlangganan untuk usaha kecil-menengah di Indonesia. Pengguna mencatat transaksi (faktur jual/beli, kas, stok, aset), sistem menjurnal otomatis ke buku besar, lalu menghasilkan laporan keuangan dan dokumen pajak (PPN, PPh, e-Faktur, e-Bupot).

Prinsip: **akuntansi yang benar dulu, fitur lebar kemudian.** Inti buku besar (COA, jurnal, periode, laporan) sudah punya rancangan dan aturan yang matang; di atasnya dibangun modul transaksi dan pajak secara bertahap.

## 2. Hasil riset pembanding (Accurate)

Dibaca dari accurate.id pada 2026-12-14. Hal yang tidak tercantum di situs ditandai **[VERIFIKASI]** (cek Help Center `help.accurate.id`).

| Area | Yang ditawarkan Accurate |
|---|---|
| Model bisnis | Langganan bulanan: dasar Rp 333.000/bln (1 data usaha, 1 pengguna, "tanpa batasan fitur", uji coba 30 hari, harga termasuk PPN 11%). Add-on terpisah: Manufaktur (Rp 2,22 jt), Multi Cabang (Rp 99.900 per cabang), Cost & Profit Center (Rp 111.000), pengguna back office tambahan (Rp 22.200 per akun), POS (Rp 222.000) |
| Penjualan | Penawaran, pesanan, pengiriman, uang muka, faktur, penerimaan pembayaran, retur; kategori pelanggan; diskon/harga khusus; komisi dan target penjualan |
| Pembelian | Dari pesanan sampai pembayaran (detail submodul **[VERIFIKASI]**) |
| Persediaan | Stok real-time, multi-gudang, stok opname, HPP otomatis |
| Aset tetap | Penyusutan otomatis bulanan; pencatatan pembelian, pemindahan, penjualan aset |
| Kas & bank | Arus kas real-time; impor mutasi bank + rekonsiliasi pintar (SmartLink e-Banking); tautan pembayaran di invoice (e-Payment) |
| Buku besar | Jurnal terpusat, log aktivitas pengguna |
| Laporan | Laba rugi, neraca, arus kas, 200+ laporan yang bisa dimodifikasi |
| Pajak | Hitung otomatis PPN, PPh 21/22/23/4(2)/15, PB1; penomoran dan e-Faktur lewat integrasi PJAP resmi DJP (SmartLink Tax, berbiaya per proses); e-Bupot **[VERIFIKASI]** |
| Lain-lain | e-Meterai di dokumen penjualan, payroll, proyek kontraktor (RAB), e-commerce, multi cabang, manufaktur, aplikasi mobile pendamping, portal pemesanan reseller, API |
| Tidak jelas di situs | Multi-mata uang, anggaran, matriks hak akses rinci **[VERIFIKASI]** |

Catatan penting dari riset: **pajak bukan fitur tambahan, melainkan alasan orang memilih software akuntansi di Indonesia.** Karena itu pajak menjadi pilar kedua produk, bukan fase akhir.

## 3. Tujuan & bukan tujuan

**Tujuan**
- G1. Pembukuan double-entry yang benar dan bisa diaudit (posted immutable, jurnal balik, tutup buku).
- G2. Siklus transaksi lengkap: jual, beli, stok, kas/bank, aset, yang semuanya menghasilkan jurnal otomatis.
- G3. Pajak Indonesia: PPN, PPh, faktur pajak, bukti potong, laporan pendukung SPT.
- G4. Laporan keuangan standar (laba rugi, neraca, arus kas, neraca saldo, buku besar, umur piutang/hutang) dan laporan yang bisa disesuaikan.
- G5. Multi-tenant SaaS dengan langganan, login SSO Eraya + akun sendiri, API terbuka.

**Bukan tujuan (R1–R3)**
- Kasir/POS (kandidat add-on kelak), e-commerce marketplace, payroll penuh, proyek kontraktor/RAB, manufaktur (ditunda sebagai add-on, §10).
- Menjadi PJAP resmi DJP. e-Faktur lewat penyedia/PJAP mitra **[USULAN]**.
- Integrasi ke sistem lain (ditunda, hanya API terbuka).
- Konsolidasi grup perusahaan, IFRS penuh.

## 4. Pengguna

| Peran | Kebutuhan |
|---|---|
| Pemilik UKM | Lihat laba rugi, neraca, kas, piutang/hutang; tidak paham akuntansi mendalam |
| Staf admin/keuangan | Input faktur, pembayaran, kas, stok |
| Akuntan / konsultan pajak | Jurnal, tutup buku, laporan, pajak; mengakses banyak perusahaan klien |
| Auditor (baca-saja) | Telusur jurnal, log aktivitas |
| Admin akun (pemilik langganan) | Perusahaan, pengguna, peran, paket |
| Operator platform | Tenant, paket, dukungan, audit |

Catatan: konsultan/akuntan yang mengelola **banyak perusahaan** dengan satu login adalah pola pasar utama; model data harus mendukungnya (§6).

## 5. Konsep & model data tingkat tinggi

```
Akun (identitas)  1─* Keanggotaan *─1  Organisasi (pemilik langganan)  1─* Perusahaan (data usaha / buku)
                                                                                └─ Cabang, Gudang, Proyek/Pusat biaya
```

- **Akun** = orang (login SSO Eraya atau login SIAK sendiri).
- **Organisasi** = pemegang langganan dan tagihan.
- **Organisasi** dapat memiliki beberapa perusahaan dengan COA berbeda; laporan gabungan lewat COA grup (FR-CO-10/11).
- **Perusahaan (data usaha)** = satu set buku akuntansi terpisah (padanan "data usaha" Accurate). Semua tabel akuntansi ber-`company_id` + RLS.
- Pengguna dapat tergabung ke banyak perusahaan dengan peran berbeda (konsultan).

## 5a. Konsep "pemilik" (wajib dipahami sebelum mendesain modul)

Kata "pemilik" dipakai untuk tiga hal berbeda. SIAK membedakannya secara tegas karena akibat pembukuannya berbeda. Contoh dari satu kasus usaha (tidak terikat satu pelanggan mana pun).

| # | Arti | Contoh | Perlakuan di SIAK | COA sendiri? |
|---|---|---|---|---|
| 1 | **Pemilik bisnis / pemegang saham** | Orang yang menanam modal di usaha | Dicatat di **ekuitas** (modal disetor, prive, dividen). Bila pinjaman/pembiayaan, dicatat sebagai **hutang**. Termasuk siklus transaksi *financing* | **Tidak**: satu bisnis = satu COA |
| 2 | **Pemilik barang** (titipan/konsinyasi) | Pihak yang menitipkan barang untuk dijual di toko | Dicatat di **kepemilikan persediaan**; hutang timbul saat barang terjual, toko menerima komisi | **Tidak** |
| 3 | **Pemilik badan/usaha terpisah** | Beberapa badan atau pribadi ber-NPWP berbeda di bawah satu langganan (grup usaha, konsultan) | **Perusahaan terpisah** dalam satu organisasi, tiap perusahaan punya COA, buku, dan pajak sendiri; laporan gabungan lewat COA grup (FR-CO-09…11) | **Ya** (per perusahaan) |

**Prinsip:** COA terikat pada **satu bisnis**. Jangan membuat COA berbeda hanya karena ada beberapa pemilik modal atau pemilik barang; bedakan lewat sub-ledger dan atribut "pemilik" pada transaksi.

### Barang yang berasal dari pemilik: tiga perlakuan

Satu kejadian (barang milik A masuk ke perusahaan) dijurnal berbeda menurut sifat transaksinya, dipilih per transaksi (FR-EQ-06, FR-IN-11):

| Perlakuan | Jurnal saat barang masuk | Sub-ledger | Tampil di |
|---|---|---|---|
| **Pembelian dari pemilik (diakui hutang)** | D Persediaan / K Hutang kepada pemilik A (bila langsung dibayar: D Persediaan / K Kas, tanpa hutang; pelunasan belakangan: D Hutang / K Kas) | Sub-ledger **hutang** per pemilik | Kewajiban, umur hutang |
| **Setoran modal berupa barang (diakui ekuitas)** | D Persediaan / K Modal disetor pemilik A | Sub-ledger **modal disetor** per pemilik | Ekuitas, laporan perubahan ekuitas |
| **Titipan / konsinyasi** | Tidak dijurnal saat masuk; hanya kepemilikan persediaan | Stok per pemilik barang | Persediaan titipan (di luar neraca sampai terjual); saat terjual: D Kas / K Hutang konsinyasi (bagian pemilik) + K Pendapatan komisi |

Aturan tambahan:
- Setiap transaksi menyimpan **identitas pemilik** agar riwayat dan saldo tiap pihak dapat ditelusuri dan diaudit.
- Saldo akun kontrol (*hutang kepada pemilik*, *modal disetor*) di buku besar **harus sama** dengan jumlah sub-ledger per pemilik; selisih dilaporkan (FR-EQ-07).
- Perlakuan tidak boleh diubah setelah posting kecuali lewat jurnal balik (FR-EQ-08).
- Pinjaman dari pemilik atau pihak lain selalu **hutang**, bukan modal (FR-EQ-03).
- Pemegang saham yang tidak punya transaksi barang tetap tercatat lewat setoran/prive/dividen (FR-EQ-02).

### Empat dimensi kepemilikan persediaan (sub-ledger, bukan buku besar)

Untuk persediaan yang melibatkan banyak pihak, sistem harus menjawab empat pertanyaan terpisah. Keempatnya **disimpan di sub-ledger persediaan**; **jurnal dan buku besar tidak berubah** (tidak ada akun atau jenis jurnal baru), hanya sub-ledger yang lebih kaya.

| Dimensi | Pertanyaan | Contoh |
|---|---|---|
| Kepemilikan fisik/legal | Siapa pemilik sah barang? | Pemasok pada barang titipan |
| Penguasaan fisik | Di mana barang disimpan dan siapa mengelolanya? | Gudang toko, gudang pihak ketiga |
| Tanggung jawab finansial | Siapa menanggung biaya perolehan, kewajiban, dan penilaian persediaan? | Perusahaan (dinilai di neraca) atau pemilik barang |
| Kepemilikan manfaat | Siapa berhak atas manfaat ekonomi barang? | Pemilik barang (hasil jual), toko (komisi) |

Contoh kombinasi:

| Kasus | Legal | Penguasaan | Finansial | Manfaat |
|---|---|---|---|---|
| Barang milik sendiri | Perusahaan | Gudang sendiri | Perusahaan | Perusahaan |
| Titipan/konsinyasi masuk | Pemilik barang | Perusahaan | Pemilik barang | Pemilik barang (toko: komisi) |
| Barang milik sendiri dititip di pihak lain | Perusahaan | Pihak lain | Perusahaan | Perusahaan |
| Pembelian dari pemilik (hutang) | Perusahaan | Perusahaan | Perusahaan | Perusahaan |

Persediaan di akun buku besar = Σ sub-ledger yang tanggung jawab finansialnya pada perusahaan. Dasar akuntansi pengakuan persediaan (risiko dan manfaat, PSAK terkait) **[VERIFIKASI ke akuntan]**.

### Dampak pada fitur lain
- **Persediaan:** setiap barang/stok punya atribut *pemilik* (milik sendiri atau pemilik tertentu) → FR-IN-08…11.
- **Hutang:** hutang konsinyasi dan hutang kepada pemilik tampil terpisah di umur hutang.
- **Pajak:** penyerahan barang titipan dan pembelian dari pemilik mengikuti perlakuan PPN/PPh barang tersebut (lihat PRD Pajak); setoran modal tidak dikenai PPN.
- **Laporan:** perubahan ekuitas per pemegang saham, laporan per pemilik barang (terjual, komisi, saldo hutang, stok sisa).

## 6. Autentikasi & akun

### 6.1 Fakta Eraya SSO (dari repo `sso_eraya`)
OIDC Authorization Code + **PKCE S256 wajib**; token RS256 (JWKS di `/.well-known/jwks.json`); endpoint `/oauth/authorize|token|userinfo|revoke|logout`; MFA TOTP atau OTP email + kode pemulihan; login Google opsional; klien didaftarkan di `/apps` (swalayan) atau admin; ada endpoint provisioning mesin-ke-mesin (`PROVISION_TOKEN`) untuk membuat akun SSO; pemetaan akun aplikasi memakai pasangan `(issuer, sub)`.

### 6.2 Kebutuhan

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-AUTH-01 | Tombol **Masuk dengan Eraya** (OIDC + PKCE). Identitas tersimpan sebagai `(issuer, sub)`; saat masuk pertama, tautkan ke akun SIAK dengan email terverifikasi yang sama | M |
| FR-AUTH-02 | **Akun SIAK sendiri**: daftar dengan email + password, verifikasi email, lupa/reset password, ganti password | M |
| FR-AUTH-03 | MFA untuk akun SIAK sendiri (TOTP + kode pemulihan). Untuk login Eraya, MFA mengikuti SSO | M |
| FR-AUTH-04 | Satu orang boleh memiliki kedua cara masuk; penautan/pelepasan di halaman profil; tidak boleh melepas cara masuk terakhir | S |
| FR-AUTH-05 | Sesi: access token pendek + refresh httpOnly cookie; logout juga memanggil `/oauth/logout` bila sesi berasal dari SSO | M |
| FR-AUTH-06 | Undang pengguna ke perusahaan lewat email; penerima memilih Eraya atau akun SIAK | M |
| FR-AUTH-07 | Operator platform wajib 2FA; "masuk sebagai" tenant hanya dengan persetujuan dan tercatat | S |

**[USULAN]** Daftarkan SIAK sebagai klien OIDC di sso_eraya memakai `cmd/klien` (redirect `…/auth/eraya/callback`). Domain SIAK dan SSO sebaiknya satu domain induk (cookie `SameSite=Lax`) **[VERIFIKASI saat deploy]**.

## 7. Kebutuhan fungsional

Prioritas: **M** wajib untuk rilis itu, **S** seharusnya, **C** boleh ditunda. Rilis di §11.

### 7.1 Perusahaan & pengaturan (R1)

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-CO-01 | Buat perusahaan (nama, alamat, tahun buku, mata uang IDR, **NPWP opsional**, status PKP opsional), uji coba 30 hari. Tanpa NPWP perusahaan berjalan sebagai **pembukuan saja**: modul pajak (faktur pajak, bukti potong, ekspor Coretax) disembunyikan/dinonaktifkan dan aktif otomatis saat NPWP diisi | M |
| FR-CO-02 | Banyak perusahaan per organisasi; pindah perusahaan cepat | M |
| FR-CO-03 | Pengguna, peran, matriks hak akses per modul × aksi (lihat, buat, ubah, hapus, setujui) | M |
| FR-CO-04 | Cabang dan gudang (R2); pusat biaya/laba dan proyek (R3) | S |
| FR-CO-05 | Penomoran dokumen otomatis yang bisa diatur (prefix, tahun, reset) | M |
| FR-CO-06 | Log aktivitas: siapa mengubah apa dan kapan, tidak bisa dihapus | M |
| FR-CO-07 | Lampiran dokumen (PDF/gambar) pada transaksi | S |
| FR-CO-08 | Cadangan dan ekspor seluruh data perusahaan | S |
| FR-CO-09 | **Satu organisasi, banyak perusahaan dengan COA masing-masing** (salah satu kasus penggunaan, bukan satu-satunya dan bukan nama produk: beberapa badan/pemilik dengan NPWP, COA, dan buku sendiri di bawah satu langganan, mis. grup usaha atau konsultan). Hak akses per perusahaan: admin organisasi melihat semua, pemilik hanya perusahaannya | M |
| FR-CO-10 | **COA grup** per organisasi (bagan akun induk) dan **pemetaan akun** tiap perusahaan ke akun grup (banyak-ke-satu); pemetaan dapat disarankan otomatis dari kode/nama dan harus dikonfirmasi | S |
| FR-CO-11 | **Laporan gabungan organisasi** (baca-saja): daftar akun semua perusahaan, neraca saldo, laba rugi, neraca, dan arus kas gabungan per akun grup, dengan rincian per perusahaan dan filter perusahaan/periode. Tanpa eliminasi transaksi antar perusahaan; akun yang belum dipetakan tampil sebagai "belum dipetakan" dengan peringatan | S |
| FR-CO-12 | Eliminasi transaksi antar perusahaan satu organisasi (konsolidasi penuh) | C |

### 7.2 Buku besar (R1) — inti, sudah punya aturan matang

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-GL-01 | Bagan akun bertingkat (grup/buku; kelas aset, kewajiban, ekuitas, pendapatan, HPP, beban; pendapatan/beban lain), saldo normal diturunkan dari kelas, akun kas/bank, nonaktifkan (tidak boleh dihapus bila punya anak atau jurnal). Template COA UKM (dagang, jasa) | M |
| FR-GL-02 | Periode akuntansi bulanan, tutup buku, buka kembali (izin khusus + log) | M |
| FR-GL-03 | Jurnal umum manual dan template jurnal; alur **draf → posting**; **posted tidak bisa diubah/dihapus**, koreksi lewat jurnal balik; posting massal | M |
| FR-GL-04 | Posting ditolak bila Σdebit ≠ Σkredit (`JOURNAL_UNBALANCED`) atau periode tertutup (`PERIOD_CLOSED`); minimal 2 baris; hanya akun buku aktif | M |
| FR-GL-05 | Saldo awal lewat jurnal pembuka yang seimbang, bukan kolom di akun | M |
| FR-GL-06 | Buku besar per akun (paginasi keyset), jurnal umum, neraca saldo | M |
| FR-GL-07 | Penutup tahun: draf jurnal penutup pendapatan/beban ke laba ditahan | S |
| FR-GL-08 | Pemetaan akun default per jenis transaksi (penjualan, pembelian, persediaan, HPP, piutang, hutang, PPN masukan/keluaran, dll.) yang dapat diubah | M |
| FR-GL-09 | Jurnal berulang dan jurnal akrual/penangguhan | C |

### 7.3 Kas & bank (R1–R2)

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-CB-01 | Penerimaan dan pengeluaran kas/bank, transfer antar kas/bank | M |
| FR-CB-02 | Daftar kas/bank dengan saldo dan arus kas | M |
| FR-CB-03 | Rekonsiliasi bank manual: cocokkan dengan jurnal terposting, outstanding dibawa ke bulan berikutnya, finalisasi hanya bila saldo cocok | M |
| FR-CB-04 | Impor mutasi bank (CSV/Excel) dengan pencocokan otomatis usulan | S |
| FR-CB-05 | Koneksi bank langsung (e-Banking) | C |
| FR-CB-06 | Kas kecil (imprest) dan laporannya | S |

### 7.4 Penjualan & piutang (R2)

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-SL-01 | Master pelanggan (NPWP/NIK, termin, kategori, batas kredit) | M |
| FR-SL-02 | Faktur penjualan (barang/jasa), diskon, PPN, biaya lain; jurnal otomatis (piutang, pendapatan, PPN keluaran, HPP/persediaan) | M |
| FR-SL-03 | Penerimaan pembayaran dan alokasi ke faktur (sebagian/lebih bayar), uang muka | M |
| FR-SL-04 | Retur/nota kredit penjualan | M |
| FR-SL-05 | Penawaran (quotation): buat, lacak status (draf/terkirim/disetujui/ditolak/kedaluwarsa), ubah jadi faktur. Lanjutan: pesanan → surat jalan | **M** (penawaran); S (sisanya) |
| FR-SL-09 | Pembayaran diterima dicatat manual, dari faktur terbit **atau tanpa faktur** (mis. penerimaan lain/uang muka) | M |
| FR-SL-10 | Pengaturan penjualan ("data source"): akun default piutang/pendapatan, akun kas/bank penerimaan, penomoran dokumen, termin bawaan **[VERIFIKASI makna istilah dengan pemilik produk]** | M |
| FR-SL-06 | Harga bertingkat, diskon per kategori, komisi dan target penjualan | C |
| FR-SL-07 | Cetak/kirim faktur PDF via email dan tautan; tautan pembayaran | S |
| FR-SL-08 | Umur piutang, kartu piutang, laporan penjualan per produk/pelanggan/periode | M |

### 7.5 Pembelian & hutang (R2)

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-PU-01 | Master pemasok | M |
| FR-PU-02 | Faktur pembelian (barang/jasa), PPN masukan, jurnal otomatis | M |
| FR-PU-03 | Pembayaran hutang dan alokasi, uang muka pembelian | M |
| FR-PU-04 | Retur/nota debit pembelian | M |
| FR-PU-05 | Pesanan pembelian (PO): buat, lacak status (draf/dikirim/diterima sebagian/selesai/batal), ubah jadi tagihan. Lanjutan: permintaan, penerimaan barang, 3-way match | **M** (PO); S (sisanya) |
| FR-PU-07 | Input biaya (expense) langsung tanpa tagihan: akun beban, pemasok opsional, dibayar tunai/bank | M |
| FR-PU-08 | Pembayaran dicatat manual, untuk tagihan **atau tanpa tagihan** | M |
| FR-PU-09 | Pengaturan pembelian ("data source"): akun default hutang/beban, akun kas/bank pembayaran, penomoran, termin bawaan **[VERIFIKASI makna istilah]** | M |
| FR-PU-06 | Umur hutang, kartu hutang, laporan pembelian | M |

### 7.6 Persediaan (R2)

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-IN-01 | Master barang/jasa, satuan dan konversi, kategori, akun terkait | M |
| FR-IN-02 | Stok per gudang sebagai **ledger** (pergerakan tidak diubah, saldo turunan); tidak minus kecuali diizinkan | M |
| FR-IN-03 | Penilaian persediaan: **rata-rata bergerak**; FIFO sebagai pilihan **[USULAN]** | M |
| FR-IN-04 | Penyesuaian stok, stok opname, transfer antar gudang | M |
| FR-IN-05 | Kartu stok, laporan nilai persediaan, stok minimum | M |
| FR-IN-06 | Nomor seri/batch/kedaluwarsa | C |
| FR-IN-07 | Barang rakitan/BOM sederhana | C |
| FR-IN-08 | **Pemilik barang (titipan/konsinyasi)**: master pemilik barang; barang dan stok ditandai milik pemilik tertentu atau milik sendiri; stok per pemilik; kartu stok per pemilik. Pemilik barang **bukan** pemilik bisnis dan **tidak** punya COA sendiri | S |
| FR-IN-09 | Penjualan barang titipan: pendapatan sendiri hanya komisi/margin (persentase atau selisih harga); bagian pemilik masuk **hutang konsinyasi**; jurnal otomatis (hutang konsinyasi, pendapatan komisi) | S |
| FR-IN-10 | Setoran ke pemilik barang: pembayaran menutup hutang konsinyasi; retur barang titipan ke pemilik; laporan per pemilik (terjual, komisi, saldo hutang, stok sisa) | S |
| FR-IN-11 | Penerimaan barang dari pemilik: pilih perlakuan **konsinyasi / pembelian (hutang) / setoran modal (ekuitas)**; aturan jurnal di FR-EQ-06 | S |
| FR-IN-12 | **Empat dimensi kepemilikan pada sub-ledger persediaan.** Setiap posisi dan mutasi stok menyimpan: **(1) kepemilikan fisik/legal** (siapa pemilik sah barang), **(2) penguasaan fisik** (di mana barang disimpan: gudang/lokasi, dan siapa pengelolanya), **(3) tanggung jawab finansial** (siapa menanggung biaya perolehan, kewajiban, dan penilaian persediaan), **(4) kepemilikan manfaat** (siapa berhak atas manfaat ekonomi, mis. margin/komisi/hasil jual). Keempatnya dapat berbeda pihak | M |
| FR-IN-13 | **Buku besar tidak berubah.** Dimensi di FR-IN-12 hanya label pada **sub-ledger**; tidak menambah akun atau jenis jurnal. Jurnal tetap ditentukan oleh perlakuan transaksi (FR-EQ-06). Persediaan yang dinilai di akun Persediaan buku besar = Σ sub-ledger dengan tanggung jawab finansial pada perusahaan; selisih dilaporkan | M |
| FR-IN-14 | Perpindahan **penguasaan fisik** (antar gudang/pengelola) hanya mutasi sub-ledger tanpa jurnal kecuali antar perusahaan/unit pelapor yang berbeda; perubahan pihak pada dimensi lain dicatat dengan alasan dan jejak audit | M |
| FR-IN-15 | Laporan stok dapat dikelompokkan menurut tiap dimensi: per pemilik, per lokasi/pengelola, per pihak penanggung biaya, per penerima manfaat; kartu stok memuat keempat dimensi | S |

### 7.7 Aset tetap (R3)

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-FA-01 | Daftar aset, kategori, tanggal perolehan, nilai, umur, nilai sisa | M |
| FR-FA-02 | Penyusutan otomatis bulanan (garis lurus, saldo menurun) dan jurnalnya; **dua buku**: komersial dan fiskal **[USULAN, VERIFIKASI kelompok aset DJP]** | M |
| FR-FA-03 | Perolehan dari faktur pembelian, pelepasan/penjualan aset (laba/rugi), pemindahan antar cabang | M |
| FR-FA-04 | Laporan daftar aset dan jadwal penyusutan | M |

### 7.8 Pajak (R2 dasar, R3 lengkap) — pilar produk

**Spesifikasi lengkap: [PRD-SIAK-Pajak.md](PRD-SIAK-Pajak.md)** (hasil riset regulasi DJP/Kemenkeu per 2026-12-14, ID `FR-TX-*`). Ringkasan:

| Area | Isi | Rilis |
|---|---|---|
| Fondasi | Aturan pajak sebagai **data bertanggal berlaku** (`tax_rules`) dengan status verifikasi; profil pajak perusahaan (NPWP 16 digit, NITKU, PKP, bentuk usaha); kode pajak per barang/jasa | R2 |
| PPN | DPP nilai lain 11/12 (tarif 12%), perlakuan terutang/tidak dipungut/dibebaskan/bukan BKP, kode transaksi 01–10, jurnal otomatis; faktur pajak, NSFP 17 digit (dicatat dari Coretax), pengganti/batal/nota retur, kredit masukan, rekap SPT Masa (A1/A2/B1/B2/B3/C) | R2 → R3a/b |
| PPh | PPh 23, 4(2), 22, 26, final UMKM 0,5% (PP 20/2026), PPh 21 (TER, Desember, DTP); bukti potong (BPPU, BP21/26, BPA1/2, BPNR); setoran dan rekap | R2 → R3a/b |
| Kurs pajak | **KMK mingguan** dari fiskal.kemenkeu.go.id, terpisah dari kurs akuntansi | R2 |
| Pelaporan | **Ekspor Excel/XML siap unggah Coretax** (templat berversi); PJAP mitra opsional di R4; SIAK bukan PJAP | R3a |
| Penyusutan & fiskal | Dua buku penyusutan (komersial/fiskal, tarif PMK 72/2023 setelah verifikasi), koreksi fiskal, data SPT Tahunan | R3 → R4 |

### 7.8a Ekuitas & pemegang saham (R1 dasar, R2 laporan)

Pemilik bisnis dicatat pada **ekuitas** (modal) atau **hutang** (bila berbentuk pinjaman/pembiayaan), bukan lewat COA terpisah.

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-EQ-01 | Master pemegang saham/pemilik modal (nama, NPWP/NIK opsional, persentase/jumlah saham, tanggal masuk); satu perusahaan, satu COA | M |
| FR-EQ-02 | Setoran modal, penarikan modal/prive, dan pembagian dividen/laba per pemegang saham; jurnal ke akun ekuitas (modal disetor, prive, laba ditahan, dividen) dengan penanda pemegang saham pada baris jurnal | M |
| FR-EQ-03 | **Pinjaman/pembiayaan dari pemilik atau pihak lain** dicatat sebagai hutang (jenis: hutang pemegang saham, hutang bank/pembiayaan) dengan jadwal pembayaran, bukan sebagai modal | S |
| FR-EQ-04 | Laporan perubahan ekuitas dan saldo ekuitas per pemegang saham per periode | S |
| FR-EQ-05 | Template COA menyediakan akun ekuitas dan hutang pembiayaan bawaan | M |
| FR-EQ-06 | **Barang/aset dari pemilik masuk ke perusahaan dengan tiga perlakuan yang dipilih per transaksi** (penjurnalan dan sub-ledgernya berbeda): **(1) Pembelian dari pemilik, diakui sebagai hutang**: D Persediaan / K Hutang kepada pemilik A (sub-ledger hutang per pemilik); **(2) Setoran modal berupa barang, diakui sebagai ekuitas**: D Persediaan / K Modal disetor pemilik A (sub-ledger modal disetor per pemilik); **(3) Titipan/konsinyasi**: tidak dijurnal saat masuk, hanya dicatat di kepemilikan persediaan, hutang timbul saat barang terjual (FR-IN-09) | M |
| FR-EQ-07 | **Sub-ledger per pemilik** untuk dua akun kontrol: *hutang kepada pemilik* dan *modal disetor*; saldo akun kontrol di buku besar = Σ sub-ledger, dengan laporan selisih. Kartu per pemilik menampilkan mutasi dan saldo masing-masing | M |
| FR-EQ-08 | Perlakuan (1)/(2)/(3) menentukan akun, pajak, dan laporan: hutang tampil di kewajiban dan umur hutang, modal disetor di perubahan ekuitas; mengubah perlakuan setelah posting hanya lewat jurnal balik | S |

### 7.9 Multi-mata uang (R2 inti, R3 revaluasi)

**Model akuntansi.** Setiap perusahaan punya **mata uang fungsional** (**selalu IDR**; keputusan 2026-12-14, tidak dapat dipilih/diganti). Transaksi boleh memakai mata uang lain; setiap baris jurnal menyimpan jumlah asing, kode mata uang, kurs, dan jumlah dalam mata uang fungsional. Buku besar dan laporan selalu dalam mata uang fungsional; Σdebit = Σkredit **diperiksa pada nilai fungsional**.

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-FX-01 | Master mata uang per perusahaan: kode ISO 4217, nama, simbol, jumlah desimal; aktifkan/nonaktifkan. Daftar awal dari provider (§7.9.1) | M |
| FR-FX-02 | **Tabel kurs** per perusahaan: `(mata uang, tanggal, kurs ke fungsional, sumber)`, sumber = `provider` / `manual` / `impor`. Kurs manual selalu menang atas kurs provider untuk tanggal yang sama. Kurs tidak dihapus, hanya diganti dengan versi baru | M |
| FR-FX-03 | Pengambilan kurs otomatis dari freecurrencyapi (§7.9.1): **5 kali sehari** + tombol "ambil kurs" + isi mundur per tanggal bila belum ada | M |
| FR-FX-04 | Faktur jual/beli, penerimaan/pembayaran, kas/bank, dan jurnal manual dapat berbarengan dalam mata uang asing. Kurs diisi otomatis dari tabel kurs tanggal transaksi, **dapat diubah manual per dokumen** (mis. kurs pajak/KMK) dengan catatan | M |
| FR-FX-05 | Dokumen valas menyimpan kurs saat dibuat (tidak berubah bila tabel kurs berubah kemudian). Piutang/hutang dilacak dalam mata uang asing **dan** fungsional | M |
| FR-FX-06 | **Selisih kurs terealisasi**: saat pelunasan dengan kurs berbeda dari kurs faktur, selisih dijurnal otomatis ke akun laba/rugi selisih kurs (pemetaan di FR-GL-08) | M |
| FR-FX-07 | Akun kas/bank dalam mata uang asing: saldo dilacak dalam valas dan fungsional; rekonsiliasi bank dalam mata uang rekening | S |
| FR-FX-08 | **Revaluasi akhir periode** (selisih kurs belum terealisasi): usulan jurnal untuk piutang, hutang, dan kas/bank valas pada kurs akhir periode, dijurnal balik otomatis di awal periode berikutnya; berupa draf, diposting akuntan | S (R3) |
| FR-FX-09 | Laporan: saldo per mata uang, umur piutang/hutang dalam valas dan fungsional, daftar selisih kurs. Laporan keuangan dapat dilihat dalam IDR; tampilan mata uang lain hanya informasi (konversi kurs akhir periode) | S |
| FR-FX-10 | Faktur pajak dan pajak (PPN/PPh) selalu dihitung dalam rupiah memakai **kurs pajak (KMK mingguan)** yang terpisah dari kurs akuntansi; pengambilan dan aturan di [PRD-SIAK-Pajak.md](PRD-SIAK-Pajak.md) §7 (FR-TX-300…305) | M |
| FR-FX-11 | Periode tertutup mengunci kurs yang dipakai; koreksi kurs lewat jurnal selisih di periode terbuka | M |
| FR-FX-12 | Impor kurs dari CSV/Excel (untuk mata uang di luar daftar provider atau kurs resmi BI/KMK) | S |

#### 7.9.1 Provider kurs: freecurrencyapi (dev/uji) dan currencyapi.com (produksi)

> **Temuan lisensi (2026-12-14):** paket gratis freecurrencyapi.com untuk "hobby and personal projects" dan paket gratis currencyapi.com "private use only" (FAQ resmi kedua situs). **SIAK dijual komersial, jadi produksi wajib paket berbayar currencyapi.com** (keluarga API yang sama, pemilik Everapi GmbH, Austria): **Small US$12,99/bln** (15.000 permintaan, update per jam, komersial) atau lebih tinggi. freecurrencyapi.com dipakai **hanya untuk pengembangan/uji**. Halaman Terms of Service tidak terbaca (404), sehingga hak **cache dan tampil ulang kurs ke pengguna**, atribusi, dan disclaimer akurasi harus **dikonfirmasi tertulis** ke support@currencyapi.com sebelum produksi. Endpoint dan skema currencyapi.com (v3) **belum dibaca**; adaptor harus diuji terhadap dokumentasinya.
>
> **Keputusan pemilik produk (2026-12-14):** sementara memakai paket gratis freecurrencyapi. Syarat berhenti: **sebelum menagih pelanggan (akhir beta tertutup), pindah ke paket berbayar**. Adaptor `RateProvider` membuat perpindahan cukup mengganti konfigurasi dan implementasi.

Sumber: dokumentasi https://freecurrencyapi.com/docs/ (dibaca 2026-12-14). Dipakai **sementara** dan **harus di balik adaptor** (`RateProvider`) supaya mudah diganti (mis. currencyapi.com berbayar, BI/KMK).

| Hal | Fakta dari dokumentasi |
|---|---|
| Base URL | `https://api.freecurrencyapi.com/v1/` |
| Autentikasi | Header `apikey: <KEY>` (dianjurkan; jangan lewat query karena tercatat di log akses) |
| `GET /latest` | `base_currency` (default USD), `currencies` (daftar dipisah koma). Respons `{"data": {"EUR": 0.918, ...}}` = jumlah mata uang target per 1 unit base |
| `GET /historical` | `date` (YYYY-MM-DD, default kemarin), `base_currency`, `currencies`. Respons `{"data": {"2022-01-01": {"EUR": ...}}}`. Data sejak 1999-01-01 sampai kemarin. **Satu tanggal per permintaan** di paket gratis (rentang → 403 `plan_upgrade_required`) |
| `GET /currencies` | Metadata: kode, nama, simbol, `decimal_digits`, `rounding`, jenis (`fiat`) |
| `GET /status` | Sisa kuota; tidak memakan kuota |
| Mata uang | **33** fiat, **IDR ada**: EUR USD JPY BGN CZK DKK GBP HUF PLN RON SEK CHF ISK NOK HRK RUB TRY AUD BRL CAD CNY HKD IDR ILS INR KRW MXN MYR NZD PHP SGD THB ZAR. Kode lain → 422 |
| Batas (paket gratis, satu-satunya di layanan ini) | **1.000 permintaan/bulan, 10 permintaan/menit**, 1 anggota tim. Permintaan gagal validasi/server tidak memakan kuota |
| Pembaruan | **Bertentangan di sumber**: dokumen menyebut kurs *end-of-day* sekali sehari, sedangkan JSON paket menyebut per menit **[VERIFIKASI]**. Karena itu SIAK mengambil **5 kali sehari** dan hanya menganggap snapshot terakhir hari itu sebagai kurs resmi hari tersebut (FR-FX-21) |
| Kesalahan | 401 `missing_api_key`/`invalid_api_key`, 403 `forbidden`/`plan_upgrade_required`, 404 data tanggal tak ada, 422 validasi, 429 `rate_limit_exceeded` atau `quota_exceeded`, 500 |
| Lisensi/atribusi | Tidak ditemukan syarat di dokumentasi; ketentuan layanan belum dibaca **[VERIFIKASI]** |

**Kebutuhan integrasi provider**

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-FX-20 | Adaptor `RateProvider` dengan implementasi `freecurrencyapi` (dev/uji) dan `currencyapi` (produksi, paket berbayar); pilihan lewat konfigurasi platform; kunci API **per platform** (env, bukan per pelanggan), tidak di repo | M |
| FR-FX-21 | **Jadwal ambil kurs: 5 kali sehari** (usulan WIB: 07:00, 10:00, 13:00, 16:00, 19:00), terpusat: satu panggilan `latest` dengan `base_currency=IDR` berisi semua mata uang, disimpan sebagai **snapshot bercap waktu**. **Kurs akuntansi harian = snapshot terakhir hari itu (19:00 WIB), dikunci setelah pukul 19:00**; snapshot sebelumnya hanya informasi (mis. pratinjau kurs pada hari berjalan). Semua perusahaan membaca tabel bersama; perusahaan tidak memanggil provider langsung. Beban ±150 panggilan/bulan dari batas 1.000 (sisa untuk isi mundur dan percobaan ulang). Bila panggilan gagal, coba ulang di slot berikutnya; batas 10 permintaan/menit dipatuhi | M |
| FR-FX-22 | Kurs disimpan sebagai **IDR per 1 unit mata uang asing** (balik dari respons `base=IDR`: `1 / nilai`), presisi `NUMERIC(24,10)`; kurs silang dihitung dari IDR bila fungsional bukan IDR | M |
| FR-FX-23 | Isi mundur: bila dokumen bertanggal lampau butuh kurs yang belum ada, ambil `historical` untuk tanggal itu (satu panggilan per tanggal, terpusat dan di-cache selamanya), antre dengan batas 10/menit dan sisa kuota; bila gagal tampilkan "isi kurs manual" | M |
| FR-FX-24 | Akhir pekan/hari libur: pakai kurs hari kerja terakhir sebelumnya bila tanggal itu tak ada (404); tandai sumbernya | M |
| FR-FX-25 | Penanganan galat: 429/kuota habis → tunda dan coba lagi, kurs terakhir tetap dipakai dengan peringatan "kurs usang N hari"; 401/403 → peringatan ke operator platform; **transaksi tidak pernah gagal hanya karena provider mati** (pengguna dapat mengisi kurs manual) | M |
| FR-FX-26 | Panel operator: sisa kuota (`/status`), tanggal kurs terakhir, log panggilan, tombol ambil ulang | S |
| FR-FX-27 | Mata uang di luar 33 yang didukung hanya bisa memakai kurs manual/impor | M |
| FR-FX-28 | Pemanggilan provider hanya dari server (kunci tidak pernah ke browser); respons dicek skema dan wajar (nilai > 0, selisih ekstrem dari kemarin diberi peringatan) sebelum disimpan | M |

### 7.10a Anggaran (R3)

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-BG-01 | Anggaran per akun/periode/pusat biaya dan laporan realisasi vs anggaran | S |

### 7.10 Laporan (R1 dasar → R3)

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-RP-01 | Laba rugi, neraca, **arus kas** (metode langsung atau tidak langsung), neraca saldo, buku besar, jurnal umum | M |
| FR-RP-02 | Perbandingan antar periode/cabang, kolom persentase | S |
| FR-RP-03 | Laporan dapat disesuaikan (pilih kolom, filter, grup) dan disimpan | S |
| FR-RP-04 | Ekspor PDF dan Excel untuk semua laporan | M |
| FR-RP-05 | Dasbor: kas, piutang jatuh tempo, hutang jatuh tempo, laba bulan ini | M |

### 7.11 Langganan, platform, API

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-PL-01 | Paket dinamis oleh operator (harga, masa, batas perusahaan/pengguna/transaksi), uji coba 30 hari, add-on (cabang, pengguna tambahan, modul) | M |
| FR-PL-02 | Pembayaran langganan online (QRIS/VA) dan faktur langganan | M |
| FR-PL-03 | Panel operator: tenant, paket, audit, dukungan | M |
| FR-API-01 | API REST terbuka (kunci API per perusahaan, tanda tangan/HMAC, batas laju, dokumentasi) untuk faktur, pembayaran, jurnal, master data | S |
| FR-API-02 | Webhook keluar (faktur dibuat, pembayaran diterima, periode ditutup) | C |
| FR-API-03 | Impor data (Excel/CSV): COA, pelanggan, pemasok, barang, saldo awal | M |
| FR-MB-01 | Aplikasi mobile pendamping (faktur cepat, laporan, piutang) | C |

## 8. Kebutuhan non-fungsional

| ID | Kebutuhan |
|---|---|
| NFR-01 | Isolasi data: semua tabel bertenant ber-`company_id`, Row Level Security, test isolasi antar perusahaan |
| NFR-02 | Identitas perusahaan dan pengguna selalu dari token di server, tidak dari body request |
| NFR-03 | Uang `NUMERIC(18,2)`, kuantitas `NUMERIC(18,3)`, tidak pernah float; aturan bisnis di service (bukan trigger) |
| NFR-04 | Satu use-case = satu transaksi DB; efek samping (email, webhook) setelah commit |
| NFR-05 | Idempotensi pada pembuatan dokumen (header `Idempotency-Key` + UNIQUE nomor dokumen) |
| NFR-06 | Skala: daftar/laporan paginasi keyset, rentang tanggal terbatas, saldo dari agregat per periode (tanpa memindai seluruh baris jurnal); target jutaan baris jurnal per perusahaan |
| NFR-07 | Audit: setiap perubahan tercatat dalam transaksi yang sama; log tidak dapat diubah |
| NFR-08 | Keamanan: PKCE, cookie httpOnly, rate limit login, enkripsi rahasia (TOTP, kunci API), tanpa secret di repo |
| NFR-09 | i18n: Indonesia (sumber), English; format angka/tanggal lewat helper |
| NFR-10 | Ketersediaan: backup harian, pemulihan teruji; data perusahaan dapat diekspor penuh |
| NFR-11 | Setiap modul memiliki test invariannya (jurnal seimbang, stok tidak minus, alokasi pembayaran ≤ tagihan, periode terkunci) |
| NFR-12 | Kepatuhan: retensi dokumen/pembukuan sesuai aturan (10 tahun) **[VERIFIKASI]**; persetujuan pemrosesan data pribadi (UU PDP) |

## 9. Integrasi (ditunda)

Tidak ada integrasi ke sistem lain di R1–R3. Yang disiapkan sekarang hanya fondasi:
- API terbuka dan webhook (FR-API-01/02) sebagai satu-satunya pintu integrasi nanti.
- Pengiriman jurnal dari sumber eksternal **[USULAN]**: satu endpoint "jurnal dari sumber luar" (idempoten berkunci `(source, ref)`, selalu masuk sebagai draf) agar integrasi kelak tidak perlu mengubah inti.

## 10. Rancangan paket **[USULAN]**

| Paket | Isi |
|---|---|
| Dasar | 1 perusahaan, 1 pengguna, akuntansi inti, multi-mata uang, penjualan, pembelian, kas/bank, persediaan, laporan, PPN/PPh dasar |
| Add-on | Cabang & gudang tambahan, pengguna tambahan, pusat biaya/laba, anggaran, e-Faktur/e-Bupot (biaya per proses mengikuti penyedia), manufaktur, payroll, POS |
| Konsultan | Banyak perusahaan dalam satu login, harga per perusahaan |

Harga ditentukan terpisah (referensi pasar: Rp 333.000/bulan paket dasar Accurate Online).

## 11. Fase rilis **[USULAN]**

| Rilis | Isi | Kriteria selesai |
|---|---|---|
| **R0 — Fondasi** | Repo, skeleton Go + SvelteKit, login Eraya + akun SIAK, organisasi/perusahaan/pengguna/peran, log aktivitas, RLS, CI | Dua perusahaan terisolasi (test); login kedua jalur; undang pengguna |
| **R1 — Buku besar** | FR-GL-*, FR-CB-01…03, FR-RP-01/04/05, FR-API-03 (impor COA/saldo awal), langganan dasar | Neraca saldo seimbang; tutup buku menolak posting; semua test invarian jurnal lulus |
| **R2 — Siklus transaksi + pajak dasar** | Penjualan, pembelian, persediaan, uang muka, retur, kas bank lanjutan, cabang/gudang, FR-TX-01…03/06, **FR-FX-01…07, 09…12, 20…25, 27, 28 (multi-mata uang + kurs freecurrencyapi)** | Faktur jual-beli menghasilkan jurnal benar; piutang/hutang/persediaan di buku besar = buku pembantu; rekap PPN cocok dengan faktur; faktur USD dilunasi dengan kurs berbeda menghasilkan selisih kurs terealisasi yang benar; kurs harian terisi otomatis dari provider |
| **R3 — Pajak lengkap & aset** | Aset tetap, e-Faktur, e-Bupot, revaluasi valas (FR-FX-08), anggaran, laporan kustom, pusat biaya, panel kuota kurs (FR-FX-26) | Satu masa pajak dapat dilaporkan dari data SIAK |
| **R4 — Ekstensi** | API publik penuh, webhook, mobile, manufaktur, payroll, POS, integrasi eksternal | Sesuai prioritas |

## 12. Risiko

| Risiko | Mitigasi |
|---|---|
| Cakupan sangat luas (Accurate dikembangkan puluhan tahun) | Rilis bertahap; R1 sudah bernilai (buku besar benar); tolak fitur di luar fase |
| Aturan pajak berubah (tarif, format e-Faktur/e-Bupot) | Tarif ber-tanggal-berlaku; lapisan adaptor pajak terpisah; tinjau regulasi tiap rilis; libatkan konsultan pajak |
| e-Faktur butuh PJAP/penyedia resmi | Mulai dari penomoran + ekspor format unggah; integrasi PJAP mitra di R3 |
| Kesalahan akuntansi merusak kepercayaan | Test invarian wajib, spec test kasus hitung manual disetujui akuntan, posted immutable di DB |
| Penilaian persediaan (HPP) rumit dan konkuren | Stok = ledger; baca nilai turunan setelah kunci; test konkuren memeriksa HPP |
| Dua jalur login menimbulkan akun ganda | Penautan lewat email terverifikasi; `(issuer, sub)` unik; larangan melepas cara masuk terakhir |
| Lisensi/kuota provider kurs (paket gratis dilarang untuk komersial; frekuensi update tidak jelas; ToS belum terbaca) | Produksi di currencyapi.com berbayar (Small: 15.000 permintaan/bln, ±150 terpakai); adaptor bisa diganti; kurs manual selalu tersedia; konfirmasi hak cache/tampil ulang tertulis |
| Kurs provider berbeda dari kurs pajak (KMK) | Kurs pajak terpisah (KMK mingguan, FR-TX-300…305) dan bisa manual |
| Aturan pajak berubah / teks peraturan belum terverifikasi | `tax_rules` bertanggal berlaku dengan status `needs_review`, daftar verifikasi wajib di PRD-SIAK-Pajak.md §16, konsultan pajak mitra |
| Klaim fitur Accurate dari situs mungkin tidak lengkap | Verifikasi lewat Help Center dan uji coba gratis 30 hari mereka sebelum fase 2 |

## 13. Pertanyaan terbuka

| # | Pertanyaan | Usulan |
|---|---|---|
| Q1 | Sasaran pelanggan awal: UKM dagang, jasa, atau konsultan/akuntan multi-klien? | Dagang + jasa kecil, konsultan di R2 |
| Q2 | Mekanisme e-Faktur: gandeng PJAP mana, atau hanya ekspor dulu? | Ekspor dulu, PJAP di R3 |
| Q3 | ~~Nama produk dan domain~~ **Domain diputuskan 2026-12-14: `accounting.erayadigital.co.id`** (sub-domain Eraya; cocok untuk cookie dengan SSO). Nama merek produk masih terbuka | Domain selesai, merek terbuka |
| Q4 | Apakah mulai dengan satu perusahaan per organisasi (lebih sederhana) atau langsung multi-perusahaan? | Model data multi-perusahaan sejak R0, batasi lewat paket |
| Q5 | Metode penilaian stok awal: rata-rata saja, atau FIFO juga? | Rata-rata di R2, FIFO belakangan |
| Q6 | Pembayaran langganan lewat penyedia mana (QRIS/VA)? | Tentukan sebelum R1 selesai |
| Q7 | Perlu mode offline/impor besar sejak awal? | Tidak; impor Excel saja |
| Q8 | **Keputusan 2026-12-14: sementara memakai paket gratis freecurrencyapi** (R0 sampai beta tertutup, belum menagih pelanggan). Paket gratis dilarang untuk komersial, jadi **wajib pindah ke paket berbayar (usulan currencyapi.com Small, US$12,99/bln) sebelum peluncuran berbayar**; konfirmasi hak cache/tampil ulang ke support@currencyapi.com | Sementara gratis; batas pindah: sebelum peluncuran berbayar |
| Q9 | ~~Mata uang fungsional~~ **Diputuskan 2026-12-14: IDR saja** (usaha di Indonesia) | Selesai |

## Lampiran A — Aset teknis yang dapat dipakai ulang (khusus pengembang)

Bukan kebutuhan produk. Hanya petunjuk agar tidak menulis ulang inti yang sudah teruji:
- Inti buku besar (COA, periode, jurnal draf/posting, buku besar keyset, neraca saldo/laba rugi/neraca, rekonsiliasi bank, jurnal penutup tahun, template jurnal) beserta migration dan test-nya ada di `D:\Coding\apps\aciraba_newgen\source\backend\internal\accounting\` dan `source\web\src\routes\(app)\accounting\`. Salin sebagai titik awal, **ganti `tenant_id` menjadi `company_id`, buang semua rujukan ke tabel non-akuntansi** (outlet, metode bayar, penjualan kasir, dsb.), dan hapus sumber "jurnal otomatis harian" yang membaca tabel lain.
- Pola login OIDC dan penanganan token: `D:\Coding\apps\sso_eraya` (`README.md`, `cmd/klien`, `internal/oidc`).
- Template UI, i18n, tab, dan komponen: sama dengan stack di atas (Dreams Core + Tailwind v4 + bits-ui).

## Lampiran B — Sumber riset

- https://accurate.id/ · https://accurate.id/fitur/ · https://accurate.id/online/ · https://accurate.id/online/fitur/penjualan/ · https://accurate.id/online/fitur/smartlink-tax/ · https://accurate.id/lite/ · https://accurate.id/harga/ (dibaca 2026-12-14; sebagian isi halaman fitur/online berasal dari ringkasan, bukan teks penuh)
- https://freecurrencyapi.com/docs/ (plus `llms-full.txt`, `openapi.yaml`, `/v1/agent/plans`; dibaca 2026-12-14). Ketentuan layanan belum dibaca.
- https://freecurrencyapi.com/ (FAQ lisensi), https://currencyapi.com/pricing/ , https://currencyapi.com/trust/ (dibaca 2026-12-14; halaman /terms 404).
- Belum dibaca: `help.accurate.id`, `accurate.id/api-integration/`.
