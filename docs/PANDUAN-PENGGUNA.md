# Panduan pengguna dasar (SIAK Accounting)

Panduan singkat untuk pemakaian harian. Tangkapan layar belum ada.

## 1. Mulai
1. Masuk dengan Eraya SSO atau akun SIAK, lalu buat perusahaan. NPWP boleh dikosongkan: pembukuan tetap berjalan, modul pajak baru aktif bila NPWP diisi.
2. Ikuti langkah awal: identitas usaha → bagan akun (templat jasa/dagang atau impor CSV) → akun kas/bank → periode.
3. Ajak anggota di **Pengaturan → Anggota**. Peran: pemilik, admin, akuntan, staf, pembaca. Pembaca hanya bisa melihat. Kolom **Boleh masuk dari** membatasi tiap anggota ke aplikasi desktop, website di komputer, dan/atau HP; pemilik selalu boleh dari semuanya.
4. Di aplikasi desktop, tampilan bisa diperbesar seperti di browser: **Ctrl +**, **Ctrl −**, atau **Ctrl + roda mouse**; **Ctrl+0** kembali ke 100%. Ukurannya diingat di komputer itu.

## 2. Pembukuan harian
- **Kas & Bank**: penerimaan, pengeluaran, transfer. Tiap transaksi langsung menjadi jurnal posted. Rekonsiliasi bank dicatat per akun.
- **Jurnal**: buat draf, periksa, posting. Jurnal posted tidak bisa diubah; koreksi memakai jurnal balik. Posting massal dan templat jurnal tersedia.
- **Saldo awal**: isi sekali di periode pertama tahun buku, lalu posting.
- **Impor CSV**: akun, saldo awal, pelanggan/pemasok. Pratinjau menunjukkan galat per baris; satu baris salah = tidak ada yang tersimpan. Untuk akun, kolom `noncurrent` (opsional, isi 1) menandai aset tidak lancar atau kewajiban jangka panjang.

## 3. Penjualan dan pembelian
- **Penjualan**: penawaran → faktur; penerimaan pembayaran dengan alokasi; uang muka; nota kredit. Cetak faktur dari browser; kirim email berisi ringkasan (tanpa lampiran PDF).
- **Pembelian**: pesanan → tagihan; pembayaran dengan alokasi; uang muka; nota debit; biaya tanpa tagihan. Pembayaran jasa dapat memotong PPh 23/4(2).
- **Persediaan**: stok per gudang, rata-rata bergerak atau FIFO, batch/seri, rakitan, konsinyasi. Faktur penjualan barang stok otomatis membuat jurnal HPP.
- **Valas**: aktifkan mata uang di **Pengaturan → Mata uang**, isi kurs (otomatis atau manual). Faktur/tagihan valas disimpan dalam rupiah; selisih kurs saat pelunasan dijurnal otomatis. Di **Laporan → Saldo valas**, pilih nilai rupiah memakai **kurs dokumen** (tersimpan) atau **kurs terbaru**; pilihan ini hanya mengubah tampilan, untuk membukukannya jalankan revaluasi. Untuk melihat Beranda dan laporan dalam dolar atau mata uang lain, pilih **Mata uang tampilan** di **Profil & login**.

## 4. Pajak
Modul pajak aktif setelah NPWP diisi dan status PKP ditandai di **Pengaturan → Pajak**. Semua tarif awal berstatus `needs_review` sampai diverifikasi operator. Jangan pakai angkanya untuk lapor sebelum diverifikasi. **Dokumen pajak hanya membaca faktur/tagihan; jurnal tidak berubah.**

### 4.1 Profil dan faktur keluaran
- **Profil pajak**: NITKU (22 digit, berawalan NPWP) dan alamat pajak.
- **Faktur pajak keluaran** (`/tax/out`, menu Penjualan): buat dokumen dari faktur penjualan ber-PPN. Pilih kode transaksi 01–10, isi pembeli (NPWP atau NIK 16 digit; NPWP lama 15 digit diberi awalan 0 otomatis). DPP/PPN disalin dari faktur.
- **Nomor seri (NSFP)**: tempel nomor dari Coretax (17 digit = kode transaksi + status + tahun + urut). Nomor harus unik. Dokumen diterbitkan memakai nomor yang cocok; nomor lalu ditandai terpakai.
- **Faktur pengganti**: tombol **Ganti** membuat draf pengganti (status 01) dan menandai faktur asal "Diganti". Bila pengganti dibatalkan, faktur asal kembali ke status semula dan penggantian bisa diulang.
- **Faktur batal**: tombol **Batalkan** untuk salah identitas. Nomor seri yang sudah terbit tetap terpakai.
- **Nota retur**: dibuat dari nota kredit ber-PPN. Nomor otomatis `NR/<tahun>/<urut>` dan tertaut ke faktur pajak asal.

