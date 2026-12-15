# PRD — Modul Pajak SIAK Accounting

| | |
|---|---|
| Versi | 0.1 (draf) |
| Tanggal | 2026-12-14 (kondisi regulasi dibaca per tanggal ini) |
| Induk | [PRD-SIAK-Accounting.md](PRD-SIAK-Accounting.md) (menggantikan §7.8 versi ringkas) |
| Cakupan | PPN, PPh (21, 22, 23, 26, 4(2), 15, final UMKM), faktur pajak, bukti potong, SPT Masa, kurs pajak, penyusutan fiskal, rekonsiliasi fiskal |

> **Cara membaca label kepastian** (dari riset ke sumber DJP/Kemenkeu/DDTC/Ortax):
> **[V]** = ditemukan di sumber yang dibuka saat riset. **[TP]** = sumber saling bertentangan atau tidak pasti. **[I]** = ingatan peneliti dari regulasi dasar, **belum dibuka ulang** di teks resmi. **[VERIFIKASI]** = wajib dicek ke teks peraturan (JDIH/pajak.go.id) atau konsultan pajak sebelum menjadi aturan sistem.
> Sebagian besar teks peraturan asli (PDF JDIH) **tidak berhasil dibaca** saat riset; banyak fakta bersumber dari kutipan DJP dan media pajak. Dokumen ini menentukan *apa yang dibangun dan bagaimana dibuat aman terhadap perubahan aturan*, bukan menggantikan nasihat pajak.

---

## 1. Tujuan

1. Pengguna mencatat transaksi sekali; sistem menghitung PPN dan PPh yang melekat, menjurnalnya, dan menyiapkan **data siap lapor** (faktur pajak, bukti potong, lampiran SPT Masa).
2. Perubahan tarif/aturan **tidak** menuntut perubahan kode: tarif, kode, dan format ada di **tabel aturan bertanggal berlaku**.
3. SIAK menghasilkan berkas yang **bisa diunggah ke Coretax DJP** (XML/Excel) tanpa mengetik ulang. Integrasi langsung lewat PJAP adalah fase lanjutan.
4. Setiap angka pajak dapat ditelusuri ke transaksi sumber, kode objek, tarif yang dipakai, dan versi aturannya (audit).

**Bukan tujuan:** menjadi PJAP; menyampaikan SPT atas nama WP tanpa unggah oleh pengguna; memberi nasihat pajak; menghitung PPh badan penuh/SPT Tahunan otomatis (hanya data pendukung, R4).

## 2. Lanskap regulasi (hasil riset 2026-12-14)

### 2.1 Sistem pelaporan: Coretax
| Fakta | Status | Sumber |
|---|---|---|
| Coretax DJP menggantikan e-Faktur dan e-Bupot lama sejak 2025; e-Bupot 21/26 dan Unifikasi dilebur jadi modul **e-Bupot** Coretax | [V] | news.ddtc.co.id/berita/nasional/1818044 |
| Dasar: PMK 81/2024 (perubahan keempat: PMK 1/2026, berlaku 22 Jan 2026) | [V] | jdih.kemenkeu.go.id/dok/pmk-81-tahun-2024 |
| Faktur pajak & bukti potong: **PER-11/PJ/2025** (berlaku 22 Mei 2025); diubah **PER-12/PJ/2026** (berlaku 1 Okt 2026) | [V] | pajak.go.id/en/regulations/yNdK4DJlB8-per-12-pj-2026 |
| e-Faktur Desktop: sumber berbeda (ditutup vs hanya faktur normal; pengganti/batal wajib Coretax sejak 8 Nov 2025). **Jangan bergantung pada Desktop** | [TP] | news.ddtc.co.id/berita/nasional/1816987 |
| Jalur unggah resmi untuk perangkat lunak pihak ketiga: **Excel → XML (converter DJP) → Impor/Unggah XML di Coretax** | [V] | pajak.go.id/id/reformdjp/coretax/template-xml-dan-converter-excel-ke-xml |
| XSD/daftar field/nomor versi skema resmi tidak ditemukan; DJP mempublikasikan **template + converter**, versinya berubah | [TP] | — |
| API Coretax publik untuk vendor non-PJAP tidak ditemukan. Ada interoperabilitas untuk PJAP/ILAP; spesifikasi tidak publik | [V/TP] | pajak.go.id (pengumuman downtime Mei 2026) |
| PJAP: dasar **PER-5/PJ/2025** (bukan PMK 63/2024); syarat: badan hukum PKP, saham WNI > 50%, infrastruktur & DRC di Indonesia, seleksi 5 tahap, penunjukan 6 tahun; lima layanan wajib (validasi status WP, bukti potong/pungut elektronik, modul e-Faktur, kode billing, penyaluran SPT) | [V sekunder] | news.ddtc.co.id/berita/nasional/1813810 |
| Vendor non-PJAP boleh menyediakan **ekspor berkas untuk diunggah manual** (tidak ditemukan larangan; Accurate Online mendukung ekspor XML Coretax) | [V sekunder, VERIFIKASI pasal] | accurate.id/ekonomi-keuangan/xml-coretax/ |
| Penandatangan faktur/bupot: sertifikat elektronik (PSrE) atau kode otorisasi DJP milik **orang pribadi**; akun badan menunjuk penandatangan lewat role (PER-12/PJ/2026 membolehkan lebih dari satu) | [V] | news.ddtc.co.id/review/konsultasi-coretax/1808254 |
| NPWP 16 digit/NIK dan **NITKU** (tempat kegiatan usaha) wajib dipakai pada bupot | [V sekunder] | pajak.go.id/id/siaran-pers (PMK 136/2023) |

**Konsekuensi desain:** SIAK menjadi *penyedia data + berkas siap unggah*; penandatanganan dan pengunggahan dilakukan pengguna di Coretax. Penyambungan langsung (host-to-host) hanya lewat **PJAP mitra** (lihat §11).

### 2.2 PPN (ringkasan fakta)
| Fakta | Status |
|---|---|
| Tarif UU PPN **12%**; barang/jasa **non-mewah** dipungut efektif **11%** lewat **DPP nilai lain 11/12** (PMK 131/2024; berlaku 1 Jan 2025). Masih berlaku 2026 (lampiran PMK 4/2026, 24/2026, 43/2026) | [V] |
| PMK 11/2025 menyatukan aturan "nilai lain" dan "besaran tertentu" yang tersebar (berlaku surut 1 Jan 2025). Rincian daftar penyerahan **tidak terbaca** | [V / VERIFIKASI daftar] |
| Barang mewah: 12% dari harga jual/nilai impor + PPnBM (20–75% non-kendaraan; 10–95% kendaraan, menurut lampiran) | [V / VERIFIKASI tarif] |
| Pengusaha kecil: omzet ≤ **Rp4,8 miliar**/tahun buku; boleh memilih PKP sukarela. Wajib lapor untuk dikukuhkan PKP bila terlampaui: **paling lambat akhir tahun buku** (dilaporkan DDTC; aturan lama: akhir bulan berikutnya); mulai memungut di masa pajak pertama tahun buku berikutnya | [TP, VERIFIKASI PMK 81/2024 Pasal 62 jo. PMK 1/2026] |
| **Kode transaksi faktur pajak (PER-11/PJ/2025 Pasal 37): 01** penyerahan biasa, **02** ke pemungut instansi pemerintah, **03** ke pemungut lain/Pasal 32A KUP, **04** DPP nilai lain, **05** besaran tertentu (termasuk pemakaian sendiri/pemberian cuma-cuma), **06** turis asing (VAT refund), **07** tidak dipungut/ditanggung pemerintah, **08** dibebaskan, **09** aktiva tidak untuk dijual (Pasal 16D), **10** penyerahan lain (tarif khusus selain 12%) | [V] |
| **NSFP 17 digit**: 2 digit kode transaksi + 2 digit kode status (00 normal) + 13 digit (2 tahun + 11 urut). **Diberikan otomatis** oleh Coretax saat faktur ditandatangani dan diunggah; tidak diminta manual | [V] |
| Batas unggah/persetujuan faktur: **tanggal 20** bulan berikutnya (Pasal 44) | [V] |
| Faktur pengganti: dibuat dengan memperhitungkan nota retur/pembatalan (nilai neto), Pasal 48; faktur batal bila identitas pembeli salah lalu dibuat baru, Pasal 49; **nota retur dibuat pembeli** dan disampaikan ke PKP penjual lewat Coretax (PMK 81/2024 Pasal 288) | [V] |
| Pajak masukan dikreditkan di masa yang sama (Pasal 375); pengecualian dokumen tertentu hingga **3 masa berikutnya** (Pasal 376; DJP KT-08/2025) | [V / TP redaksi] |
| SPT Masa PPN bentuk lama 1111/1107 digantikan format Coretax; lampiran **A1** ekspor, **A2** keluaran dalam negeri, **B1** masukan impor & pemanfaatan luar daerah pabean, **B2** masukan dalam negeri, **B3** masukan tidak dikreditkan/berfasilitas, **C** PPN dipungut sebagai pihak lain | [V] |
| PER-12/PJ/2026 (1 Okt 2026): pembetulan SPT Masa memakai skema **replace** (memperhitungkan setoran dan restitusi yang ada), bukan selisih dengan SPT sebelumnya | [V] |
| Batas setor & lapor SPT Masa PPN | [VERIFIKASI] (praktik umum: setor sebelum lapor; lapor akhir bulan berikutnya) |
| Faktur digunggung, saat pembuatan faktur (penyerahan/uang muka/termin), daftar pajak masukan tidak dapat dikreditkan (Pasal 9(8) UU PPN) | [I / VERIFIKASI] |
| Kategori: **tidak dipungut** (PP 49/2022) → pajak masukan terkait dapat dikreditkan; **dibebaskan** (Pasal 16B) → tidak dapat dikreditkan; **bukan BKP/JKP** (Pasal 4A) → tidak terutang | [I / VERIFIKASI] |
| PMSE: PMK 60/2022 (pemungut lapor triwulan; penjual bukan pemungut → pembeli menyetor sendiri); PER-12/PJ/2025 mengatur penyetoran | [TP status 2026] |