### 4.2 Faktur masukan
- **Faktur pajak masukan** (`/tax/in`, menu Pembelian): catat faktur dari penjual untuk tiap tagihan ber-PPN. Isi NSFP penjual, masa dikreditkan (bulan faktur sampai 3 bulan sesudahnya), dan tanda kreditabel. Bila tidak dikreditkan (B3), pilih alasan.

### 4.3 Bukti potong dan setoran
- **Bukti potong keluaran** (`/tax/withholding`, menu Pembelian): dibuat dari pembayaran hutang yang memotong PPh. Tombol **Buat untuk masa ini** membuat slip untuk semua pembayaran yang belum punya slip. Satu pembayaran = satu slip.
- **Setoran**: isi jenis pajak, masa, jumlah, kode billing 15 digit, NTPN 16 karakter, dan tanggal bayar. NTPN tidak boleh ganda.
- **Tautan slip ke setoran**: centang slip yang ditutup setoran itu di form setoran. Hanya slip dengan jenis PPh yang cocok yang tampil (PPh 23 dengan setoran PPh 23, dan seterusnya). Setoran PPN tidak bisa menutup slip. Tombol **Lepas** membatalkan tautan tanpa menghapus setoran.
- **Bukti potong masuk**: catat bukti potong dari pelanggan (nomor, DPP, PPh). Nomor harus unik.

### 4.4 PPh 21 karyawan
- **Master karyawan** (`/payroll`, menu Pembelian): isi kode, nama, NPWP atau NIK (16 digit), status PTKP, dan tanda DTP. Kategori TER dihitung otomatis dari PTKP: TK/0, TK/1, K/0 = A; TK/2, TK/3, K/1, K/2 = B; K/3 = C.
- **Tabel TER**: klik **Unduh templat** untuk mendapat 125 baris resmi (kategori A/B/C) dari PP 58/2023 Lampiran, lalu impor balik. Bisa juga ditempel manual dengan format `kategori,batas bawah,batas atas,tarif`. Batas atas kosong berarti tanpa batas. Impor mengganti seluruh tabel; rentang yang tumpang tindih ditolak.
- **Verifikasi tabel**: tombol **Verifikasi tabel** membandingkan tabel perusahaan dengan templat resmi baris per baris, lalu menandai tabel "Terverifikasi" bila sama. Impor baru membatalkan tanda verifikasi.
- **Hitung PPh 21 Januari–November**: pilih masa, isi bruto bulanan tiap karyawan, lalu simpan. PPh 21 = bruto × tarif TER. Karyawan DTP dihitung 0 dan nilai DTP dicatat. Simpan ulang untuk masa yang sama mengganti hasil lama.
- **Desember (setahun)**: PPh 21 Desember = PPh setahun menurut tarif Pasal 17 − PPh yang sudah dipotong Januari–November. Bruto setahun dijumlah dari perhitungan bulanan yang tersimpan. Biaya jabatan 5% (maksimal 6.000.000 setahun), PTKP sesuai status, PKP dibulatkan ke bawah ribuan. Kolom tambahan tampil di hasil: bruto setahun, PKP, PPh setahun, dan yang sudah dipotong.
- **Honorarium bukan pegawai**: isi tanggal, jenis, penerima, NPWP, dan bruto. Bukan pegawai memakai DPP 50% bruto dengan tarif Pasal 17. Pekerja harian sampai 450.000 bebas pajak, sampai 2.500.000 kena 0,5%, di atasnya 50% bruto × Pasal 17. Hasil menampilkan DPP dan PPh 21.
- **PPh 26**: untuk pembayaran ke bukan penduduk. Isi tanggal, penerima, negara, bruto, dan tarif. Tarif umum 20%; isi tarif P3B bila lebih rendah (maksimal 20%). Hasil menampilkan PPh 26 dan jurnal draf.
- **Jurnal gaji**: isi tiga akun di **Akun jurnal gaji** (beban gaji, utang PPh 21/26, kas/bank). Setelah itu setiap perhitungan gaji dan honorarium membuat jurnal: beban gaji (debit), utang PPh 21 (kredit), kas/bank (kredit). Jurnal dibuat sebagai **draf**; buka menu **Jurnal** untuk memeriksa lalu memposting. Simpan ulang gaji mengganti draf lama.
- **Jurnal sudah diposting**: simpan ulang gaji atau hapus honorarium/PPh 26 ditolak dengan pesan `PAYROLL_JOURNAL_POSTED`. Balik jurnalnya dulu lewat menu Jurnal, lalu ulangi. Ini mencegah jurnal terposting hilang tanpa jejak.