### 2.3 PPh (ringkasan fakta)
| Fakta | Status |
|---|---|
| **PPh 21**: TER bulanan (PP 58/2023, PMK 168/2023, berlaku 1 Jan 2024), kategori A/B/C menurut status PTKP; **masa pajak terakhir/Desember** dihitung setahun dengan tarif Pasal 17 dikurangi pemotongan Jan–Nov. **Tabel TER lengkap tidak diambil** (harus diimpor dari Lampiran PMK 168/2023) | [V dasar; tabel VERIFIKASI] |
| Kategori TER: A = TK/0, TK/1; B = TK/2, TK/3, K/0, K/1; C = K/2, K/3 | [TP / VERIFIKASI Lampiran A] |
| Pasal 17: 5% s.d. Rp60 jt; 15% s.d. Rp250 jt; 25% s.d. Rp500 jt; 30% s.d. Rp5 M; 35% di atasnya | [I] |
| **PTKP** masih PMK 101/PMK.010/2016: TK/0 Rp54.000.000; K Rp58.500.000; +Rp4.500.000 per tanggungan (maks 3). Kenaikan 2027 baru dikaji | [V] |
| Bukan pegawai (honor, tenaga ahli): DPP 50% × bruto, tarif Pasal 17; tanpa NPWP +20% | [I] |
| Pesangon (0% s.d. Rp50 jt, 5% s.d. Rp100 jt, 15% s.d. Rp500 jt, 25% di atasnya, PP 68/2009) dan THT/JHT/pensiun | [I / VERIFIKASI] |
| **PPh 21 DTP** (ditanggung pemerintah): PMK 105/2025 untuk masa Jan–Des 2026 sektor tertentu (batas penghasilan ± Rp10 jt); SPT & bupot kini punya isian "PPh ditanggung pemerintah" | [V / VERIFIKASI syarat] |
| **PPh 23**: 2% jasa (daftar PMK 141/PMK.03/2015) dan sewa selain tanah/bangunan; 15% dividen/bunga/royalti/hadiah; tanpa NPWP +100% | [I] |
| **PPh 4(2) final**: sewa tanah/bangunan 10%; jasa konstruksi (PP 9/2022; angka 1,75%/2,65%/3,5% dst — angka pengguna "1,75/2/3/4/6%" **tidak cocok**); bunga deposito; pengalihan tanah/bangunan 2,5%; saham bursa 0,1% | [I / VERIFIKASI tiap tarif] |
| **PPh 22**: impor (2,5% API / 7,5% non-API / 0,5% tertentu), bendahara pemerintah 1,5%, pemungut barang tertentu; **marketplace 0,5%** (PMK 37/2025, berlaku 14 Jul 2025; tidak dipungut bila omzet merchant ≤ Rp500 jt; sifat final/non-final **[TP]**) | [V marketplace; I sisanya] |
| **PPh 15** (pelayaran/penerbangan/asuransi, norma khusus) dan **PPh 26** (20% WP luar negeri, P3B dengan SKD) | [I / VERIFIKASI] |
| **PPh final UMKM 0,5%** (PP 55/2022, diubah **PP 20/2026**, berlaku 22 Apr 2026): omzet ≤ Rp4,8 M; **OP dan PT Perorangan tanpa batas waktu**; koperasi 4 tahun pajak; **CV, firma, PT** tidak bisa mendaftar baru (yang berjalan lanjut sampai jangka waktunya habis); pekerjaan bebas (dokter, kreator konten, dsb.) dikecualikan; klausul anti-pemecahan usaha | [V / VERIFIKASI ketentuan peralihan] |
| PPh Badan 22%; fasilitas Pasal 31E (50% atas bagian peredaran s.d. Rp4,8 M untuk omzet ≤ Rp50 M) | [I] |
| **Bukti potong di Coretax**: BP21, BP26, BPA1 (pegawai tetap masa terakhir), BPA2, **BPPU** (PPh 4(2), 15, 22, 23 untuk WPDN), **BPNR** (non-residen), BPE | [V sebagian, BPE TP] |
| Isian bukti potong: identitas penerima (NIK/NPWP, nama, **NITKU**), identitas pemotong, **kode objek pajak (KOP)**, DPP, tarif, PPh, tanggal, penandatangan; **DPP dan PPh dibulatkan rupiah penuh** (Pasal 129 PER-11); bupot PPh 21/26 tidak dibuat bila tidak ada pembayaran | [V] |
| Batas **setor tanggal 10**, **lapor tanggal 20** bulan berikutnya; tidak diubah PER-12/PJ/2026 | [V lapor; I setor] |
| PPh final UMKM disetor paling lambat tanggal 15 bulan berikutnya | [I] |
| Relaksasi transisi: SPT Masa PPh 21 Des 2025 batas 20 Jan 2026 → 28 Feb 2026 (PENG-21/PJ.09/2026) | [V] |

### 2.4 Penyusutan fiskal, e-Meterai, pembukuan
| Fakta | Status |
|---|---|
| Penyusutan fiskal sekarang mengacu **PMK 72/2023** (mencabut PMK 96/2009, 248/2008, 249/2008). **Tarif PMK 72/2023 belum terbaca**; jangan memasukkan tarif lama (kelompok 1–4: 25/12,5/6,25/5% GL) tanpa verifikasi | [V pencabutan; TP tarif] |
| Bangunan hanya garis lurus (UU PPh Pasal 11) | [I] |
| e-Meterai: UU 10/2020, PP 86/2021, PMK 78/2024 (mencabut PMK 134/2021, 133, 151/2021); tarif tetap **Rp10.000**; batas dokumen **> Rp5 juta** berasal dari aturan lama **[VERIFIKASI di PMK 78/2024]** | [V / VERIFIKASI] |
| Pembukuan: UU KUP Pasal 28; PMK 54/2021; penyimpanan **10 tahun**, termasuk dokumen elektronik, di Indonesia. Bahasa Indonesia & rupiah **[VERIFIKASI]** | [V / VERIFIKASI] |
| SPT Tahunan Badan di Coretax: rekonsiliasi per sektor usaha, ± 14 lampiran; panduan XML v3 Mar 2026 tersedia di pajak.go.id | [V sekunder] |

## 3. Prinsip desain

1. **Aturan = data, bukan kode.** Tarif, kategori, kode transaksi, kode objek pajak (KOP), PTKP, tabel TER, tarif penyusutan, dan batas waktu disimpan dalam tabel `tax_rules` bertanggal berlaku (`valid_from`, `valid_to`), dikelola **operator platform** dan dibagikan ke semua perusahaan. Dokumen yang sudah dibuat menyimpan **salinan** nilai yang dipakai (tarif, kode, versi aturan), sehingga perubahan aturan tidak mengubah dokumen lama.
2. **Setiap aturan membawa status verifikasi** (`verified`, `needs_review`) dan sumber (nomor peraturan + URL). Aturan `needs_review` tampil dengan peringatan di UI dan tidak dipakai otomatis untuk berkas lapor sebelum disetujui operator.
3. **Pajak selalu dalam rupiah**, pembulatan sesuai aturan (bupot: rupiah penuh). Mata uang asing dikonversi dengan **kurs pajak (KMK)**, terpisah dari kurs akuntansi (§9).
4. **Posted immutable.** Dokumen pajak terbit (faktur dengan NSFP, bupot bernomor) tidak diedit; koreksi lewat dokumen pengganti/batal/pembetulan, mengikuti urutan dokumen DJP.
5. **Ekspor dulu, integrasi kemudian.** Berkas unggah dibuat dari **templat berversi** (`export_templates`) agar perubahan format DJP cukup memperbarui templat.
6. **Jejak audit penuh:** transaksi → baris pajak → dokumen pajak → berkas lapor → status lapor.
7. **Tidak ada keputusan pajak tersembunyi:** hitungan otomatis selalu bisa dilihat rinciannya dan dapat ditimpa pengguna berhak dengan alasan tercatat (log).

## 4. Data master pajak