- **Bukti potong 1721-A1**: di bagian **Bukti potong 1721-A1** pilih tahun, isi tanggal terbit dan penandatangan, lalu **Terbitkan semua** (atau **Terbitkan** per karyawan). Hanya karyawan yang sudah punya perhitungan Desember. Nomor `A1/<tahun>/<urut>`. **Cetak / PDF** membuka dialog cetak browser (pilih Simpan sebagai PDF); **Unduh CSV** memuat semua slip tahun itu. Selama slip ada, perhitungan gaji tahun itu terkunci (`PAYROLL_A1_ISSUED`); hapus slipnya dulu untuk menghitung ulang. Tidak membuat jurnal.

### 4.5 Rekap, ekspor Coretax, kalender
- **Rekap SPT** (`/tax/spt`, menu Laporan): pilih masa. Tampil A1 (keluaran normal), A2 (pengganti), nota retur (mengurangi PPN keluaran), B1 (masukan dikreditkan), B2 (masukan pengganti — belum ada datanya), B3 (tidak dikreditkan), PPN kurang bayar, PPh dipotong/disetor, dan rekonsiliasi buku besar. Selisih bukan nol tampil merah. Buku besar di sini hanya menghitung pajak yang timbul pada masa itu. Jurnal setoran PPN/PPh dan kompensasi PPN tidak ikut, dengan atau tanpa kas/bank. Koreksi yang lawannya beban, pendapatan, atau piutang/utang usaha tetap dihitung. Rekap ini dipakai untuk SPT. Tombol **CSV** mengunduh seluruh rekap; **Cetak / simpan PDF** membuka dialog cetak browser.
- **Rekap pajak lama** (`/reports/tax-recap`, menu Laporan): tetap tersedia untuk melihat PPh per kode potongan dalam rentang tanggal. Bukan pengganti rekap SPT.
- **Ekspor Coretax** (`/tax/coretax`, menu Pembelian): pilih masa dan jenis dokumen, klik **Periksa** untuk melihat masalah validasi, lalu **Unduh XML**. Satu masalah saja menggagalkan ekspor.
- **Kesiapan unggah**: tombol ini memeriksa lima hal sekaligus: validasi faktur, validasi bukti potong, rekap sama dengan buku besar, setoran PPh sama dengan potongan, dan tidak ada hasil Coretax yang ditolak. Semua hijau berarti berkas siap diunggah.
- **Impor hasil**: setelah unggah, tempel hasil dari Coretax dengan format satu baris per dokumen: `nomor,status,pesan`. Status `accepted` atau `rejected`. Hasil tampil per dokumen dan bisa diimpor ulang (baris lama diperbarui).
- **Kalender pajak** (`/tax/calendar`, menu Laporan): jatuh tempo 12 masa, status per masa (Selesai / Perlu dicek / Kosong), daftar masalah kepatuhan, dan PPh final UMKM 0,5% dengan pelacak omzet. Tanggal jatuh tempo masih perlu dicek ke aturan resmi.

### 4.6 Aset tetap
Menu **Pembelian → Aset tetap**. Isi dulu empat akun di **Setelan akun aset** (aset tetap, akumulasi penyusutan, beban penyusutan, laba/rugi pelepasan).
- **Tambah aset**: nama, tanggal perolehan, harga, nilai sisa, umur (bulan), metode (garis lurus atau saldo menurun dengan tarif tahunan). Aset hanya bisa diubah atau dihapus selama belum disusutkan dan belum dilepas.
- **Dari tagihan pembelian**: buka tagihan, isi blok **Jadikan aset tetap**. SIAK membuat jurnal draf yang memindahkan nilai dari beban pembelian ke akun aset; tagihan tidak berubah. Satu tagihan boleh dijadikan beberapa aset sampai nilai bebannya habis.
- **Penyusutan**: pilih bulan di **Susutkan sampai bulan**, lalu **Jalankan penyusutan**. Bulan mulai dipakai dihitung penuh; bulan pelepasan tidak disusutkan. Hasilnya satu jurnal **draf** per bulan; periksa dan posting lewat menu Jurnal. Menjalankan ulang tidak menggandakan. Run bulan terakhir bisa dihapus selama jurnalnya masih draf; jurnal yang sudah diposting harus dibalik dulu lewat menu Jurnal.
- **Pelepasan**: klik **Lepas** pada aset, isi tanggal dan hasil jual (serta akun penerimaan). Penyusutan harus sudah dijalankan sampai bulan sebelum tanggal pelepasan. Jurnal draf mencatat laba/rugi pelepasan; bisa dibatalkan selama masih draf.
- **Jadwal** per tahun dan **daftar aset per tanggal** tersedia di halaman yang sama (unduh CSV).