### 4.1 Profil pajak perusahaan
| Kolom | Catatan |
|---|---|
| NPWP (16 digit), nama sesuai NPWP, alamat | NIK sebagai NPWP untuk OP. **Opsional**: perusahaan tanpa NPWP memakai SIAK hanya untuk pembukuan; seluruh modul pajak (FR-TX-1xx s.d. 6xx) nonaktif dan tersembunyi sampai NPWP diisi. Tidak ada data pajak yang dibuat/diekspor tanpa NPWP |
| **NITKU/ID TKU** per cabang/lokasi | Wajib di bupot; satu per cabang |
| Status PKP + tanggal pengukuhan; status "pengusaha kecil" | Menentukan apakah faktur pajak dibuat |
| Bentuk usaha (OP, PT Perorangan, CV, Firma, PT, koperasi, lainnya) | Menentukan kelayakan PPh final UMKM (PP 20/2026) |
| Pemakai PPh final UMKM: ya/tidak, tahun mulai, jangka waktu | Peringatan bila omzet kumulatif mendekati/melewati Rp4,8 M |
| Penandatangan pajak (orang, jabatan, NPWP/NIK) | Satu atau lebih (PER-12/PJ/2026) |
| Pemungut PPN? Pemungut PPh 22? | Mempengaruhi kode faktur 02/03 |
| Zona/akun pajak default (pemetaan akun, §8) | |

### 4.2 Pihak (pelanggan, pemasok, karyawan, penerima penghasilan)
NPWP/NIK 16 digit, nama, alamat, **status PKP**, status residen (WPDN / WPLN / BUT), negara & TIN (non-residen), **SKD/DGT-1** + masa berlaku, apakah punya NPWP (menentukan tarif +100%/+20%), NITKU lawan transaksi, **SKB/SKET/PP 55** (bebas/ditanggung) beserta nomor & masa berlaku.
Untuk karyawan tambahan: status PTKP, tanggal lahir, jenis kelamin, kategori TER (diturunkan), pegawai tetap/tidak tetap/harian, flag **DTP**.

### 4.3 Kode pajak
Setiap barang/jasa dan setiap baris transaksi mengacu ke **kode pajak** (`tax_codes`) bertanggal berlaku:
| Atribut | Contoh |
|---|---|
| Jenis | `PPN_KELUARAN`, `PPN_MASUKAN`, `PPNBM`, `PPH23`, `PPH4_2`, `PPH22`, `PPH26`, `PPH21`, `FINAL_UMKM`… |
| Perlakuan PPN | `terutang`, `tidak_dipungut`, `dibebaskan`, `bukan_bkp`, `nilai_lain` (11/12), `besaran_tertentu` |
| Tarif & dasar | tarif %, pengali DPP (mis. 11/12), tarif PPnBM |
| Kode transaksi faktur | 01–10 (§2.2) |
| Dapat dikreditkan | ya/tidak/ bersyarat |
| Akun jurnal | akun pajak terutang / dibayar di muka |
| Kode objek pajak (KOP) Coretax | untuk PPh |
| Status verifikasi + sumber aturan | |

Barang/jasa menyimpan **perlakuan PPN default** (BKP/JKP, tidak dipungut, dibebaskan, bukan BKP, mewah) sehingga kode pajak terpilih otomatis saat faktur dibuat; dapat diubah per baris.

## 5. Kebutuhan fungsional — PPN

| ID | Kebutuhan | Prio | Rilis |
|---|---|---|---|
| FR-TX-100 | Master kode pajak bertanggal berlaku (§4.3); operator memperbarui, perusahaan hanya memakai | M | R2 |
| FR-TX-101 | Faktur jual/beli, uang muka, retur memakai kode pajak per baris; hitung DPP, DPP nilai lain (× 11/12), PPN, PPnBM; total dan pembulatan konsisten | M | R2 |
| FR-TX-102 | Perlakuan PPN per jenis penyerahan: terutang, tidak dipungut, dibebaskan, bukan BKP/JKP, nilai lain, besaran tertentu; menentukan **kode transaksi 01–10** otomatis dengan opsi ubah | M | R2 |
| FR-TX-103 | Perusahaan non-PKP / pengusaha kecil: PPN tidak dihitung; peringatan bila omzet tahun buku mendekati/melewati Rp4,8 M dan pengingat batas lapor pengukuhan PKP (aturan batas **[VERIFIKASI]**) | M | R2 |
| FR-TX-104 | Jurnal otomatis PPN keluaran (hutang pajak), PPN masukan (pajak dibayar di muka / dapat dikreditkan), PPN masukan **tidak dapat dikreditkan** masuk biaya/aset terkait | M | R2 |
| FR-TX-110 | **Dokumen Faktur Pajak keluaran** dari faktur penjualan: pembeli (NPWP/NIK, NITKU), kode transaksi, kode status, DPP, DPP nilai lain, PPN, PPnBM, referensi dokumen, tanggal faktur pajak | M | R3a |
| FR-TX-111 | Saat pembuatan faktur pajak mengikuti peristiwa penyerahan/uang muka/termin **[VERIFIKASI Pasal 13 UU PPN]**; daftar faktur pajak belum dibuat/belum diunggah dengan batas tanggal 20 | M | R3a |
| FR-TX-112 | NSFP 17 digit **dicatat dari Coretax** (isi manual/impor setelah unggah); validasi format (2+2+13), keunikan, sesuai kode transaksi. SIAK **tidak** membuat NSFP sendiri | M | R3a |
| FR-TX-113 | **Faktur pajak pengganti** (nilai neto setelah retur/pembatalan, kode status pengganti, referensi ke faktur asal) dan **faktur batal + faktur baru** untuk salah identitas; riwayat per faktur | M | R3a |
| FR-TX-114 | **Nota retur**: retur penjualan dan retur pembelian menghasilkan catatan nota retur; retur pembelian menandai bahwa nota retur dibuat pembeli (SIAK) dan dikirim ke penjual lewat Coretax; dampaknya pada faktur masukan/keluaran dan SPT | M | R3a |
| FR-TX-115 | Faktur pajak masukan: pencatatan faktur penjual (NSFP, tanggal, DPP, PPN), validasi NSFP dan NPWP penjual, status kreditabel, **masa dikreditkan** (default masa faktur; dapat digeser hingga 3 masa berikutnya sesuai aturan **[VERIFIKASI Pasal 376]**) | M | R3a |
| FR-TX-116 | Pajak masukan tidak dikreditkan (B3): alasan terkode (mis. tanpa faktur lengkap, tidak ada hubungan usaha, fasilitas dibebaskan) | M | R3a |
| FR-TX-117 | Impor BKP (PIB, nilai impor, PPN impor) dan pemanfaatan BKP tidak berwujud/JKP dari luar daerah pabean termasuk PMSE self-assess (B1) | S | R3b |
| FR-TX-118 | Ekspor (A1): PEB/persetujuan ekspor, nilai, jenis; PPN 0% | S | R3b |
| FR-TX-119 | Penjualan kepada pemungut (kode 02/03) dan PPN dipungut pihak lain (C) | S | R3b |
| FR-TX-120 | **Rekap SPT Masa PPN per masa pajak**: lampiran A1/A2/B1/B2/B3/C, total PPN keluaran, masukan kreditabel, lebih/kurang bayar, kompensasi dari masa lalu; **cocok dengan buku besar** (saldo akun PPN masuk/keluar) dengan laporan selisih | M | R3a |
| FR-TX-121 | Pembetulan: versi SPT berurutan; **skema replace** sejak 1 Okt 2026 (kurang/lebih bayar memperhitungkan setoran & restitusi yang sudah ada) | S | R3b |
| FR-TX-122 | Status per masa: draf → tertutup untuk lapor → diunggah (isi nomor tanda terima, NTPN) → pembetulan; periode akuntansi yang sudah ditutup tidak mengubah angka SPT yang sudah dilaporkan tanpa menjadi pembetulan | M | R3a |

## 6. Kebutuhan fungsional — PPh

### 6.1 Umum
| ID | Kebutuhan | Prio | Rilis |
|---|---|---|---|
| FR-TX-200 | Objek PPh per baris pembayaran: jenis (21/22/23/26/4(2)/15/final), **KOP Coretax**, tarif, DPP, dasar tarif (normal, tanpa NPWP, P3B, SKB), flag fasilitas dan nomor dokumen fasilitas | M | R2 |
| FR-TX-201 | Pemotongan terjadi pada **tanggal pembayaran atau terutang, mana yang lebih dulu**; menurut jenis pembayaran (kas keluar, faktur pembelian jasa) **[VERIFIKASI]** | M | R2 |
| FR-TX-202 | Jurnal otomatis: PPh dipotong → hutang PPh (kredit), mengurangi pembayaran ke pihak ketiga; setoran → kas/bank; PPh yang dipungut pihak lain atas penjualan kita → **PPh dibayar di muka / kredit pajak** | M | R2 |
| FR-TX-203 | **Bukti potong** terbit per pembayaran (BPPU untuk 23/4(2)/22/15, BPNR untuk non-residen, BP21/BPA1/BPA2 untuk PPh 21) dengan isian di §2.3; nomor, tanggal, penandatangan; status normal/pembetulan/batal | M | R3a |
| FR-TX-204 | **Pembulatan rupiah penuh** untuk DPP dan PPh pada bukti potong | M | R3a |
| FR-TX-205 | Rekap per masa dan per jenis: daftar bukti potong, total dipotong, total disetor, selisih; **cocok dengan buku besar** akun hutang PPh | M | R3a |
| FR-TX-206 | Setoran: kode billing/NTPN, tanggal setor, masa & jenis; menutup hutang PPh | M | R3a |
| FR-TX-207 | PPh yang **dipotong pihak lain** atas pendapatan kita: pencatatan bukti potong masuk (nomor, pemotong, DPP, PPh) dan **rekonsiliasi** dengan piutang/penerimaan; menjadi kredit pajak | M | R3a |
| FR-TX-208 | Pengingat jatuh tempo: setor tgl 10, lapor tgl 20, PPh final UMKM tgl 15 **[VERIFIKASI]**; kalender per perusahaan; daftar belum dilengkapi (NPWP/NITKU kosong) | S | R3a |

### 6.2 PPh 21/26
| ID | Kebutuhan | Prio | Rilis |
|---|---|---|---|
| FR-TX-210 | Master karyawan pajak (status PTKP, NPWP/NIK, kategori TER, tetap/tidak tetap/harian, flag DTP) | S | R3b |
| FR-TX-211 | Perhitungan **TER bulanan** menurut kategori A/B/C dengan tabel tarif dari `tax_rules` (diimpor dari Lampiran PMK 168/2023, **bukan tertanam di kode**) | S | R3b |
| FR-TX-212 | **Masa pajak terakhir (Desember/berhenti bekerja):** hitung setahun dengan Pasal 17 dikurangi PPh Jan–Nov, PTKP, biaya jabatan, iuran pensiun | S | R3b |
| FR-TX-213 | Pegawai tidak tetap/harian, bukan pegawai (DPP 50%), pesangon, pensiun/THT, tanpa NPWP (+20%), DTP | S | R3b |
| FR-TX-214 | Honor/jasa tenaga ahli (bukan pegawai) dapat dihitung di **hutang/pembelian jasa** tanpa modul payroll lengkap | M | R3a |
| FR-TX-215 | PPh 26: tarif 20% atau P3B bila ada SKD berlaku; BPNR | S | R3b |
| FR-TX-216 | Payroll penuh (gaji, BPJS, slip) **tidak** di R3; hanya perhitungan PPh 21 dari data gaji yang diinput/diimpor | — | R4 |

### 6.3 PPh final UMKM & marketplace
| ID | Kebutuhan | Prio | Rilis |
|---|---|---|---|
| FR-TX-220 | PPh final UMKM 0,5% atas omzet bruto bulanan; syarat kelayakan menurut bentuk usaha dan jangka waktu (PP 20/2026); pelacakan omzet kumulatif vs Rp4,8 M dengan peringatan | S | R3a |
| FR-TX-221 | Pengecualian: pekerjaan bebas dan penghasilan lain yang tidak termasuk final; penandaan per transaksi | S | R3a |
| FR-TX-222 | Pencatatan **PPh 22 marketplace** (0,5%) sebagai bukti pungut: invoice marketplace, nilai, status pengecualian Rp500 jt; sifat final/non-final dikonfigurasi **[TP]** | C | R3b |