### 4.7 Penyusutan fiskal
Menu **Laporan → Penyusutan fiskal**. Buku fiskal hanya laporan: tidak ada jurnal, buku besar tetap komersial.
- SIAK **tidak menanam tarif**. Impor kelompok aset dari lampiran resmi (PMK 72/2023) satu baris per kelompok: `kode,nama,umur_tahun,tarif_saldo_menurun_%` (kosongkan tarif bila hanya garis lurus, mis. bangunan), dan isi **sumber data** beserta tanggal pengecekannya. Mengimpor ulang mengganti semua kelompok.
- Pilih kelompok dan metode (garis lurus / saldo menurun) tiap aset di bagian **Kelompok fiskal per aset**. Aset tanpa kelompok tidak ikut laporan dan jumlahnya ditampilkan.
- **Laporan beda** per tahun: penyusutan komersial, fiskal, selisih (fiskal − komersial), dan beda waktu sampai akhir tahun (akumulasi fiskal − akumulasi komersial). Hitungan bulanan sejak bulan mulai dipakai, nilai sisa 0, umur = tahun kelompok × 12. Angka ini bahan koreksi fiskal / lampiran SPT Badan; SIAK belum menyusun SPT Tahunan.

## 5. Akhir bulan dan akhir tahun
- **Tutup periode** setelah semua draf bulan itu diposting. Buka kembali hanya bila bulan sesudahnya belum ditutup, dengan alasan tertulis.
- **Penutup tahun**: buat draf jurnal penutup untuk tahun buku di **Periode**, periksa, lalu posting. Bila ada transaksi baru sesudah draf dibuat, hapus draf dan buat lagi.

## 6. Pemilik dan pemegang saham
Daftarkan pemegang saham di `/equity`, lalu catat setoran modal, prive, dividen, atau pinjaman pemilik. Akun Dividen (3105) dan Utang kepada Pemilik (2106) dibuat otomatis bila belum ada.

**Pinjaman & pembiayaan** (`/financing`): pinjaman dari bank, pemegang saham, atau pihak lain dicatat sebagai **utang**, bukan modal. Pilih jadwal anuitas (cicilan tetap) atau bunga flat. Pencairan langsung menjadi jurnal terposting (kas ↔ utang), dan tombol **Bayar angsuran berikutnya** memposting pokok (menurunkan utang) dan bunga (beban bunga) sesuai jadwal, berurutan. Pinjaman pemilik juga masuk sub-ledger ekuitas supaya akun Utang kepada Pemilik tetap sama dengan jumlah per pemilik. Akun bawaan: 2106 (pemilik), 2107 (lainnya), beban bunga 8101; tidak ada kolom akun per pinjaman. Pinjaman terposting tidak bisa dihapus; koreksi lewat jurnal balik.

## 7. Beberapa perusahaan dalam satu organisasi
Pemilik/admin organisasi dapat membuat akun grup, memetakan akun tiap perusahaan, dan membaca laporan gabungan di `/group`. Akun yang belum dipetakan tetap tampil sebagai "Belum dipetakan". Eliminasi transaksi antar perusahaan belum ada.

## 8. Laporan
Neraca saldo, buku besar, jurnal umum, laba rugi, neraca, arus kas, umur piutang/hutang, nilai persediaan, rekonsiliasi buku pembantu, saldo valas, rekap pajak per kode PPh (`/reports/tax-recap`), rekap SPT (`/tax/spt`), kalender pajak (`/tax/calendar`), dan laporan UMKM. Ekspor CSV atau cetak ke PDF dari browser. Tambahan W36:
- **Laba rugi** (`/reports/income`): pendapatan bersih, HPP, laba kotor, beban operasional, laba usaha, pendapatan/beban lain, lalu laba bersih, berikut persen terhadap pendapatan. Bisa dibandingkan dengan periode sebelumnya atau tahun lalu, dan ditampilkan rinci per akun atau ringkas per kelompok.
- **Neraca** (`/reports/balance-sheet`): aset lancar dan tidak lancar, kewajiban jangka pendek dan jangka panjang, serta ekuitas, dengan jumlah per kelompok akun. Aset tetap (dan akun lain dalam kelompok yang sama) dihitung tidak lancar. Pinjaman dari menu **Pinjaman & pembiayaan** dibagi otomatis: pokok yang jatuh tempo dalam 12 bulan masuk jangka pendek, sisanya jangka panjang. Akun lain dihitung lancar/jangka pendek, kecuali ditandai **Aset tidak lancar** atau **Kewajiban jangka panjang** di **Akuntansi → Bagan akun** (ubah akun, centang penandanya). Penanda pada folder berlaku untuk semua akun di dalamnya.
- **Rekap gaji & PPh 21** (`/reports/payroll`): per karyawan, per bulan, atau rincian satu masa. Hanya gaji bruto yang tercatat; tunjangan dan BPJS tidak dirinci. Laporan ini dan honorarium hanya terlihat oleh peran yang punya izin **Penggajian**.
- **Honorarium & PPh 26** (`/reports/honorarium`): pembayaran ke bukan pegawai, pekerja harian, dan pihak luar negeri beserta pajaknya.
- **Penjualan & laba per barang** (`/reports/item-sales`): penjualan sebelum PPN, HPP dari kartu stok, laba kotor, dan margin. Jasa atau barang tanpa stok tidak punya HPP, jadi tidak masuk hitungan laba.
- **Daftar aset & penyusutan** (`/reports/assets`): nilai per tanggal, diringkas per kategori.
- **Rekap bukti potong PPh** (`/reports/withholding`): PPh yang dipotong dari pemasok, yang sudah dan belum disetor (berikut NTPN), serta pembayaran yang belum dibuatkan bukti potong.
- **Rekap biaya** (`/reports/expenses`): beban operasional dan beban lain per akun, bulan, dan pemasok. Tanpa HPP.
- **Anggaran vs realisasi** (`/reports/budget`): isi anggaran bulanan per akun laba rugi (angka positif untuk pendapatan maupun biaya; kolom "Setahun" membagi rata ke 12 bulan), lalu bandingkan dengan jurnal terposting sampai bulan terpilih. Untuk biaya, selisih positif berarti melebihi anggaran.
- **Pusat biaya/laba** (`Pengaturan → Pusat biaya/laba`): label pada baris jurnal (kolom *Pusat* muncul di form jurnal bila ada pusat aktif). Label tidak menambah akun dan tidak bisa diubah setelah jurnal terposting; jurnal balik membawa label yang sama. Pusat yang sudah dipakai tidak bisa dihapus, hanya dinonaktifkan.
- **Laporan kustom** (`/reports/custom`): pilih rentang, kelas akun, pusat biaya, pengelompokan (akun, kelas, bulan, pusat), dan kolom; simpan dengan nama lalu jalankan lagi kapan saja. Jurnal penutup tahun tidak dihitung. Bersih = kredit − debit.
- **Perubahan ekuitas** (`/reports/equity-changes`): saldo awal, mutasi, saldo akhir per akun ekuitas plus baris laba/rugi yang belum ditutup (jumlahnya sama dengan total ekuitas di neraca), dan rincian per pemegang saham.

## 9. Batasan yang perlu diketahui
- Tarif pajak bawaan belum diverifikasi konsultan; statusnya terlihat di **Pengaturan → Pajak**. Tanggal jatuh tempo di kalender juga belum diverifikasi.
- Ekspor Coretax masih memakai templat SIAK versi sendiri (`siak-coretax-2026.1`), bukan skema resmi DJP, dan belum ada format Excel.
- Unggah nyata ke Coretax belum diuji. Langkah ujinya ada di `docs/UJI-UNGGAH-CORETAX.md` dan butuh akun Coretax perusahaan uji.
- PPh 21 sudah mencakup Desember dan honorarium. PPh 26 tersedia. Jurnal gaji dibuat sebagai draf dan jurnal terposting dilindungi dari penggantian.
- Aset tetap: aset lama dengan akumulasi awal belum bisa dimasukkan (penyusutan mulai dari bulan mulai dipakai). Penyusutan fiskal hanya laporan dan tarifnya harus diimpor sendiri dari lampiran resmi.
- Rekap SPT belum memasukkan PPh 21/26, impor/ekspor, dan pemungut.
- Nota retur belum mengurangi PPh; baru mengurangi PPN keluaran.
- Email faktur belum memuat lampiran PDF.
- Pembayaran langganan masih mode sandbox.