## 7. Kurs pajak (KMK)

Pajak (PPN, PPnBM, bea, sebagian PPh) memakai **kurs Menteri Keuangan**, bukan kurs akuntansi (§9 PRD induk).

| Fakta riset | Status |
|---|---|
| Ditetapkan lewat **KMK mingguan**, berlaku **Rabu–Selasa** (contoh KMK 59/MK/EF.2/2026 untuk 9–15 Des 2026, ditetapkan Selasa 8 Des). Terbit 1–2 hari sebelum Rabu | [V] |
| Halaman resmi: `https://fiskal.kemenkeu.go.id/informasi-publik/kurs-pajak` (`?date=YYYY-MM-DD`); kolom: mata uang, nilai (IDR), perubahan; **25 mata uang**: USD AUD CAD DKK HKD MYR NZD NOK GBP SGD SEK CHF JPY MMK INR KWD PKR PHP SAR LKR THB BND EUR CNY KRW; **JPY per 100 yen**; angka berformat Indonesia (`18.407,00`) | [V] |
| Unduhan Excel: `https://fiskal.kemenkeu.go.id/informasi-publik/download-kurs-pajak-excel?date=YYYY-MM-DD` (xlsx valid; isi kolom belum diperiksa). PDF KMK URL-nya tidak dapat ditebak | [V / VERIFIKASI isi] |
| Tidak ada JSON/CSV/RSS. Ada "**Layanan API Nilai Kurs**" gratis (`fiskal.kemenkeu.go.id/layanan/layanan-api-nilai-kurs`) tanpa spesifikasi publik; kontak 134 / kemenkeu.prime@kemenkeu.go.id | [V / TP akses] |
| PPN valas: DPP dikonversi dengan **kurs Menkeu pada saat faktur pajak seharusnya dibuat** (PP 44/2022 Pasal 21, mengubah PP 1/2012); sumber media berbeda redaksi ("dibuat" vs "seharusnya dibuat") | [V / VERIFIKASI teks] |
| Kurs PPh 26, pelunasan, PPh 15, dan koreksi fiskal selisih kurs: teks resmi tidak ditemukan | [TP] |
| Mata uang di luar 25: dihitung via kurs spot harian terhadap USD × kurs USD KMK | [TP] |

| ID | Kebutuhan | Prio |
|---|---|---|
| FR-TX-300 | Tabel `tax_exchange_rates`: `currency`, `rate_idr`, `unit` (JPY=100), `valid_from`, `valid_to`, `kmk_number`, `fetched_at`, `source` (`kmk_excel`/`kmk_api`/`manual`). Terpisah dari kurs akuntansi | M |
| FR-TX-301 | Pengambilan otomatis **mingguan**: job Senin sore–Rabu pagi mencoba (1) Layanan API Nilai Kurs bila akses sudah ada, (2) unduh Excel `?date=` dan parse, (3) parse HTML; validasi (25 mata uang, nilai > 0, JPY per 100, selisih ekstrem vs minggu lalu → peringatan) | M |
| FR-TX-302 | Bila otomatis gagal: peringatan ke operator dan pengguna, **input manual dari PDF KMK**; **tidak** memakai kurs minggu lalu secara diam-diam | M |
| FR-TX-303 | Pencarian kurs pajak untuk tanggal acuan T: baris dengan `valid_from ≤ T ≤ valid_to`; faktur pajak memakai tanggal faktur seharusnya dibuat; dokumen **menyimpan kurs & nomor KMK** yang dipakai | M |
| FR-TX-304 | Dokumen valas menampilkan dua kurs berdampingan: **kurs akuntansi** (jurnal) dan **kurs pajak** (PPN/PPh); selisih tidak dijurnal, melainkan koreksi fiskal (§10) | M |
| FR-TX-305 | Mata uang di luar daftar KMK: input kurs pajak manual dengan alasan | M |

## 8. Pemetaan akun & jurnal pajak

Pemetaan (dapat diubah per perusahaan; template COA menyediakan akun bawaan):
| Peran | Sifat |
|---|---|
| PPN Keluaran | Kewajiban |
| PPN Masukan (dapat dikreditkan) | Aset |
| PPN Masukan tidak dapat dikreditkan | Ikut biaya/aset (bukan akun pajak) |
| Kompensasi/lebih bayar PPN | Aset |
| Hutang PPh 21 / 23 / 26 / 4(2) / 22 / 15 / final | Kewajiban per jenis |
| PPh dibayar di muka (22, 23 dipotong pihak lain, 25) | Aset |
| Beban PPh final UMKM | Beban |
| Hutang pajak penghasilan (PPh 29/badan) | Kewajiban |

Aturan jurnal: faktur jual → D piutang / K pendapatan, K PPN keluaran; faktur beli → D biaya/persediaan, D PPN masukan / K hutang; pembayaran jasa dengan PPh 23 → D hutang / K kas, K hutang PPh 23; setoran → D hutang pajak / K kas; semuanya dalam rupiah (valas dikonversi dengan kurs akuntansi untuk jurnal dan kurs pajak untuk angka pajak).

## 9. Berkas lapor & integrasi Coretax

| ID | Kebutuhan | Prio | Rilis |
|---|---|---|---|
| FR-TX-400 | **Ekspor faktur pajak keluaran** ke format templat Coretax (Excel dan XML) dari faktur terpilih per masa; templat berversi di `export_templates`; validasi sebelum ekspor (NPWP/NIK 16 digit, NITKU, kode transaksi, DPP, kelengkapan) | M | R3a |
| FR-TX-401 | **Ekspor bukti potong** (BPPU, BP21/26, BPNR sesuai templat DJP) dengan validasi (NITKU pemotong dan penerima, KOP, pembulatan) | M | R3a |
| FR-TX-402 | Impor balik hasil Coretax (NSFP, nomor bukti potong, status) dari berkas/Excel yang diunduh pengguna | S | R3a |
| FR-TX-403 | Ekspor lampiran SPT Masa PPN (A1/A2/B1/B2/B3/C) dan SPT Masa PPh sesuai templat DJP | S | R3b |
| FR-TX-404 | Pencatatan status lapor (nomor tanda terima, tanggal, NTPN) dan kode billing | M | R3a |
| FR-TX-405 | Templat ekspor diverifikasi terhadap **templat resmi terbaru** dari pajak.go.id tiap rilis; versi tercatat di berkas ekspor | M | R3a |
| FR-TX-410 | Sertifikat elektronik/kode otorisasi **tidak pernah disimpan** di SIAK; penandatanganan di Coretax oleh penandatangan terdaftar | M | R3a |
| FR-TX-420 | **PJAP mitra (opsional)**: penyambungan host-to-host lewat PJAP resmi (validasi NPWP, penyaluran faktur/bupot/SPT). Dikerjakan hanya bila ada kontrak dengan PJAP; antarmuka `TaxFilingProvider` sehingga SIAK tidak terikat satu PJAP | C | R4 |
| FR-TX-421 | Validasi status NPWP/NIK (aktif, PKP) lewat PJAP (bila ada) atau manual | C | R4 |

## 10. Penyusutan fiskal & rekonsiliasi fiskal

| ID | Kebutuhan | Prio | Rilis |
|---|---|---|---|
| FR-TX-500 | Kategori aset **fiskal** dengan masa manfaat dan tarif dari `tax_rules`, **diimpor dari PMK 72/2023** setelah diverifikasi (bukan dari PMK 96/2009 yang dicabut); bangunan hanya garis lurus | M | R3 (aset tetap) |
| FR-TX-501 | **Dua buku penyusutan** per aset: komersial dan fiskal; jadwal dan jurnal komersial saja yang masuk buku besar | M | R3 |
| FR-TX-502 | Laporan perbedaan penyusutan komersial vs fiskal per tahun (bahan koreksi fiskal dan lampiran penyusutan SPT Badan) | S | R3 |
| FR-TX-510 | **Koreksi fiskal** per akun: beda tetap/waktu, tahun, sumber (selisih kurs, penyusutan, biaya non-deductible, PPh final, dsb.) | C | R4 |
| FR-TX-511 | Data pendukung SPT Tahunan Badan: laba komersial → penghasilan kena pajak, angsuran PPh 25, kredit pajak; ekspor mengikuti panduan XML DJP versi terbaru | C | R4 |
| FR-TX-512 | e-Meterai pada dokumen penjualan (Rp10.000; batas nilai dokumen dan penyedia **[VERIFIKASI PMK 78/2024]**) lewat penyedia resmi | C | R4 |

## 11. Keputusan integrasi

| Opsi | Penjelasan | Rekomendasi |
|---|---|---|
| A. **Ekspor berkas, unggah manual** | SIAK membuat Excel/XML sesuai templat resmi; pengguna mengunggah dan menandatangani di Coretax | **R3a — dasar, dikerjakan dulu** |
| B. PJAP mitra | Menggandeng PJAP resmi (mis. dari daftar PJAP 2025 yang dilaporkan sekunder; **cocokkan nama PT, bukan brand**) lewat API mereka | R4, bila ada mitra dan model biaya |
| C. Menjadi PJAP | Syarat berat (saham WNI > 50%, infrastruktur & DRC di Indonesia, seleksi 5 tahap, SLA, masa tunjuk 6 tahun) | Tidak direncanakan |

Biaya per dokumen PJAP (contoh Rp1.000/dokumen pada satu vendor) diteruskan sebagai add-on; tidak masuk paket dasar.

## 12. Laporan pajak

| ID | Laporan | Prio |
|---|---|---|
| FR-TX-600 | Daftar faktur pajak keluaran & masukan per masa (status, NSFP, diunggah/belum) | M |
| FR-TX-601 | Rekap PPN per masa: keluaran, masukan kreditabel, kurang/lebih bayar, kompensasi | M |
| FR-TX-602 | Rekonsiliasi PPN: angka SPT vs buku besar vs faktur sumber (selisih per dokumen) | M |
| FR-TX-603 | Daftar bukti potong keluar/masuk per masa dan jenis; rekap setor vs hutang PPh | M |
| FR-TX-604 | Kredit pajak (PPh 22/23/25, PPN masukan) tersedia untuk SPT Tahunan | S |
| FR-TX-605 | Kalender & checklist pajak per masa (belum faktur, belum bupot, belum setor, belum lapor) | S |
| FR-TX-606 | Laporan kepatuhan data: lawan transaksi tanpa NPWP/NIK/NITKU, faktur tanpa NSFP, bupot tanpa KOP | M |

## 13. Model data (garis besar)

```
tax_rules(id, domain, key, value jsonb, valid_from, valid_to, source_ref, source_url, verification enum(verified, needs_review), approved_by)
tax_codes(id, company_id nullable, kind, vat_treatment, rate, base_multiplier, ppnbm_rate, transaction_code, creditable, account_id, kop_code, rule_id)
tax_exchange_rates(currency, rate_idr, unit, valid_from, valid_to, kmk_number, source, fetched_at)
company_tax_profile(company_id, npwp, pkp_status, pkp_since, entity_type, umkm_final, ...)
tax_sites(company_id, nitku, branch_id)               -- NITKU per cabang
party_tax(party_id, npwp_nik, is_pkp, residency, tin, skd_valid_until, skb_no, ...)
tax_lines(id, company_id, source_type, source_id, tax_code_id, dpp, dpp_other, tax_amount, rate_used, rule_version, tax_rate_idr_used, kmk_number)
tax_invoices(id, company_id, direction, transaction_code, status_code, nsfp, issue_date, counterparty, dpp, ppn, ppnbm, replaces_id, cancelled_at, filed_at)
withholding_slips(id, company_id, form_type, number, party_id, kop, dpp, rate, amount, date, status, replaces_id)
tax_returns(id, company_id, tax_type, period, version, status, receipt_no, filed_at, payload jsonb)
tax_payments(id, company_id, tax_type, period, billing_code, ntpn, paid_at, amount)
export_templates(id, form, version, source_url, mapping jsonb)
```
Semua tabel `company_id` + RLS; dokumen pajak terbit append-only; aturan dikelola platform (tanpa `company_id`), hanya baca bagi perusahaan.

## 14. Kebutuhan non-fungsional khusus pajak

- **NFR-TX-01** Perubahan aturan tidak boleh mengubah angka dokumen lama (salinan tarif/kode/versi di baris dokumen).
- **NFR-TX-02** Setiap berkas ekspor mencatat versi templat, waktu, pembuat, dan hash; dapat dibuat ulang identik.
- **NFR-TX-03** Test spesifikasi dengan **kasus hitung manual yang disetujui konsultan pajak** untuk: PPN 12% × 11/12, PPN valas, faktur pengganti/batal/retur, kredit masukan lintas masa, PPh 21 Desember, PPh 23 tanpa NPWP, PPh final UMKM, penyusutan fiskal.
- **NFR-TX-04** Data sensitif (NPWP/NIK) terenkripsi pada penyimpanan dan dimasker di UI/log; retensi mengikuti 10 tahun dan UU PDP.
- **NFR-TX-05** Tindakan pajak (terbit, batal, pembetulan, tandai lapor, ubah tarif manual) masuk log aktivitas dengan alasan.
- **NFR-TX-06** Peringatan jelas di UI: "SIAK bukan konsultan pajak; periksa sebelum lapor" dan label aturan `needs_review`.
- **NFR-TX-07** Pengambilan kurs KMK: batas waktu, retry, tidak memblokir transaksi.

## 15. Fase

| Fase | Isi | Kriteria selesai |
|---|---|---|
| **P0 (R2)** | Profil pajak, kode pajak, `tax_rules`, PPN di faktur jual/beli, PPh dasar di pembayaran, jurnal pajak, kurs KMK + pencarian | PPN & PPh terhitung benar pada kasus uji; jurnal seimbang; kurs KMK minggu berjalan terisi |
| **P1 (R3a)** | Dokumen faktur pajak (NSFP dicatat, pengganti/batal/retur), bukti potong, rekap SPT Masa PPN & PPh, ekspor Excel/XML Coretax, status lapor, kalender, laporan rekonsiliasi | Satu masa pajak (PPN + PPh 23/4(2)) dapat diekspor dan diunggah ke Coretax tanpa mengetik ulang; rekap = buku besar |
| **P2 (R3b)** | PPh 21 (TER, Desember, DTP), PPh 26, impor/ekspor/PMSE, pembetulan skema replace, lampiran SPT lengkap | Satu masa PPh 21 karyawan uji sesuai hitung manual |
| **P3 (R4)** | Penyusutan fiskal + rekonsiliasi fiskal, data SPT Tahunan, e-Meterai, PJAP mitra | Sesuai prioritas |

## 16. Daftar verifikasi wajib sebelum rilis

Harus dikonfirmasi ke teks resmi atau konsultan pajak **sebelum** aturan diberi status `verified`:
1. Teks PMK 131/2024, PMK 11/2025 (daftar nilai lain & besaran tertentu), PMK 81/2024 jo. PMK 1/2026 (Pasal 62, 288, 375–376), PER-11/PJ/2025, PER-12/PJ/2026.
2. Batas setor & lapor SPT Masa PPN; batas lapor pengukuhan PKP (akhir tahun buku vs akhir bulan berikutnya); saat pembuatan faktur; faktur digunggung.
3. Pasal 9(8) UU PPN (pajak masukan tidak dapat dikreditkan).
4. Kurs faktur pajak: "dibuat" vs "seharusnya dibuat" (PP 44/2022 Pasal 21); kurs PPh 26/lain; isi Excel KMK; akses Layanan API Nilai Kurs.
5. Tabel TER (Lampiran PMK 168/2023) dan pengelompokan kategori; ambang pegawai harian; Pasal 17; pesangon.
6. Tarif PPh 4(2) (konstruksi PP 9/2022 dan lainnya), PPh 22 (impor), PPh 15, PPh 26/P3B.
7. PP 20/2026 ketentuan peralihan per bentuk usaha; sifat PPh 22 marketplace (PMK 37/2025).
8. PMK 72/2023 tarif/kelompok penyusutan; PMK 78/2024 e-Meterai.
9. Templat XML/Excel Coretax terbaru (versi, field), NITKU, daftar KOP.
10. Daftar PJAP resmi 2026 dan model kerja sama; PER-5/PJ/2025 soal pembatasan istilah PJAP.

## 17. Pertanyaan terbuka

| # | Pertanyaan | Usulan |
|---|---|---|
| TQ1 | Siapa yang menyetujui aturan `needs_review` → `verified` (konsultan pajak mitra, operator internal)? | Konsultan pajak mitra + operator |
| TQ2 | PPh 21 masuk R3b sebagai perhitungan atau menunggu modul payroll? | Perhitungan dulu, payroll R4 |
| TQ3 | Perlu PJAP mitra di tahun pertama, atau cukup ekspor? | Cukup ekspor |
| TQ4 | Akses "Layanan API Nilai Kurs" DJP: ajukan sekarang? | Ya, paralel dengan R2 |
| TQ5 | Segmen awal: PKP penuh atau juga UMKM final 0,5% sejak R2? | Keduanya; final UMKM di R3a |
| TQ6 | Perlu PPnBM (barang mewah) di R2? | Tidak; R3b |

## Lampiran — Sumber riset (dibaca 2026-12-14)

- DJP: pajak.go.id (PMK 131/2024, Coretaxpedia, template XML & converter, bea meterai, PP 20/2026 `…/node/119950`, FAQ PP 20/2026, PER-12/PJ/2026, PMK 168/2023, PTKP), fiskal.kemenkeu.go.id (Kurs Pajak, Layanan API Nilai Kurs), jdih.kemenkeu.go.id (PMK 81/2024, 131/2024, 11/2025, 78/2024, PER-12/PJ/2026).
- Pendukung: news.ddtc.co.id / perpajakan.ddtc.co.id (PER-11/PJ/2025, nota retur, faktur pengganti, PJAP, e-Bupot, kurs, PKP), ortax.org, pajakku.com, online-pajak.com, sipajak.com, accurate.id/ekonomi-keuangan/xml-coretax/.
- Banyak teks PDF peraturan tidak terbaca saat riset; semua butir bertanda [I], [TP], [VERIFIKASI] belum dikonfirmasi ke teks resmi.
