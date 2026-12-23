# Roadmap SIAK Accounting

| | |
|---|---|
| Versi | 0.1 (draf) |
| Dibuat | 2026-12-14 |
| Acuan | [PRD-SIAK-Accounting.md](PRD-SIAK-Accounting.md) v0.4, [PRD-SIAK-Pajak.md](PRD-SIAK-Pajak.md) v0.1 |
| Mulai | Senin **2026-12-21** (Minggu 1) |

> **Asumsi (ubah bila salah):** 2 pengembang penuh waktu dibantu AI, satu orang menjadi pemilik produk. Estimasi **±30%**; semua tanggal bergeser bila tim berbeda. Libur akhir tahun sudah diberi cadangan di R0. Konsultan pajak tersedia paruh waktu mulai R2.
> Centang `[x]` saat selesai. Perbarui dokumen ini di akhir tiap sesi kerja.

---

## 1. Ringkasan jadwal

| Rilis | Isi | Minggu | Tanggal | Hasil yang bisa didemokan |
|---|---|---|---|---|
| **R0 Fondasi** | Repo, auth (SSO Eraya + akun sendiri), perusahaan, pengguna, peran, audit, RLS | W1–4 | 21 Des 2026 – 17 Jan 2027 | Login dua jalur, dua perusahaan terisolasi |
| **R1 Buku besar** | COA, periode, jurnal, buku besar, laporan inti, kas/bank, impor, langganan dasar | W5–10 | 18 Jan – 28 Feb | Pembukuan manual lengkap, neraca saldo seimbang |
| **R2 Siklus transaksi** | Jual, beli, stok, uang muka, retur, multi-mata uang + kurs, cabang/gudang, pajak dasar | W11–20 | 1 Mar – 9 Mei | Faktur → jurnal otomatis → laporan; PPN/PPh terhitung |
| **R3a Pajak pelaporan** | Faktur pajak, bukti potong, rekap SPT Masa, ekspor Coretax | W21–28 | 10 Mei – 4 Jul | Satu masa pajak diunggah ke Coretax tanpa ketik ulang |
| **R3b Pajak lanjut + aset** | PPh 21, PPh 26, impor/ekspor, aset tetap + penyusutan fiskal, revaluasi valas, anggaran | W29–37 | 5 Jul – 29 Agu | Fitur setara Accurate dasar |
| **Beta tertutup** | Pelanggan percobaan, perbaikan | W33–40 (tumpang tindih) | 9 Agu – 3 Okt | 5–10 perusahaan nyata |
| **R4 Ekstensi** | API publik, mobile, PJAP, fiskal tahunan, payroll/POS/manufaktur | setelah W36 | Q4 2027 → | Sesuai prioritas |

**Titik keputusan (gerbang):** akhir R1 (layak dijual sebagai pembukuan?), akhir R2 (layak beta?), akhir R3a (layak berbayar untuk PKP?).

**Tujuan minimal produk (ditetapkan pemilik produk 2026-12-14):** (1) onboarding: identitas bisnis, COA, akun bank, periode/tutup tahun; (2) jurnal manual; (3) Sales: faktur + lacak, penawaran + lacak, pembayaran manual (dengan/tanpa faktur), pengaturan sales; (4) Purchase: tagihan, biaya, PO + lacak, pembayaran, pengaturan purchase. Seluruhnya sudah tercakup di W3, R1, W13–16.

## 2. Jalur paralel (tidak menunggu kode)

Dikerjakan pemilik produk mulai minggu 1; semuanya memblokir rilis tertentu bila terlambat.

| # | Pekerjaan | Mulai | Harus selesai | Memblokir |
|---|---|---|---|---|
| P1 | ✅ **Dev selesai 2026-12-14:** klien OIDC "SIAK Accounting" terdaftar di sso_eraya lokal (client_id `c_58ebf295960bee2c3308504b`, redirect `http://localhost:5203/auth/eraya/callback`); secret di `.env` repo (git-ignored). **Sisa:** daftarkan klien produksi di SSO produksi dengan redirect `https://accounting.erayadigital.co.id/auth/eraya/callback` | W1 | W3 (produksi) | R0 |
| P2 | **Sementara pakai paket gratis freecurrencyapi** (keputusan pemilik produk). Paket gratis dilarang untuk komersial: **pindah ke berbayar (currencyapi.com Small, US$12,99/bln) paling lambat sebelum menagih pelanggan** (akhir beta, W40); konfirmasi tertulis hak cache/tampil ulang ke support@currencyapi.com | W1 | W40 | Peluncuran berbayar |
| P3 | Ajukan akses **Layanan API Nilai Kurs DJP** (telp 134 / kemenkeu.prime@kemenkeu.go.id) — **ditunda, menyusul** | menyusul | — | R2 (kurs pajak; fallback Excel) |
| P4 | ✅ Konsultan pajak mitra **sudah ada** (kenalan pemilik produk). Atur jadwal peninjauan aturan `needs_review` → `verified` (PRD Pajak §16) | W4 | W10 | R2, R3a |
| P5 | Verifikasi 10 butir daftar wajib PRD Pajak §16 ke teks resmi (PMK 131/2024, 11/2025, 81/2024, PER-11/12, tabel TER, dst.) | W8 | W18 (R2), W26 (R3a) | R2 pajak dasar, R3a |
| P6 | Unduh dan simpan **templat Excel/XML Coretax terbaru** + converter DJP; catat versi | W15 | W20 | R3a |
| P7 | Putuskan penyedia pembayaran langganan (QRIS/VA) dan buka akun. **Status 2026-12-14: belum dipilih** — kode siap dengan antarmuka `Provider` + mode sandbox; rekomendasi Midtrans (QRIS/VA, sandbox tanpa approval), alternatif Xendit. Perlu: akun, kredensial sandbox, lalu implementasi `Provider` nyata + webhook | W4 | sebelum menagih pelanggan | R1 (langganan) |
| P8 | Domain **diputuskan: `accounting.erayadigital.co.id`**. Sisa: nama merek, kebijakan privasi/ToS (UU PDP) | W1 | W8 | Beta |
| P9 | Rencana PJAP mitra (opsional): daftar PJAP resmi 2026, model biaya | W30 | W36 | R4 |
| P10 | Siapkan 5–10 calon pengguna beta (UKM dagang/jasa, 1–2 konsultan) | W24 | W32 | Beta |

## 3. R0 — Fondasi (W1–4, 21 Des – 17 Jan)

Tujuan: kerangka yang bisa login dan memisahkan data tiap perusahaan.

**W1 — Kerangka**
- [x] Struktur repo `source/{backend,web,deploy}` + `docs/`, `AGENTS.md` aturan proyek
- [x] Backend Go: `chi`, `pgx/v5`, `goose`, `slog`, config `.env.example` (`sqlc` ditunda ke W2, saat ada query pertama)
- [x] Docker compose dev (PostgreSQL 16, Redis), peran DB `siak_app` non-pemilik (agar RLS efektif)
- [x] Web SvelteKit SPA + Tailwind v4 + template Dreams Core, i18n id/en, TanStack Query
- [x] CI: build, test, lint, `go vet`, `svelte-check`

**W2 — Identitas**
- [x] Skema: akun, identitas `(issuer, sub)`, organisasi, perusahaan, keanggotaan (tabel peran/matriks hak akses menyusul di W3)
- [x] Masuk dengan Eraya (OIDC + PKCE), penautan via email terverifikasi — teruji end-to-end di browser (login + logout SSO) dan test penautan hijau
- [x] Akun SIAK sendiri: daftar, verifikasi email, lupa/ganti password, MFA TOTP + kode pemulihan
- [x] Sesi: token pendek + refresh cookie httpOnly, logout memanggil `/oauth/logout`

**W3 — Multi-perusahaan & akses**
- [x] RLS per `company_id` + test isolasi lintas perusahaan
- [x] Buat perusahaan (NPWP, tahun buku, status PKP), pindah perusahaan (UI ubah data perusahaan menyusul; API `PATCH /api/company` sudah ada)
- [x] **Alur onboarding berurutan** (kerangka + status; langkah COA/bank/periode aktif di W4/R1): identitas bisnis → COA (templat) → akun bank → tahun buku/periode; status kemajuan tersimpan, bisa dilanjutkan (langkah COA/bank diisi saat R1 W5–8 selesai)
- [x] Undang pengguna, matriks hak akses modul × aksi
- [x] Log aktivitas append-only (di transaksi yang sama)

**W4 — Layout + COA + jurnal manual (DIPERCEPAT 2026-12-14 atas permintaan pemilik produk) — selesai 2026-12-14**
- [x] Layout aplikasi: sidebar (menu per izin `view`), header (pemilih perusahaan + menu pengguna), dasbor, halaman profil/penautan login (`/account/profile`; tautkan/lepas Eraya, lepas password, cara masuk terakhir tidak bisa dilepas). Tautan Eraya belum dicoba end-to-end di browser (butuh SSO lokal di :5202 + redirect :5203); logikanya dicakup test.
- [x] Bagan akun bertingkat + templat COA UKM (jasa, dagang), nonaktifkan, aturan hapus; langkah onboarding COA aktif
- [x] Jurnal umum manual: draf → posting, nomor otomatis `JU/<tahun>/<urut>` (prefix tersimpan di `doc_sequences`, UI pengaturan prefix belum ada), validasi seimbang, posted immutable (service + RLS)
- [x] Periode bulanan + tahun buku (dasar); langkah onboarding periode aktif (periode tahun berjalan dibuat saat perusahaan dibuat; tahun lain lewat `/settings/periods`)

*Keputusan W4:* uang di Go = `Money` (int64 sen, JSON string desimal, tanpa dependensi decimal); `journals` posted dikunci di DB lewat policy RLS (INSERT hanya draf, UPDATE/DELETE hanya baris draf; baris jurnal hanya berubah selama induk draf); nomor diberikan saat posting (tanpa lubang nomor draf); akun induk harus grup sekelas; kelas/kode akun terkunci setelah ada jurnal; kode error domain `JOURNAL_UNBALANCED`, `JOURNAL_MIN_LINES`, `PERIOD_CLOSED`, `PERIOD_NOT_FOUND`, `ACCOUNT_INVALID`, `JOURNAL_POSTED`, `ACCOUNT_IN_USE`, `COA_NOT_EMPTY` (HTTP 422, kunci i18n `err.<KODE>`). Izin efektif: `GET /api/me/permissions`.
*Langkah berikutnya (W5):* tutup buku/buka kembali (kolom `accounting_periods.status` sudah ada), jurnal balik, templat jurnal, posting massal, saldo awal; UI pengaturan prefix nomor; langkah onboarding `bank` menyusul bersama kas/bank (W7–8).

**Gerbang R0:** dua perusahaan terisolasi (test hijau); login Eraya dan akun sendiri; undang pengguna. *(Staging hidup dipindah ke W6.)*

## 4. R1 — Buku besar (W5–10, 18 Jan – 28 Feb)

Titik awal kode: inti akuntansi yang sudah teruji (PRD induk Lampiran A) — **ganti `tenant_id` → `company_id`, buang semua rujukan di luar akuntansi**.

**W5 — Periode & jurnal lanjutan** (dasar COA/jurnal sudah di W4) — selesai 2026-12-14
- [x] Tutup buku, buka kembali (izin + log)
- [x] Jurnal balik, templat jurnal, posting massal (Des 2026: ikon lihat/posting per baris, klik baris untuk memilih, pilih semua draf sesuai filter)
- [x] Posted immutable diperkuat (RLS restriktif + service; tutup/posting saling mengunci lewat `FOR UPDATE`/`FOR SHARE` pada baris periode)
- [x] Saldo awal (jurnal `opening`), validasi periode tertutup di semua jalur (posting, ubah tanggal, massal, balik); prefix nomor jurnal dapat diatur

*Keputusan W5:* izin tutup **dan** buka kembali = `settings.approve` (owner/admin/akuntan; staf/pembaca tidak), alasan wajib untuk buka kembali, keduanya di `activity_log` (`period.close`/`period.reopen`); tutup hanya bila periode sebelumnya (menurut tanggal, lintas tahun buku) sudah tertutup dan tak ada draf bertanggal di periode itu (`PERIOD_ORDER`, `PERIOD_HAS_DRAFTS`); buka kembali hanya periode tertutup terakhir. `journals.kind` = `general|opening|reversal`; jurnal balik = draf baru (sisi tertukar, memo `Pembalik <nomor>`), `reverses_id` unik parsial (`JOURNAL_ALREADY_REVERSED`), periode dicek saat posting, izin `journal.create`. Saldo awal: satu per tahun buku (indeks unik `fiscal_year`), bertanggal di periode pertama (`OPENING_PERIOD_INVALID`), hanya akun aset/kewajiban/ekuitas, diubah lewat `PUT /api/opening` (bukan `PUT /api/journals/{id}`), akun ekuitas penyeimbang dipilih pengguna di UI (server hanya menolak yang tak seimbang saat posting). Posting massal ≤100 id, tiap jurnal transaksi sendiri, hasil per jurnal `{id, number|error}`. Templat: `journal_templates` + `journal_template_lines` (sisi + nominal opsional); "simpan sebagai templat" memakai endpoint buat yang sama. Prefix: `PUT /api/settings/journal-prefix` (izin `settings.edit`) mengubah baris `doc_sequences` jurnal; nomor lama tetap. Kode error baru: `PERIOD_ORDER`, `PERIOD_HAS_DRAFTS`, `JOURNAL_ALREADY_REVERSED`, `JOURNAL_NOT_POSTED`, `OPENING_PERIOD_INVALID`.
*Langkah berikutnya:* W7–8 (`PROMPT-SESI-W7.md`): laporan (buku besar, neraca saldo, laba rugi, neraca) dan kas/bank; langkah onboarding `bank` bersama kas/bank.

**W6 — Operasional (tertunda dari W4) — selesai 2026-12-14**
- [x] Panel operator minimal (`/operator`: perusahaan, anggota, jumlah jurnal, aktivitas terakhir, tangguhkan/aktifkan; audit operator append-only)
- [x] Deploy staging (artefak + panduan di `source/deploy/staging/`, diuji `docker compose up` lokal; **belum dideploy ke host sungguhan**), backup harian (sidecar + `scripts/backup.ps1`), uji pulih (`scripts/restore-test.ps1`), `/healthz` + `/readyz`
- [x] Cadangan libur akhir tahun + perbaikan (loop refresh `/account/profile`, pesan sisa di form jurnal)

*Keputusan W6:* operator = baris di `platform_operators` (direktori, tanpa RLS), **hanya diberi/dicabut lewat SQL pemilik** (`siak_app` tak punya INSERT/UPDATE/DELETE di tabel itu), diperiksa ke DB tiap request. Panel hanya menampilkan metadata + hitungan (jurnal dihitung lewat `db.WithCompany` per perusahaan, maks 500 perusahaan; RLS tidak dilonggarkan). Penangguhan = `companies.suspended_at`, ditolak di `company.Service.Do` dengan `COMPANY_SUSPENDED` (HTTP 403); alasan wajib saat menangguhkan; tercatat di `operator_audit`. `/readyz` (DB + Redis + versi migration; `siak_app` diberi SELECT pada `goose_db_version`) tidak membocorkan detail dan tidak diteruskan proxy publik. Backup = `pg_dump -Fc` 24 jam, retensi 14 hari; RPO 24 jam selama belum ada WAL archiving. `GET /api/me/permissions` kini membawa `operator` (hanya untuk UI).
*Ditambahkan setelahnya:* arsip WAL + base backup harian (PITR), unggah backup ke luar host (`BACKUP_UPLOAD_CMD`, diuji ke remote lokal), monitor `/readyz` + webhook, peringatan webhook bila migration gagal.

**Sisa W6 — latihan PITR (selesai 2026-12-14):** `scripts/pitr-test.ps1` menjalankan latihan end-to-end di container terpisah (port 5499, tidak menyentuh `siak-postgres-1`): data → base backup → perubahan → `recovery_target_time` → `DROP SCHEMA ... CASCADE` → pulih dari base backup + `/wal` → verifikasi. Hasil: 1.000 + 500 jurnal pulih, 500 jurnal sesudah target tidak ikut, RLS utuh (tanpa konteks 0 baris, per perusahaan benar), **RTO terukur 2 detik** untuk DB uji ±2 ribu baris. Prosedur manual + catatan RPO/RTO: `source/deploy/staging/PITR.md`. Tambahan `source/backend/cmd/migrate` (migration tanpa API, dipakai skrip PITR dan pemulihan).

*Sisa W6 (butuh keputusan/akses pemilik, belum dikerjakan):* deploy ke host staging nyata + klien OIDC produksi (P1), unggah base backup + WAL ke penyedia luar host dan uji pulih dari sana, `ALERT_WEBHOOK_URL` ke kanal nyata. RPO masih 24 jam selama WAL belum keluar host.

**W7–8 — Laporan & kas/bank**
- [x] Buku besar (keyset), jurnal umum, neraca saldo (2026-12-14)
- [x] Laba rugi (2026-12-14)
- [x] Neraca (2026-12-14)
- [x] Arus kas (2026-12-14)
- [x] Kas/bank: penerimaan, pengeluaran, transfer (2026-12-14)
; saldo
- [x] Rekonsiliasi bank manual (2026-12-14)
- [x] Ekspor laporan: CSV + cetak/PDF lewat browser (2026-12-14)
- [x] Dasbor: kas, laba bulan ini (2026-12-14)

*Keputusan W7 (laporan dasar):* tiga laporan hanya membaca jurnal **posted** (`GET /api/reports/journal`, `/api/reports/trial-balance`, `/api/reports/ledger`), izin modul `reports` aksi `view` (sudah ada di semua peran: owner/admin/accountant/staff/viewer). Saldo tidak disimpan: neraca saldo menghitung saldo awal (sebelum `from`), mutasi, saldo akhir per akun non-grup; baris tanpa saldo/mutasi tidak ditampilkan. Angka saldo dikirim bertanda: **debit positif, kredit negatif** (UI memberi catatan). Buku besar memakai keyset `(tanggal, jurnal, baris)` 100 baris/halaman; saldo berjalan dihitung di dalam CTE agar filter keyset tidak mengulang dari nol. Jurnal umum menampilkan 50 jurnal/halaman berurutan naik beserta baris akunnya. Uji: `TestW7Reports` (neraca saldo seimbang, saldo awal benar, draf tidak ikut, RLS dua tenant, paginasi, izin `reports.view`). *Laba rugi (W7):* `GET /api/reports/income?from=&to=` menghitung pendapatan, HPP, beban, pendapatan lain, beban lain (hanya akun nominal non-grup, hanya jurnal posted pada rentang), lalu laba kotor = pendapatan − HPP dan laba bersih = laba kotor − beban + pendapatan lain − beban lain. Nominal baris selalu positif menurut sifat akun (pendapatan dari sisi kredit, beban dari sisi debit). Halaman `/reports/income`. Default tanggal semua laporan: **awal tahun buku perusahaan aktif** (bulan mulai dari `fiscal_year_start_month`) s/d hari ini menurut **tanggal lokal**, bukan UTC (sebelumnya `toISOString` bisa memberi tanggal kemarin). *Neraca (W7):* `GET /api/reports/balance-sheet?as_of=` menghitung saldo kumulatif aset, kewajiban, ekuitas sampai satu tanggal dari jurnal posted. Laba berjalan (akun nominal yang belum ditutup, sejak awal) masuk ke ekuitas sehingga aset = kewajiban + ekuitas; field `balanced` melaporkan hasilnya. Halaman `/reports/balance-sheet`. *Kas/bank (W7):* `GET /api/banking/accounts` (akun kas/bank aktif + saldo posted), `POST /api/banking/receipt`, `/payment`, `/transfer` — tiap transaksi membuat jurnal dan langsung posting dalam satu transaksi (nomor, periode tertutup, saldo). Izin modul `banking` (peran bawaan sudah punya; staf view/create/edit). Akun lawan penerimaan/pengeluaran tidak boleh akun kas/bank (pakai transfer); transfer hanya antar akun kas/bank berbeda. Halaman `/banking`; langkah onboarding `bank` aktif. Belum: rekonsiliasi, ekspor, dasbor.

*Arus kas (W7):* `GET /api/reports/cash-flow?from=&to=` memakai metode langsung dari akun `is_cash_bank`: akun lawan tiap jurnal kas menentukan arah (kredit akun lawan = kas masuk) dan kelompok (pendapatan/beban → operasi, aset non-kas → investasi, kewajiban/ekuitas → pendanaan). Kas awal = saldo kas sebelum `from`; kas akhir = kas awal + perubahan bersih. Transfer antar kas/bank tidak muncul (tidak punya akun lawan). Halaman `/reports/cash-flow`. *Rekonsiliasi bank:* tabel `bank_statements` + `bank_recon_marks` (RLS); `GET /api/banking/reconcile?account_id=&as_of=` (saldo buku, pernyataan terakhir, selisih, 200 baris terakhir dengan tanda), `POST /api/banking/reconcile` (simpan/ganti pernyataan + tanda), `GET /api/banking/statements?account_id=` (riwayat). Halaman `/banking/reconcile`. *Ekspor:* CSV diunduh dari browser (`;` + BOM agar Excel locale Indonesia benar) dan cetak halaman ke PDF lewat dialog browser — tanpa pustaka PDF baru (keputusan: dependensi seminimal mungkin). Tombol ada di keenam laporan. *Dasbor:* beranda menampilkan kartu Total kas & bank dan Laba bulan ini (dari laporan laba rugi bulan berjalan). *Onboarding bank:* langkah `bank` aktif, tombol mengarah ke `/banking`, dan tuntas otomatis saat perusahaan punya akun kas/bank aktif (dicek saat daftar akun kas/bank dibuka) atau saat transaksi kas/bank pertama diposting. Laporan W7–8 selesai.

**W9 — Impor & langganan — selesai 2026-12-14**
- [x] Impor Excel/CSV: COA, saldo awal, pelanggan/pemasok (master saja) — CSV saja (2026-12-14)
- [x] Paket langganan dinamis, uji coba 30 hari, faktur langganan; pembayaran online **belum ke penyedia nyata** (P7): antarmuka `Provider` + mode sandbox
- [x] Panel operator: paket, tenant + langganan, audit

*Keputusan W9 (impor & langganan):*
- **Impor CSV saja, tanpa pustaka baru.** `encoding/csv` cukup untuk COA, saldo awal, pelanggan, pemasok; xlsx ditunda sampai ada permintaan nyata (pustaka Excel Go menambah dependensi + risiko parsing). Pemisah terdeteksi (`;` atau `,`), BOM dibuang, jumlah desimal uang mengikuti aturan Indonesia (titik ribuan, koma desimal).
- **Alur dua langkah tanpa menyimpan berkas:** `POST /api/import/preview` memvalidasi per baris tanpa menulis, `POST /api/import/commit` memvalidasi ulang lalu menulis **seluruh berkas dalam satu transaksi**. Satu baris gagal = tidak ada yang ditulis; commit mengembalikan 422 `IMPORT_INVALID_ROWS` beserta nomor baris + kode galat. Batas: 512 KB, 500 baris (pesan galat per baris; kode `IMPORT_*`).
- Impor **memakai service yang sama dengan input manual**: `createAccountTx` (aturan induk/kelas/kas-bank + langkah onboarding + log per akun), `saveOpeningTx` (satu jurnal pembuka per tahun buku, periode pertama), `insertPartnerTx`. Tidak ada jalur tulis terpisah yang melewati aturan.
- Saldo awal impor tersimpan sebagai **draf** (bukan langsung posting): validasi seimbang dilakukan di pratinjau, posting tetap lewat izin `journal.approve`. Templat unduh: header + contoh, diunduh sebagai JSON lalu dibuat Blob di browser (agar token tetap di header).
- **Master mitra** baru: tabel `partners` (`kind` customer/supplier, kode unik per jenis per perusahaan, RLS). Modul izin mengikuti jenis: pelanggan `sales`, pemasok `purchase`.
- **Langganan tingkat organisasi** (bukan perusahaan): `plans`, `subscriptions`, `subscription_invoices` (tabel direktori tanpa RLS, dijaga service). Uji coba 30 hari otomatis saat organisasi dibuat; status `trial|active|past_due|canceled`, status `past_due` dihitung saat dibaca (tidak menulis ulang baris). Batas `max_companies`/`max_users` (0 = tanpa batas) ditegakkan di `company.Create` dan `company.Invite` (`PLAN_LIMIT`, `PLAN_EXPIRED`, HTTP 422). Organisasi lama tanpa langganan tidak dibatasi sampai mendapat langganan.
- **Faktur langganan**: `INV/<tahun>/<urut>` (sequence global), jumlah = harga paket × bulan, jatuh tempo 7 hari. Paket baru aktif **hanya setelah faktur lunas**; pembayaran hanya bisa dilakukan owner/admin organisasi.
- **Penyedia pembayaran (P7) belum dipilih.** Kode memakai antarmuka `billing.Provider` dengan satu implementasi `sandbox` yang tidak memanggil jaringan (kode VA contoh `8808…`, berlaku 24 jam). `POST /invoices/{id}/simulate-paid` hanya ada di mode sandbox (`SANDBOX_ONLY`), jadi pembayaran nyata tidak bisa dipalsukan. Rekomendasi untuk P7: **Midtrans Core API** (QRIS + VA semua bank besar, mode sandbox tanpa approval, dokumentasi jelas); alternatif Xendit. Integrasi nyata = implementasi `Provider` baru + kredensial di env, tanpa mengubah service. **Belum diuji ke penyedia nyata.**
- **Panel operator** diperluas: daftar tenant + langganan + pemakaian, CRUD paket (baris tidak dihapus, hanya dinonaktifkan; kunci unik), audit operator (termasuk `plan.create`/`plan.update`). Semua tulisan paket mencatat `operator_audit` dalam tx yang sama.
- Uji: `TestImportParsers` + `TestW9Imports` (RLS dua perusahaan, izin, transaksi utuh saat satu baris gagal, saldo awal tidak berubah saat impor gagal), `TestBillingRules` + `TestW9Billing` (uji coba 30 hari, isolasi faktur antar organisasi, izin akuntan, batas paket, operator). Uji HTTP nyata pada port uji 8093 (login, pratinjau, commit, duplikat 422, saldo awal tidak seimbang) lulus; **alur di browser belum dicoba** (halaman baru belum dibuka di browser).
- Pajak faktur langganan (PPN) belum dihitung: di luar lingkup sesi ini.

**W10 — Pengerasan — backend + layar web selesai 2026-12-14; persetujuan akuntan belum**
- [x] Spesifikasi hitung manual: `docs/SPEK-HITUNG-MANUAL.md` ditulis dan angkanya diuji otomatis; **disetujui konsultan pajak 2026-12-14**
- [x] Uji skala 1 juta jurnal / 2 juta baris, `EXPLAIN ANALYZE` sebagai `siak_app` (`docs/UJI-SKALA.md`); neraca saldo 6,8 → 3,0 dtk; laporan agregat masih linear
- [x] Draf jurnal penutup tahun (backend + tombol di `/settings/periods`)
- [x] NPWP opsional: `tax_enabled` pada perusahaan (gerbang modul pajak W11+)
- [x] Ekuitas & pemegang saham (FR-EQ-01/02/05/06/07) backend: master, setoran/prive/dividen/pinjaman pemilik, akun bawaan, sub-ledger; layar `/equity`
- [x] COA grup + pemetaan + laporan gabungan (FR-CO-09…11) backend, diuji 3 perusahaan ber-COA berbeda; layar `/group`, tanpa eliminasi antar perusahaan
- [~] Dokumentasi pengguna dasar (`docs/PANDUAN-PENGGUNA.md`, tanpa tangkapan layar); perbaikan bug: tidak ada bug baru ditemukan, belum ada pengujian browser

*Keputusan W10:*
- **Jurnal penutup** = `journals.kind='closing'` + `fiscal_year`, satu per tahun buku (indeks unik), dibuat sebagai draf dari saldo nominal posted di rentang tahun buku (akun nominal non-grup; jurnal penutup dan pembaliknya dikecualikan dari penghitungan). Posting memakai jalur biasa, ditambah pemeriksaan "segar": draf harus menutup persis saldo nominal saat ini, kalau tidak `CLOSING_STALE`. Laba rugi mengecualikan jurnal penutup (dan pembaliknya); neraca/neraca saldo memakainya (saldo nominal tahun lalu nol, laba pindah ke ekuitas). Prive/dividen tidak ikut ditutup ke laba ditahan (tetap akun ekuitas sendiri). Akun laba ditahan bawaan = kode `3103`.
- **Ekuitas**: izin lewat modul `journal` (tidak menambah modul RBAC). Tiap transaksi = satu jurnal posted lewat `postDraft` + baris `equity_entries`; entri yang jurnalnya dibalik keluar dari sub-ledger. Akun 3105 (Dividen) dan 2106 (Utang kepada Pemilik) dibuat otomatis di perusahaan lama.
- **Grup**: `group_accounts`/`group_account_map` tabel direktori (tanpa RLS), dijaga di paket `internal/group`: pemanggil harus owner/admin organisasi **dan** anggota tiap perusahaan dengan izin (`coa.view`, `settings.edit`, `reports.view`); data buku dibaca per perusahaan lewat `db.WithCompany`. Akun belum dipetakan tetap dihitung (baris "Belum dipetakan" per kelas) supaya total tidak hilang. Eliminasi transaksi antar perusahaan belum ada.
- **NPWP**: sudah opsional sejak W1; W10 hanya menambah `tax_enabled`.
- Layar W10 dicoba di browser (2 perusahaan, pemetaan satu akun, setoran modal, jurnal penutup dibuat dan diposting). Jebakan: data kueri TanStack yang baru dibaca di dalam baris tabel (bukan saat komponen dipasang) tidak ikut diperbarui; baca lewat `$derived` di tingkat atas (lihat `routes/group`).
- Uji: `TestClosingLinesPure`, `TestW10ClosingEquity`, `TestConsolidated`; seluruh `go test ./...` hijau dengan DB uji.

**Gerbang R1:** semua test invarian lulus; laporan gabungan 3 perusahaan ber-COA berbeda benar; neraca saldo seimbang pada data uji; 3 akuntan/UKM mencoba pembukuan manual satu bulan di staging.

## 5. R2 — Siklus transaksi + pajak dasar (W11–20, 1 Mar – 9 Mei)

**W11–12 — Master & pajak fondasi — selesai 2026-12-14 (kecuali cabang/gudang)**
- [x] Pelanggan/pemasok (layar baru `/master/partners`), barang/jasa, satuan, kategori (`/master/items`); NPWP/NIK 15–16 digit pada pihak
- [x] Profil pajak perusahaan + NITKU (22 digit, berawalan NPWP) di `/settings/tax`; modul pajak hanya bila `tax_enabled`
- [x] `tax_rules` + `tax_codes` bertanggal berlaku, status `needs_review`→`verified` oleh operator (`/operator`, tercatat di `operator_audit`). **Data awal (PPN 12% × 11/12, PPh 23, 4(2), final UMKM) seluruhnya `needs_review` dan belum dicek konsultan**
- [x] Penomoran dokumen dapat diatur (`/settings/numbering`): awalan per jenis dokumen; `nextNumber` siap dipakai W13+
- [ ] Cabang dan gudang — ditunda (tidak ada pemakai sampai persediaan W17)
- [x] Poles layar W10: unduh CSV/cetak laporan gabungan, nonaktif/hapus pemegang saham dan akun grup, filter + sorotan akun belum dipetakan

*Keputusan W11–12:*
- **Izin master**: baca semua anggota (`company`/view); tulis modul `settings` (barang/satuan/kategori). Pelanggan `sales`, pemasok `purchase` (sejak W9). Hapus bila masih dipakai → 422 `IN_USE` (nonaktifkan saja).
- **FK tidak tunduk RLS**: `items.unit_id/category_id` bisa menunjuk baris perusahaan lain; service memeriksa kepemilikan lewat SELECT di bawah RLS (ditemukan oleh `TestW11MasterTaxNumbering`). Pola yang sama wajib di tabel berikutnya yang punya FK ke tabel bertenant.
- **Aturan pajak = data global** (direktori, tanpa RLS), dibaca tenant ber-NPWP lewat `GET /api/tax/reference`, ditulis hanya operator. Belum ada API operator untuk membuat/mengubah isi aturan (hanya mengubah status verifikasi); data awal di migration 00010 dengan `valid_from` 2025-01-01 sebagai awal set data, **bukan** tanggal berlaku peraturan.
- **Penomoran**: format `PREFIX/TAHUN/URUT(4 digit)`, awalan terakhir yang diatur dipakai tahun berikutnya; tanpa pengaturan padding/reset. Jurnal kini lewat `nextNumber` yang sama.
- **NPWP/PKP** diubah dari halaman Pajak lewat `PATCH /api/company` (belum ada layar profil perusahaan).
- Uji: `TestW11MasterTaxNumbering` (RLS, FK lintas tenant, izin viewer, NITKU, gerbang NPWP, penomoran), perluasan `TestConsolidated` (hapus akun grup) dan `TestOperatorFlow` (verifikasi pajak). Layar diuji di browser (API 8084/Vite 5204, DB uji) termasuk sebagai viewer dan operator.

**W13–14 — Penjualan & piutang**
- [x] **Penawaran (quotation)**: buat, ubah, lacak status (draft/terkirim/disetujui/ditolak/terfaktur), jadikan faktur (FR-SL-05)
- [x] **Pengaturan penjualan** (akun piutang/pendapatan/PPN keluaran/uang muka, termin) (FR-SL-10); penomoran sudah di W11
- [x] Faktur penjualan, diskon per baris, PPN (12% × 11/12 dari `tax_codes`), jurnal otomatis via `postDraft`; **PPnBM dasar belum** (belum ada kode PPnBM)
- [x] Penerimaan pembayaran + alokasi, uang muka (+ alokasi belakangan), nota kredit; **penerimaan tanpa faktur** (FR-SL-09)
- [x] Umur piutang, kartu piutang, laporan penjualan (`/reports/receivables`)
- [~] Cetak faktur: halaman cetak/simpan PDF lewat dialog browser; **kirim email = teks ringkasan faktur tanpa lampiran PDF** (`POST /api/sales/invoices/{id}/email`; pengirim email belum mendukung lampiran, belum ada pembuat PDF server)
- [ ] Cabang/gudang (belum ada pemakai sampai persediaan W17), indeks/denormalisasi laporan (belum ada tenant sebesar 1 juta jurnal; mengubah `journal_lines`), eliminasi antar perusahaan (FR-CO-12, kemudian dikerjakan di W39), PPnBM (tak ada data tarif terverifikasi) — sengaja **tidak** dikerjakan

*Keputusan W13–14:*
- **Faktur & penerimaan langsung diposting** (tanpa draf); koreksi lewat nota kredit (wajib menunjuk faktur asal, ≤ sisa piutang). Belum ada void/batal faktur.
- **Salinan pajak di faktur** (NFR-TX-01): kode, tarif, pengali DPP, id aturan, tanggal berlaku kode, status verifikasi saat terbit. Faktur dengan kode `needs_review` menampilkan peringatan di layar faktur.
- **Pembulatan**: net per baris = qty×harga − diskon%, dibulatkan setengah-naik ke sen; PPN dihitung sekali per dokumen dari total net (`muldiv`, big.Int). PPN hanya bila perusahaan ber-NPWP **dan** PKP.
- **Uang muka** = sisa penerimaan yang tidak dialokasikan (Cr akun uang muka); dialokasikan belakangan lewat `POST /api/sales/receipts/{id}/apply` (Dr uang muka, Cr piutang). Sisa piutang = total − alokasi − nota kredit; aging memakai tanggal alokasi.
- Satu akun pendapatan bawaan untuk seluruh baris (belum per barang).
- **FK ke tabel bertenant** (pelanggan, barang, akun, faktur) diperiksa lewat SELECT di bawah RLS; faktur dikunci `FOR UPDATE` saat alokasi.
- Izin: baca/tulis dokumen = modul `sales`; simpan pengaturan = `settings`/edit; laporan = `reports`/view.
- Uji: `TestW13Sales` (hitung, jurnal, alokasi, uang muka, nota kredit, penawaran→faktur, laporan, RLS, izin viewer, gerbang NPWP) + `TestMuldivRounding`. Layar dicoba di browser (agent-browser, API 8084/Vite 5204, DB uji): pengaturan, faktur ber-PPN (230,50 + 25,36 = 255,86, peringatan `needs_review`), email ke Mailpit, penerimaan 300,00 → uang muka 44,14, umur piutang kosong setelah lunas, halaman penawaran terbuka. Uji browser sisanya dilakukan di W15 (lihat Keputusan W15–16); peran viewer masih hanya diuji di backend.

**W15–16 — Pembelian & hutang**
- [x] **Pesanan pembelian (PO)**: buat, ubah, lacak status (draf/dikirim/diterima sebagian/selesai/batal), jadikan tagihan (FR-PU-05)
- [x] **Input biaya (expense)** tanpa tagihan (FR-PU-07); **pengaturan pembelian** (FR-PU-09)
- [x] Tagihan pembelian, PPN masukan (kreditabel / tidak), jurnal otomatis
- [x] Pembayaran hutang + alokasi, uang muka, nota debit (retur); **pembayaran tanpa tagihan** (FR-PU-08)
- [x] Umur hutang, kartu hutang, laporan pembelian (`/reports/payables`)
- [x] PPh dipotong saat bayar jasa (PPh 23/4(2) dasar), jurnal hutang PPh (2026-12-14, W20)

*Keputusan W15–16:*
- Cermin W13–14 (`internal/ledger/purchase.go`, `purchase_reports.go`, migration `00012_w15_purchase.sql`, 7 tabel ber-RLS). Tagihan dan pembayaran langsung diposting (`postAuto`); koreksi lewat nota debit (wajib menunjuk tagihan asal, ≤ sisa hutang). Tagihan dari PO tidak diubah-ubah: PO terkunci (`ORDER_LOCKED`) setelah jadi tagihan/selesai/batal; indeks unik `order_id` mencegah tagihan ganda.
- **PPN masukan**: kreditabel → Dr akun PPN masukan (pengaturan `tax_account_id`, kelas aset); tidak kreditabel → PPN ditambahkan ke beban. Kreditabel efektif = `tax_codes.creditable` **dan** pilihan pengguna (`non_creditable`); disalin di tagihan (`tax_creditable` + salinan kode/tarif/aturan). Nota debit mewarisi kreditabel tagihan asal. PPN hanya untuk perusahaan ber-NPWP & PKP (sama dengan penjualan).
- Satu akun beban bawaan untuk semua baris (belum per barang/baris). Pengaturan: akun utang (kewajiban), beban (expense/cogs/other_expense), PPN masukan & uang muka dibayar (aset), kas/bank bawaan, termin. Akun diperiksa lewat SELECT di bawah RLS.
- Uang muka pemasok = sisa pembayaran yang tak dialokasikan (Dr uang muka dibayar); dialokasikan belakangan lewat `POST /api/purchase/payments/{id}/apply` (Dr utang, Cr uang muka). Biaya langsung = Dr beban / Cr kas-bank (tabel `purchase_expenses`, nomor `EXP`); nomor baru `DN` (nota debit) dan `EXP`.
- Shortcut: laporan hutang memakai ulang tipe laporan piutang sehingga JSON-nya masih bernama `customer_*` (berisi pemasok); rapikan bila API dipublikasikan. Belum ada kirim email tagihan, edit PO di UI (API `PUT` ada), penerimaan barang/3-way match, PPh potong.
- Izin: dokumen = modul `purchase`; pengaturan = `settings`/edit; laporan = `reports`/view.
- Uji: `TestW15Purchase` (hitung, jurnal kreditabel/tidak, nota debit, alokasi, uang muka, tanpa tagihan, biaya, PO→tagihan, laporan, RLS, viewer, gerbang NPWP). Browser (agent-browser, API 8084/Vite 5204, DB uji): W13–14 yang tertunda sudah dicoba — nota kredit (1.110.000 → sisa 999.000), penerimaan + alokasi uang muka (1.200.000: 500.000 + 499.000, sisa uang muka 201.000), penawaran→faktur, kartu piutang, laporan penjualan; W15: pengaturan, PO (draf→dikirim→sebagian→tagihan), tagihan PPN 55.000, nota debit 111.000, pembayaran + alokasi uang muka, tagihan PPN tak kreditabel, biaya, umur/kartu hutang, laporan pembelian. Pengujian browser menemukan satu bug (filter tagihan terbuka memakai `kind=invoice`) — sudah diperbaiki. Peran viewer di browser belum dicoba (hanya backend).

**W17–18 — Persediaan**
- [x] Stok sebagai ledger per gudang (`stock_moves` hanya INSERT, `stock_balances` = saldo turunan terkunci), rata-rata bergerak, HPP otomatis di faktur, tidak minus
- [x] Sub-ledger membawa dimensi kepemilikan tanpa mengubah jurnal (FR-IN-12…15): fisik = gudang (+pengelola); pemilik sah / penanggung biaya / penerima manfaat = label mitra pada pergerakan (kosong = perusahaan sendiri); tampil di kartu stok, laporan nilai dapat dikelompokkan per dimensi, rekonsiliasi sub-ledger vs akun persediaan buku besar
- [x] Penyesuaian, opname, transfer gudang, kartu stok, nilai persediaan + stok minimum
- [x] Test konkuren memeriksa HPP dan saldo turunan (`TestW17Inventory`)
- [x] Pendapatan per barang (`items.revenue_account_id`, migration 00014; kosong = akun bawaan) dan PPN masukan tak kreditabel dikapitalisasi ke persediaan (dibagi menurut nilai baris)
- [x] Metode nilai **FIFO** (pilihan per perusahaan, `stock_layers`) dan **stok minus** (opsi, hanya rata-rata bergerak) — `/inventory/settings`; metode hanya bisa diganti sebelum ada pergerakan
- [x] **Batch / nomor seri / kedaluwarsa** (`items.tracking`, `stock_batches`), **konversi satuan** (`item_units`), **BOM + dokumen rakitan** (`item_bom`)
- [x] **Konsinyasi & pemilik barang** (FR-IN-08…11): saldo stok per pemilik titipan, titipan masuk/retur, penjualan titipan (hutang konsinyasi + komisi), setoran ke pemilik, laporan per pemilik (`/inventory/consignment`), penerimaan dari pemilik sebagai hutang atau modal (FR-EQ-06)
- [x] Layar persediaan dicoba di browser (login akun uji, API 8084/Vite 5204, DB uji): barang, faktur dengan satuan/titipan, konsinyasi, nilai persediaan + rekonsiliasi. Dokumen stok & kartu stok hanya dibuka (render), formulirnya belum diisi lewat browser; peran viewer belum dicoba di browser.

*Keputusan W17–18:*
- **Akun per barang**: `items.track_stock` + `inventory_account_id` (aset) + `cogs_account_id` (HPP/beban); wajib bila dilacak (constraint DB + service). Pendapatan tetap satu akun bawaan. Barang yang sudah bergerak tidak boleh ganti akun/jenis atau dimatikan stoknya (`IN_USE`).
- **Urutan nilai = urutan pencatatan** (bukan tanggal dokumen). Dokumen bertanggal mundur tetap dihitung pada saldo/biaya saat dicatat; periode tertutup tetap ditolak oleh jurnal. Keluar > saldo → 422 `STOCK_INSUFFICIENT` dan seluruh dokumen batal (satu transaksi).
- **Nilai keluar** = round(nilai saldo × qty keluar / qty saldo); keluar yang menghabiskan saldo membawa seluruh nilai (tak ada sisa nilai tanpa qty). Qty 4 desimal, nilai sen.
- **Faktur** dengan barang stok: Dr HPP / Cr Persediaan pada jurnal yang sama. **Nota kredit** memasukkan stok pada biaya asal faktur (proporsional; sisa terakhir menyerap pembulatan; qty ≤ sisa faktur, `STOCK_RETURN_EXCEEDS`).
- **Tagihan**: barang stok didebit ke akun persediaan (bukan beban); baris jasa tetap beban. PPN masukan tak kreditabel pada baris barang stok dikapitalisasi ke persediaan; sisanya tetap beban. **Nota debit** mengeluarkan stok pada biaya asal tagihan; selisih terhadap harga retur ke akun beban.
- Dokumen dengan barang stok wajib `warehouse_id` (`STOCK_WAREHOUSE_REQUIRED`); `OrderToBill` dan `QuoteToInvoice` menerima gudang. Penyesuaian/opname punya akun lawan wajib; opname menyimpan qty sistem saat hitung; transfer tanpa jurnal, kunci saldo berurutan agar transfer silang tak deadlock.
- Izin: gudang baca = `company`/view, tulis = `settings`; dokumen stok = modul `purchase`; kartu stok & nilai = `reports`/view. Tidak ada modul RBAC baru (menghindari migrasi izin peran lama).
- Kartu stok dibatasi 5.000 baris tanpa kursor.
- **Lanjutan (migration 00015)**: saldo dipartisi per (barang, gudang, pemilik titipan); stok titipan tidak masuk akun persediaan dan tidak dijurnal saat masuk. Penjualan titipan: Dr Piutang / Cr Hutang konsinyasi (nilai harga pemilik) / Cr Pendapatan (selisih = komisi, bisa debit bila dijual di bawah harga pemilik); retur memakai biaya asal. Setoran: Dr hutang konsinyasi / Cr kas, tak boleh melebihi hutang.
- **Stok minus** (rata-rata bergerak saja): bagian kurang dinilai pada rata-rata terakhir, atau harga beli barang bila saldo kosong; saldo bisa negatif (qty dan nilai). *shortcut*: selisih nilai sisa saat saldo kembali ke 0 tidak diratakan; FIFO tidak mendukung minus.
- **FIFO**: keluar mengonsumsi lapisan tertua; retur ke pemasok (nota debit) pada FIFO memakai lapisan tertua, bukan biaya asal. Transfer memindahkan nilai sebagai satu lapisan baru di gudang tujuan.
- **Batch/seri**: saldo batch per (barang, gudang, batch); seri = batch berjumlah tepat 1. Nilai tetap di tingkat barang (bukan per batch). Opname barang berbatch per batch; komponen/induk rakitan harus tanpa batch (komponen) — hasil rakitan boleh berbatch.
- **Konversi satuan**: qty baris dalam satuan dipilih × faktor → satuan dasar; harga per satuan baris. Dokumen stok manual memakai satuan dasar.
- **BOM**: kebutuhan komponen per 1 satuan dasar induk; rakitan memakai komponen (rata-rata/FIFO), hasil masuk pada total biaya komponen, jurnal hanya bila akun persediaan berbeda.
- `goose Down` 00015 hanya menghapus tabel baru (kolom tambahan tidak dikembalikan).
- Migration 00013. Uji: `TestW17Inventory`, `TestW17Advanced`. Layar: `/inventory/warehouses`, `/inventory/docs`, `/reports/stock-card`, `/reports/inventory-value`, kolom stok di `/master/items`, pilihan gudang di faktur/tagihan/nota/penawaran→faktur/PO→tagihan.

**W19 — Multi-mata uang + kurs**
- [x] Master mata uang (IDR tetap), tabel kurs, adaptor `RateProvider`: `freecurrencyapi` untuk dev/uji, `currencyapi.com` berbayar untuk produksi
- [x] Job **5×/hari** (07/10/13/16/19 WIB), kurs harian terkunci pukul 19:00, isi mundur, batas kuota
- [x] Transaksi valas, selisih kurs terealisasi, kurs manual per dokumen
- [x] Kurs pajak KMK mingguan (CSV tempel/HTML), pencarian per tanggal, peringatan bila gagal — **Excel/XLSX ditunda** (dikerjakan nanti, lihat W20)
- [x] Panel operator: sisa kuota, tanggal kurs terakhir
- [x] **Revaluasi kurs akhir periode + jurnal balik otomatis** (FR-FX-08, 2026-12-14): `POST /api/fx/revalue`, tombol di `/settings/currency`
- [x] **Laporan saldo piutang/hutang valas per mata uang** (FR-FX-09, 2026-12-14): `GET /api/fx/balances`, layar `/reports/fx`
- [x] **Impor kurs massal (tempel CSV)** (2026-12-14): `POST /api/fx/rates/import`, maks 500 baris, satu transaksi
- [x] **Kas/bank valas + rekonsiliasi per mata uang** (FR-FX-07, 2026-12-14): mata uang pada akun kas/bank (`gl_accounts.currency`), penerimaan/pengeluaran/transfer valas (`bank_fx_entries`), saldo valas di `/reports/fx`; revaluasi ikut menilai kas valas

*Keputusan W19:*
- Migration `00016_w19_fx.sql`. Paket baru `internal/fx` (master mata uang, kurs, provider, jadwal, kurs pajak).
- **Buku besar tetap IDR.** Dokumen (`sales_invoices`, `sales_receipts`, `sales_allocations`, `purchase_bills`, `purchase_payments`, `purchase_allocations`) menyimpan `currency`, `fx_rate`, `fx_note`, dan nilai valas (`total_foreign`/`amount_foreign`). Jurnal tidak berubah; Σdebit = Σkredit tetap diperiksa dalam rupiah.
- Kurs disimpan sebagai **IDR per 1 unit** (`NUMERIC(24,10)`), data **bersama** (bukan per tenant): manual/impor menang atas provider pada tanggal yang sama; provider = snapshot terakhir sebelum 19:00 WIB; tanggal kosong memakai hari sebelumnya (akhir pekan) dan ditandai usang. Kurs tidak dihapus, hanya versi baru.
- Mata uang per perusahaan: 33 kode fiat disemai, hanya **IDR aktif**; perusahaan menyalakan sendiri. IDR tidak bisa dimatikan.
- Dokumen valas: pengguna mengisi **nilai valas** untuk penerimaan/pembayaran; nilai rupiah dihitung server. Faktur/tagihan tetap diisi rupiah (harga baris IDR), nilai valas diturunkan dari kurs dokumen. Alokasi pelunasan memakai `amount_foreign`; piutang/hutang dilunasi pada **kurs dokumen asal**, kas pada kurs pembayaran; selisih dijurnal ke akun laba/rugi selisih kurs (`fx_settings`), dan tiap baris alokasi menyimpan `fx_diff`. Nota kredit/debit mewarisi mata uang & kurs dokumen asal.
- Provider: `FX_PROVIDER`/`FX_API_KEY`/`FX_BASE_URL` di `.env` (kunci tidak di repo). Tanpa kunci, jadwal mati dan pengguna mengisi kurs manual — transaksi tidak pernah gagal karena provider mati. `RateProvider` punya adaptor freecurrencyapi (dev/uji) dan currencyapi v3 (produksi berbayar). **Diuji langsung ke provider lewat API** (kuota 1.000/bulan, 32 kode, `POST /api/operator/fx/fetch` menulis 32 kurs dan log `manual`), selain unit parser respons. Tanpa `FX_PROVIDER` di `.env`, konfigurasi memakai `freecurrencyapi` sebagai bawaan.
- **Waktu snapshot:** `snapshot_at` = jam sekarang, tetapi dipotong ke **19:00 WIB tanggal kurs**. Isi mundur dan ambil manual sesudah 19:00 karena itu langsung terpakai (`stale_days` 0), bukan hilang karena batas 19:00.
- Kurs pajak KMK: tabel mingguan (Senin–Minggu) `fx_tax_rates`, impor **HTML tabel KMK atau CSV tempel** oleh operator. **Berkas Excel/XLSX belum dibaca** (tidak ada pustaka Excel; simpan dulu sebagai CSV). Membaca `.xlsx` langsung **ditunda** dan dicatat sebagai butir tersendiri di W20. Pencarian per tanggal tersedia (`TaxRateFor`), tetapi **pajak valas belum memakai kurs KMK di perhitungan PPN/PPh** — itu pekerjaan dokumen pajak (R3a).
- Panel operator `/operator`: provider, kuota bulan ini, tanggal kurs terakhir, kurs pajak terakhir, log pengambilan, tombol ambil kurs, impor kurs pajak. Layar tenant `/settings/currency`: mata uang aktif, akun laba/rugi kurs, kurs manual + riwayat, kurs pajak, daftar selisih terealisasi.
- API: `GET/PUT /api/fx/currencies[/{code}]`, `GET/POST /api/fx/rates`, `GET /api/fx/rate`, `GET/PUT /api/fx/settings`, `GET /api/fx/tax-rates`, `GET /api/fx/differences`; operator `GET /api/operator/fx`, `POST /api/operator/fx/fetch`, `POST /api/operator/fx/tax/import`.
- Uji: `TestW19FX` (faktur US$100 kurs 15.000 dilunasi 15.500 → selisih Rp50.000, piutang nol; tagihan US$200 15.000 dibayar 15.200 → selisih Rp40.000, hutang nol; mata uang belum aktif & kurs hilang ditolak) dan unit `internal/fx` (parser provider, pembulatan setengah-naik, slot 5×/hari, batas 19:00, impor CSV/HTML). `go test ./...` dan `bun run check`/`bun run build` hijau. Layar belum dicoba di browser.
- **Belum (R3/luar W19):** umur piutang valas per mata uang (laporan saldo sudah ada), laporan keuangan tampilan valas, Excel KMK (ditunda, lihat W20), dan pemakaian kurs KMK di dokumen pajak. Seluruh butir FR-FX-07/08/09 sudah dikerjakan.
- **Kas/bank valas (FR-FX-07):** akun kas/bank punya `currency`; input valas berisi jumlah valas + kurs (kosong = kurs tabel), rupiah dihitung server. `bank_fx_entries` menyimpan nilai valas per jurnal; transfer hanya antar akun bermata uang sama. Rekonsiliasi bank tetap per akun, jadi otomatis per mata uang. Mengubah mata uang akun ditolak bila akun sudah punya jurnal (`ACCOUNT_IN_USE`).

**W20 — Penutupan R2**
- [x] Rekonsiliasi: piutang/hutang/persediaan di buku besar = buku pembantu (`GET /api/reports/subledger-recon`, layar `/reports/reconciliation`)
- [x] Rekap PPN/PPh dasar cocok dengan faktur dan buku besar (`GET /api/reports/tax-recap`, layar `/reports/tax-recap`); **rekap PPh masih kosong** karena pemotongan PPh 23/4(2) belum dibuat
- [x] Spesifikasi hitung pajak disetujui konsultan pajak (PRD Pajak NFR-TX-03) — disetujui 2026-12-14
- [ ] Perbaikan, dokumentasi, rilis ke staging beta — **staging ditunda** atas permintaan pemilik produk (2026-12-14)
- [ ] **Ditunda — KMK Excel:** baca berkas `.xlsx` kurs pajak KMK langsung (sekarang operator menyimpan dulu sebagai CSV atau menempel HTML). Bisa tanpa pustaka baru: `archive/zip` + `encoding/xml` membaca `sharedStrings.xml` dan sheet pertama. Dikerjakan sesudah W20, atau lebih cepat bila operator sering mengunduh Excel KMK.

*Keputusan W20 (rekonsiliasi & rekap pajak, 2026-12-14):*
- Dua laporan baru, **hanya membaca** (tanpa tabel/kolom baru). Izin `reports`/`view`.
- **Rekonsiliasi** membandingkan saldo buku besar sampai satu tanggal dengan buku pembantu: piutang = Σ sisa faktur (`outstandingSQL`: total − alokasi − nota kredit), utang = Σ sisa tagihan (`pOutstandingSQL`), persediaan = nilai stok milik sendiri per akun persediaan (sama dengan `StockRecon` di laporan nilai persediaan). Akun piutang/utang diambil dari pengaturan penjualan/pembelian; perusahaan tanpa pengaturan tidak mendapat baris. Utang ditampilkan positif (saldo buku besar dikredit). Jurnal manual yang menyentuh akun ini sengaja **tidak** dikecualikan: selisih itu yang harus terlihat.
- **Rekap PPN** menjumlahkan PPN keluaran (faktur − nota kredit) dan PPN masukan (tagihan − nota debit, hanya yang dapat dikreditkan) pada satu rentang, dikelompokkan per kode+tarif, lalu dibandingkan dengan mutasi akun pajak di buku besar. PPN masukan tak kreditabel dilaporkan terpisah karena masuk beban. Kolom DPP dihitung dari `net` dokumen.
- **PPN pada nota kredit/debit hanya ikut bila nota dibuat dengan `WithTax`**; nota tanpa pajak tetap mengurangi piutang/hutang tetapi tidak mengurangi PPN. Ini sama dengan perilaku dokumen yang sudah ada.
- **PPh belum ada:** `pph_available=false` dan rekap PPh kosong sampai pemotongan PPh 23/4(2) dibuat saat pembayaran.
- Uji: `TestW20Reconciliation` (piutang & utang cocok 144,76; jurnal manual 50,00 membuat tepat satu baris berselisih; PPN keluaran/masukan 24,26 dengan selisih 0; PPN tak kreditabel 11,00 terpisah; viewer boleh membaca; perusahaan tanpa pengaturan kosong). `go test ./...` hijau, `bun run check` 0 error/0 warning, `bun run build` sukses. Layar belum dibuka di browser.

*Keputusan W20 (lanjutan 2026-12-14):*
- **PPh 23/4(2) dipotong saat bayar** (migration `00017_w20_pph.sql`): `purchase_settings.pph_account_id` + kolom `pph_code/pph_rate/pph_base/pph_amount/pph_account_id` di `purchase_payments`. Form pembayaran hutang menerima kode PPh + DPP; kas keluar = jumlah − PPh, sisanya utang PPh. Hanya pembayaran **rupiah** ber-tagihan; tarif diambil dari `tax_codes` yang berlaku pada tanggal bayar. Jurnal tetap seimbang: Dr utang usaha (alokasi), Cr kas (jumlah − PPh), Cr utang PPh. Rekap PPN/PPh kini memuat bagian **PPh dipotong** dan membandingkannya dengan akun utang PPh.
- **Revaluasi kurs** (`POST /api/fx/revalue`): menilai ulang piutang/hutang valas yang terbuka pada tanggal tertentu dengan kurs tanggal itu, lalu memosting **jurnal revaluasi** dan **jurnal balik** sehari sesudahnya (dua-duanya posted, jadi efek bersih nol setelah balik). Selisih bersih ke akun laba/rugi kurs. Tidak mengubah dokumen maupun sub-ledger. Perlu izin `journal.approve` dan akun laba/rugi kurs.
- **Laporan saldo valas** (`GET /api/fx/balances`): sisa piutang/hutang valas per mata uang pada satu tanggal, nilai rupiah memakai kurs dokumen, plus bagian yang lewat jatuh tempo.
- **Pilihan kurs di Saldo valas (2026-12-22):** `GET /api/fx/balances?rates=latest` menilai saldo dengan kurs terbaru sampai tanggal laporan; tanpa parameter = kurs dokumen. Hanya tampilan, jurnal tidak berubah. Untuk hari ini provider dipanggil paling sering sekali per jam (`fx.RefreshIfStale`, kuota 1.000/bulan). Saldo valas kas/bank sekarang ikut menghitung pelunasan faktur/tagihan (sebelumnya hanya `bank_fx_entries`), juga di revaluasi.
- **Mata uang tampilan (2026-12-22):** pilihan per perangkat di Profil & login (`viewCurrency.svelte.ts`). Beranda dan laporan membagi angka rupiah dengan kurs terbaru; Saldo valas, anggaran, rekap pajak, bukti potong, halaman transaksi, dan CSV tetap rupiah. Mata uang fungsional tetap IDR.
- **Impor kurs massal** (`POST /api/fx/rates/import`): tempel `tanggal;kode;kurs[;catatan]`, pemisah `;` atau `,`, maks 500 baris, satu transaksi; kode mata uang harus aktif. Sumber kurs `import`.
- Uji: `TestW20Reconciliation` (termasuk PPh 2,00 dari DPP 100,00 dan rekap PPh 2,00 dengan selisih 0), `TestW20FX` (saldo US$100 = Rp1.500.000; revaluasi kurs 16.000 → selisih Rp100.000; jurnal balik mengembalikan saldo piutang), `TestParseRateRows` (CSV: pemisah, header, baris rusak). `go test ./...` hijau.
- **Uji lewat API nyata** (`:8084`): `GET /api/purchase/settings` memuat `pph_account_id`; `GET /api/fx/balances`, `GET /api/reports/subledger-recon`, `GET /api/reports/tax-recap` menjawab 200 dengan bentuk benar; `POST /api/fx/revalue` menolak 422 saat pengaturan belum lengkap; `POST /api/fx/rates/import` menolak isi kosong 422. Layar baru **belum dibuka di browser**.

**Gerbang R2 (siap beta):** faktur jual-beli menghasilkan jurnal benar; sub-ledger = buku besar; faktur valas dilunasi dengan kurs berbeda menghasilkan selisih kurs benar; kurs harian terisi otomatis; konsultan pajak menyetujui kasus uji.

## 6. R3a — Pelaporan pajak (W21–28, 10 Mei – 4 Jul)

- [x] **W21–22** Dokumen faktur pajak keluaran: kode transaksi 01–10, pembeli, DPP/PPN, pencatatan NSFP dari Coretax (2026-12-14)
- [x] **W23** Faktur pajak masukan (NSFP, masa dikreditkan, B3), pengganti/batal, nota retur (2026-12-14)
- [x] **W24** Bukti potong (BPPU, BPNR), setoran (kode billing/NTPN), bukti potong masuk (2026-12-14)
- [x] **W25** Rekap SPT Masa PPN (A2, B2, B3) dan PPh; rekonsiliasi buku besar (2026-12-14)
- [x] **W26** Ekspor Excel/XML Coretax (faktur dan bupot) dari templat berversi; validasi; impor balik hasil (2026-12-14; XML dulu, Excel menyusul di W28)
- [x] **W27** Kalender dan pengingat pajak, laporan kepatuhan data, PPh final UMKM 0,5% dan pelacak omzet (2026-12-14)
- [ ] **W28** Uji unggah nyata ke Coretax memakai perusahaan uji, perbaikan templat, penutupan — **tertunda**: belum ada akun Coretax perusahaan uji. Yang siap: daftar periksa kesiapan (`/api/tax/coretax/preflight`), layar `/tax/coretax`, dan panduan `docs/UJI-UNGGAH-CORETAX.md`. Format Excel dan skema resmi DJP juga belum ada.

*Keputusan W21–22 (dokumen faktur pajak keluaran, 2026-12-14):*
- Migration `00019_w21_tax_out.sql`: `tax_serials` (NSFP) + `tax_out_invoices` (dokumen), keduanya ber-RLS. Status dokumen `draft|issued|canceled`; **satu dokumen aktif per faktur penjualan** (indeks unik parsial `status <> 'canceled'`).
- **Dokumen membaca faktur, jurnal tidak berubah.** DPP = net faktur, PPN = PPN faktur, DPP nilai lain = round(net × base_num/base_den) bila pengali ≠ 1. Salinan `tax_code/tax_rate/tax_base_num/tax_base_den/tax_rule_id/tax_valid_from/tax_verification` ikut disimpan; `needs_review` pada faktur tampil sebagai peringatan di dokumen (tidak memblokir). Hanya faktur `kind='invoice'` ber-PPN; faktur tanpa PPN ditolak (`TAX_DOC_NO_PPN`).
- **NSFP 17 digit** = kode transaksi (2) + kode status (2, hanya `00` normal) + tahun (2) + urut (11), mengikuti PRD Pajak FR-TX-112. Unik per perusahaan + tahun; ganda di berkas **atau** di database membatalkan seluruh unggahan (`NSFP_DUPLICATE`). Saat terbit diperiksa: status masih tersedia, tahun seri = tahun dokumen, kode transaksi cocok, status `00`; lalu seri ditandai terpakai di transaksi yang sama. SIAK tidak membuat NSFP sendiri.
- **Kode transaksi 01–10** dengan nama dari PRD Pajak §2.2 (PER-11/PJ/2025 Pasal 37), disajikan lewat `GET /api/tax/out/codes` agar layar memakai satu sumber. Kode tidak dipilih otomatis (FR-TX-102) — pengguna memilih di form.
- **Izin memakai modul `sales`** (tidak menambah modul RBAC): `view` untuk baca, `create` untuk dokumen/nomor seri, `edit` untuk ubah/terbitkan/batalkan. Pembeli: tepat satu dari NPWP atau NIK; NITKU 22 digit dan harus berawalan NPWP pembeli. **NPWP lama 15 digit diterima dan disimpan sebagai 16 digit (awalan 0)**, sama dengan perlakuan NITKU di profil pajak; NIK tetap 16 digit.
- Status: draf bisa diubah/dibatalkan; terbit hanya dari draf dan langsung mengunci dokumen (`TAX_DOC_LOCKED`). Faktur pajak pengganti, pembatalan pasca-terbit, dan nota retur **belum** (W23, FR-TX-113/114).
- API: `GET/POST /api/tax/out`, `GET /api/tax/out/codes`, `GET/PUT /api/tax/out/{id}`, `POST /api/tax/out/{id}/issue|cancel`, `GET/POST /api/tax/serials` (maks 500 nomor sekali unggah). Layar `/tax/out` (menu Penjualan) berisi form dokumen, daftar dokumen dengan aksi terbit/batal, dan pengelolaan NSFP.
- Uji: `TestW21TaxOut` (DPP/PPN/DPP nilai lain mengikuti faktur 1.000,00 + 110,00; dokumen ganda; faktur tanpa PPN; NPWP+NIK bersamaan; NSFP 16 digit, ganda, tahun salah; terbit memakai seri dan mengunci dokumen; seri terpakai ditolak untuk dokumen lain; RLS dua perusahaan; viewer boleh baca, ditolak saat menulis). `go test ./...` hijau, `bun run check` 0 error/0 warning, `bun run build` sukses. API diuji pada `:8084` (login, `codes`, `out`, `serials` menjawab 200). **Layar `/tax/out` diuji di browser** (2026-12-14) pada DB salinan `siak_ui` (dihapus lagi setelah uji) + API `:8084` + Vite `:5204`: login akun uji, pilih faktur INV/2026/0001 (prefill nama + NPWP 15 digit), simpan → dokumen DPP 1.000,00 / DPP lain 916,67 / PPN 110,00 dengan NPWP 0123456789012345 dan peringatan `needs_review`; terbitkan dengan NSFP `01002600000000001` → status Terbit, seri jadi Terpakai dan tertaut ke faktur, tombol aksi hilang; simpan NSFP ganda menampilkan pesan galat. Catatan: tombol `Buat dokumen`/`Terbitkan` diuji lewat submit/`click()` JS karena klik berbasis koordinat tool browser tidak mengenai tombol; perilaku tombol sendiri belum dicoba dengan klik fisik.

*Keputusan W23 (faktur masukan, pengganti/batal, nota retur, 2026-12-14):*
- Migration `00020_w23_tax_in.sql`: tabel `tax_in_invoices` + `tax_return_notes` (RLS), kolom `status_code`/`replaces_id`/`replaced_by_id` dan status `replaced` pada `tax_out_invoices`. Indeks "satu dokumen aktif per faktur" kini hanya `status IN ('draft','issued')`, jadi dokumen yang diganti tidak dihitung aktif.
- **Faktur masukan membaca tagihan pembelian** (`kind='bill'`, PPN > 0). DPP/PPN disalin; NPWP penjual wajib dan NPWP 15 digit dinormalkan ke 16 digit. NSFP milik penjual: 17 digit, unik per perusahaan (bukan per kode transaksi SIAK). Masa dikreditkan = bulan faktur s/d 3 bulan sesudahnya; di luar itu `TAX_IN_PERIOD`. Satu faktur masukan per tagihan. B3: `creditable=false` wajib alasan terkode (`incomplete`/`no_relation`/`exempt`/`other`). Izin modul `purchase` (view/create/edit/delete).
- **Pengganti** (`POST /api/tax/out/{id}/replace`): hanya faktur normal (`status_code 00`) berstatus draf/terbit dan belum punya pengganti. Dokumen baru dibuat sebagai draf dengan `status_code 01` + `replaces_id`; dokumen asal langsung menjadi `replaced`. NSFP pengganti wajib berstatus `01`, dicek saat terbit bersama kode transaksi + tahun.
- **Faktur batal**: `POST /api/tax/out/{id}/cancel` kini menerima draf **dan** dokumen terbit (salah identitas). NSFP yang sudah terbit tetap terpakai. **Pengganti yang dibatalkan mengembalikan faktur asal** ke status semula (`issued` bila bernomor, selain itu `draft`) dan melepas `replaced_by_id`, sehingga penggantian bisa diulang; indeks unik `replaces_id` mengabaikan baris `canceled` (migration `00022_w24_fix.sql`).
- **Nota retur** (`POST /api/tax/returns`): dibuat dari nota kredit ber-PPN yang menunjuk faktur asal; nomor `NR/<tahun>/<urut>` (jenis dokumen `tax_return`), DPP/PPN dari nota kredit, tautan ke dokumen keluaran asal bila sudah terbit. Satu nota retur per nota kredit. Jurnal tidak berubah. Izin modul `sales`.
- **Izin baca profil pajak dilonggarkan** ke `company`/`view` (sebelumnya `settings`/`view`) agar peran viewer bisa membuka layar pajak; penyimpanan profil tetap `settings`/`edit`. Izin baru: viewer baca saja, ditolak 403 saat menulis (diuji).
- API: `GET/POST /api/tax/in`, `PUT/DELETE /api/tax/in/{id}`, `GET/POST /api/tax/returns`, `POST /api/tax/out/{id}/replace`. Layar `/tax/in` (menu Pembelian) dan bagian nota retur + tombol Ganti/Batalkan di `/tax/out`.
- Uji: `TestW23TaxInOut` (faktur masukan 2.000/220, NSFP masukan ganda, masa > 3 bulan, B3 tanpa alasan, pengganti 01 dengan NSFP 01, ganti dua kali ditolak, batal dari terbit, nota retur 100/11 tertaut faktur asal, RLS dua perusahaan). `go test ./...` hijau, `bun run check` 0 error/0 warning, `bun run build` sukses. **Uji browser** (DB salinan `siak_ui`, API `:8084`, Vite `:5204`): tabel faktur masukan dan nota retur tampil, tombol Ganti membuat draf pengganti + asal "Diganti"; login viewer (`viewer@example.test`, peran viewer) melihat kedua layar tanpa tombol tulis, dan API menolak create dokumen/seri/faktur masukan/nota retur dengan 403.

*Keputusan W24 (bukti potong & setoran, 2026-12-14):*
- Migration `00021_w24_withholding.sql`: `tax_withholding_slips`, `tax_deposits`, `tax_withholding_in` (semua ber-RLS). Nomor bukti potong `BP/<tahun>/<urut>` (jenis dokumen `tax_withholding`); jurnal tidak berubah.
- **Bukti potong keluaran** dibuat dari pembayaran hutang yang memotong PPh (W20): DPP, PPh, tarif, kode, dan tanggal disalin dari pembayaran; pihak = pemasok (NPWP apa adanya, 15/16 digit). Satu pembayaran = satu slip. `POST /api/tax/withholding/slips` untuk satu pembayaran; `POST .../slips/generate` membuat semua slip satu masa sekaligus (satu transaksi, yang sudah ada dilewati). Jenis `bppu` (PPh 23/4(2)); `bpnr` disiapkan untuk PPh 26 (belum ada kode PPh 26).
- **Setoran**: jenis pajak (`ppn`/`pph23`/`pph4_2`/`pph_final`/`other`), masa, jumlah, **kode billing 15 digit**, **NTPN 16 karakter** (huruf besar), tanggal bayar. NTPN unik per perusahaan. Belum terhubung ke slip tertentu: ringkasan hanya membandingkan total setoran non-PPN dengan total PPh dipotong per masa (`GET /api/tax/withholding/summary`).
- **Bukti potong masuk**: nomor dari pemotong, jenis, tanggal, masa, DPP, PPh, kode, catatan, pelanggan opsional. Nomor unik per perusahaan. PPh tidak boleh melebihi DPP.
- Izin: slip & setoran modul `purchase` (`view`/`create`/`delete`), bukti potong masuk modul `sales`. Layar `/tax/withholding` (menu Pembelian) memuat ringkasan, slip + tombol buat per masa, form setoran, dan form bukti potong masuk.
- Uji: `TestW24Withholding` (slip dari pembayaran 100,00 × 2% = 2,00; slip ganda ditolak; generate per masa 1 lalu 0; kode billing 14 digit ditolak; NTPN jadi huruf besar dan ganda ditolak; ringkasan 6,00 = 6,00 selisih 0; bukti potong masuk ganda & PPh > DPP ditolak; RLS; viewer baca saja). `go test ./...` hijau, `bun run check` 0 error/0 warning, `bun run build` sukses. Layar `/tax/withholding` dibuka di browser (DB salinan, API `:8084`, Vite `:5204`): ringkasan 0,00, form dan tabel tampil, tombol muncul untuk pemilik.
*Keputusan W24 lanjutan (tautan setoran ↔ slip, 2026-12-14):*
- Migration `00023_w24_deposit_link.sql`: `tax_withholding_slips.deposit_id` (ON DELETE SET NULL), jadi satu setoran menutup banyak slip. Hapus setoran hanya melepas tautan, slip tetap ada.
- Saat membuat setoran boleh langsung memilih slip (`slip_ids`). Syarat: satu perusahaan, satu masa dengan setoran, belum tertaut, dan total PPh ≤ jumlah setoran (`WITHHOLDING_LINK_INVALID`). `POST /api/tax/withholding/deposits/{id}/slips` menautkan, `DELETE .../{id}/slips/{slipID}` melepas (izin `purchase/edit`).
- Daftar setoran memuat `slips` (jumlah) dan `covered` (total PPh tertaut); ringkasan W24 menambah `covered`. Layar `/tax/withholding` menampilkan pilihan slip di form setoran, kolom Setoran di tabel slip, dan tombol Lepas.
- Uji: `TestW25SPT` memeriksa setoran menutup slip (covered 2,00, tautan ganda & melebihi jumlah ditolak, lepas tautan, setoran lain → `NOT_FOUND`). Layar diuji di browser (DB salinan): form setoran menyimpan 6,00 dengan kode billing 15 digit + NTPN huruf besar, form bukti potong masuk menyimpan BP-EXT-TEST 500,00/10,00, `0 slip · 0,00` tampil.

*Keputusan W24 lanjutan (jenis setoran, 2026-12-14):*
- Sebelum tautan dibuat, jenis setoran diperiksa terhadap kode PPh slip: `PPH23*`→`pph23`, `PPH42*`/`PPH4_2*`→`pph4_2`, `PPH21*`→`pph21`, `PPH26*`→`pph26`, `PPHFINAL*`/`PPH_FINAL*`→`pph_final`, kode lain→`other`. Setoran `ppn` tidak pernah menutup slip; setoran `other` menerima semua kode. Tautan tidak cocok ditolak `WITHHOLDING_LINK_INVALID`.
- Layar `/tax/withholding` hanya menampilkan slip yang jenisnya cocok dengan pilihan jenis pajak setoran.
- Slip kini menyimpan NPWP pemasok 15 digit sebagai 16 digit (awalan `0`), seperti faktur, agar lolos ekspor Coretax.
- Uji ditambah di `TestW25SPT`: setoran PPN dan PPh 4(2) menolak slip PPh 23, setoran `other` menerima.

*Keputusan W37 (pengerasan, uji beban, rilis kandidat, 2026-12-15):*
- Dua celah W34 ditutup dan diuji (`TestW37Hardening`): hapus jurnal draf dari menu Jurnal bila jurnal itu milik dokumen lain (run penyusutan, gaji, ...) kini `IN_USE` (422 berkode) alih-alih galat umum — perbaikan di `DeleteJournal` sehingga berlaku untuk semua dokumen penghasil jurnal draf; `PERIOD_CLOSED` untuk penyusutan dan pelepasan di periode tertutup (ditutup lewat posting dulu, lalu `ClosePeriod`).
- Uji beban bersamaan: `source/backend/cmd/loadtest` (hanya membaca). 20 pengguna × 20 dtk, 9 endpoint baca: ±25.500 permintaan, 0 galat, p95 ≤ 37 ms **pada perusahaan kecil**. Kapasitas pada data besar tetap mengacu `docs/UJI-SKALA.md`; beban bersamaan pada perusahaan 1 juta jurnal belum diukur.
- Dokumentasi: `docs/PANDUAN-PENGGUNA.md` (4.7, laporan W36, pinjaman) dan `docs/RILIS-KANDIDAT.md` (isi rilis, cara cek, daftar yang belum). Layar W35–W36 dicoba di browser pada DB salinan (sudah dihapus): impor kelompok fiskal, pusat biaya, laporan kustom + simpan, anggaran, pinjaman, tanpa galat konsol selain 401 sebelum login.

*Keputusan W36 (anggaran, pusat biaya, laporan kustom, pinjaman, ekuitas, 2026-12-15):*
- Migration `00032_w36_dimensions_budget_loans.sql`: `cost_centers`, `journal_lines.cost_center_id`, `budget_lines`, `saved_reports`, `financing_loans`, `financing_payments` (semua ber-RLS). Jenis nomor baru `financing_loan` (`LN`).
- **Pusat biaya/laba = label pada baris jurnal** (`Line.CostCenterID`), bukan akun dan bukan sub-buku besar. Diperiksa lewat RLS saat menyimpan baris (FK melewati RLS); nonaktif hanya menyembunyikan dari pilihan form (jurnal balik tetap boleh memakainya). `ReverseJournal` membawa label. Posted tetap immutable lewat kebijakan RLS yang ada. Izin lewat modul `coa`. **Belum:** alokasi biaya antar pusat, neraca per pusat, pusat pada dokumen penjualan/pembelian (label hanya diisi di jurnal manual; jurnal otomatis dokumen tidak berlabel, tampil sebagai "tanpa pusat").
- **Laporan kustom** (`POST /api/reports/custom/run`, `GET/POST /api/reports/saved`, `GET /api/reports/saved/{id}/run`, `DELETE`): mutasi jurnal posted, tanpa jurnal penutup dan balik-nya, difilter kelas akun + pusat, dikelompokkan akun/kelas/bulan/pusat. Ekspresi pengelompokan konstanta di server. Bersih = kredit − debit. Kolom hanya pengaturan tampilan. Izin `reports` (view/create/delete). Satu nama laporan per perusahaan (menyimpan nama sama menimpa).
- **Anggaran** (`GET/PUT /api/budgets`, `GET /api/reports/budget`): per akun laba rugi per bulan, angka positif tanda alami (pendapatan = kredit − debit, biaya = debit − kredit); simpan mengganti satu tahun penuh (modul `settings`/`edit`). Realisasi dari jurnal posted tanpa penutup. Belum ada versi anggaran/revisi atau anggaran per pusat.
- **Pinjaman** (`/api/financing/loans`, `.../{id}/schedule`, `.../{id}/pay`): jenis `bank|shareholder|other`, jadwal `annuity` atau `flat` dalam sen (sisa pembulatan di angsuran terakhir, jatuh tempo mengikuti akhir bulan). Pencairan dan tiap angsuran = jurnal **terposting** langsung (pola ekuitas), angsuran dibayar berurutan. Akun bawaan 2106 (pemilik) / 2107 (lain) dan 8101 (bunga) lewat `ensureAccount`. Pinjaman pemilik juga menulis `equity_entries` (`loan_in`/`loan_repay`) supaya rekonsiliasi sub-ledger FR-EQ-07 tetap cocok. Tidak ada hapus/ubah pinjaman (jurnal terposting) dan tidak ada pelunasan dipercepat atau bunga denda.
- **Laporan perubahan ekuitas** (`GET /api/reports/equity-changes`): per akun ekuitas + satu baris laba/rugi yang belum ditutup; Σ saldo akhir = total ekuitas neraca (diuji terhadap `BalanceSheet`). Rincian per pemegang saham = setoran − prive − dividen dari sub-ledger (pinjaman pemilik bukan ekuitas).
- Revaluasi valas dengan jurnal balik otomatis dan konsinyasi/pemilik barang **sudah ada** sejak W20 dan W17–18; tidak dikerjakan ulang.
- Uji: `TestW36LoanSchedule` (anuitas, flat, tanpa bunga, 31 Jan → 28 Feb) dan `TestW36` (pusat biaya per perusahaan, laporan 4 pengelompokan + filter, config salah, simpan/jalankan/hapus + RLS, jurnal balik netral, anggaran vs realisasi + validasi, ekuitas = neraca, pinjaman bank/pemilik + sub-ledger + tenor habis).

*Keputusan W35 (penyusutan fiskal, 2026-12-15):*
- Migration `00031_w35_fiscal.sql`: `asset_fiscal_groups` (kode, umur tahun, tarif saldo menurun opsional) + `asset_fiscal_source` (sumber wajib), keduanya ber-RLS; kolom `fiscal_group`/`fiscal_method` di `fixed_assets`.
- **Tarif tidak ditanam** (PRD Pajak §2.4: jangan pakai tarif PMK 96/2009 tanpa verifikasi): perusahaan mengimpor kelompok dari lampiran resmi lewat `POST /api/assets/fiscal-groups/import` (mengganti semua; sumber wajib, tarif ≤ 100%, kode unik). Selama belum diimpor laporan kosong dan layar menampilkan peringatan. **Belum ada verifikasi tarif oleh konsultan**; statusnya hanya "ada sumber".
- Buku fiskal = **hitungan laporan, bukan jurnal**: memakai `deprSchedule` yang sama (bulanan sejak bulan mulai dipakai, nilai sisa 0, umur = tahun × 12; saldo menurun memakai tarif tahunan kelompok). Kelompok tanpa tarif saldo menurun hanya menerima garis lurus (`FISCAL_GROUP_INVALID`). Pelepasan menghentikan fiskal di bulan pelepasan, sama dengan komersial. Pendekatan bulanan ini **perkiraan** dari ketentuan tahunan (saldo menurun tahun pertama pro-rata); cocokkan dengan konsultan sebelum dipakai di SPT.
- `GET /api/assets/fiscal?year=`: per aset komersial vs fiskal tahun itu, selisih, akumulasi kedua buku, beda waktu (fiskal − komersial); total; jumlah aset tanpa kelompok. `PUT /api/assets/{id}/fiscal` (modul `purchase`/`edit`, boleh kapan saja karena tidak menyentuh buku besar). `GET /api/assets` kini memuat `fiscal_group`/`fiscal_method`. Layar `/purchase/assets/fiscal` (menu Pembelian).
- Uji `TestW35YearTotals` (pro-rata Juli, pelepasan) dan `TestW35Fiscal` (impor + validasi, penetapan kelompok, laporan SL vs SM, tahun berikut, tanpa jurnal, RLS).

*Keputusan W34 (aset tetap, 2026-12-15):*
- Migration `00030_w34_fixed_assets.sql`: `asset_settings` (4 akun: aset, akumulasi, beban penyusutan, laba/rugi pelepasan; modul `settings`), `fixed_assets`, `asset_depr_runs` (satu per masa), `asset_depreciation` (baris per aset per masa). Semua ber-RLS `NULLIF`. Jenis nomor baru `fixed_asset` (`FA`) dan `asset_disposal` (`DSP`).
- Penyusutan **komersial saja** (garis lurus; saldo menurun dengan tarif tahunan `rate_bp`). Bulan mulai dipakai dihitung **penuh**; bulan pelepasan **tidak** disusutkan. Garis lurus: sisa pembulatan masuk bulan terakhir sehingga total = biaya − nilai sisa. Saldo menurun tidak pernah di bawah nilai sisa; bulan terakhir menghabiskan sisa. Hitungan dalam sen di `deprSchedule` (fungsi murni).
- Satu jurnal **draf** per masa untuk semua aset (Dr beban penyusutan, Cr akumulasi). `POST /api/assets/depreciation {through}` memproses masa demi masa dalam satu transaksi, idempoten; menambah baris ke masa yang jurnalnya sudah diposting ditolak `ASSET_JOURNAL_POSTED`. Hanya run masa terakhir yang bisa dihapus (`ASSET_RUN_NOT_LAST`), dan hanya bila jurnal draf dan tak ada aset terlepas di dalamnya. Masa tertutup ditolak `PERIOD_CLOSED`.
- Perolehan dari tagihan **hanya membaca** tagihan: jurnal reklasifikasi draf Dr Aset tetap / Cr Beban pembelian bawaan. Batas kapitalisasi = debit akun beban bawaan pada jurnal tagihan − aset yang sudah dibuat dari tagihan itu (`ASSET_OVER_CAPITALIZED`; kunci advisory per tagihan). Aset dari tagihan tidak boleh ganti biaya/tanggal perolehan.
- Pelepasan: penyusutan harus tepat sampai bulan sebelum tanggal pelepasan (`ASSET_DEPR_PENDING` / `ASSET_DEPR_AFTER`). Jurnal draf: Dr akumulasi, Dr akun penerimaan (bila hasil > 0), Dr/Cr laba-rugi, Cr aset. Bisa dibatalkan selama jurnal draf; terposting terkunci. Edit/hapus aset hanya bila belum ada penyusutan dan belum dilepas (`ASSET_LOCKED`).
- Endpoint: `/api/assets` (GET/POST), `/api/assets/{id}` (PUT/DELETE), `/api/assets/settings`, `/api/assets/from-bill/{billId}` (GET pratinjau, POST), `/api/assets/{id}/dispose` (POST/DELETE), `/api/assets/depreciation` (GET/POST), `/api/assets/depreciation/{period}` (DELETE), `/api/assets/schedule?year=`, `/api/assets/register?as_of=`. Modul `purchase` (setelan: `settings`). Tidak ada `GET /api/assets/{id}`; daftar memuat semua kolom. CSV dibuat di klien.
- UI: `/purchase/assets` (menu Pembelian) dan blok "Jadikan aset tetap" di halaman tagihan. Uji `TestW34Schedule`, `TestW34Assets`; layar diuji di DB salinan (sudah dihapus).
- Belum: saldo awal akumulasi untuk aset lama (penyusutan selalu mulai dari bulan mulai dipakai), pemindahan antar cabang (FR-FA-03), perolehan dari tagihan valas/nota debit, penyusutan fiskal (W35). Jurnal draf yang dihapus dari menu Jurnal tertolak oleh FK (galat umum), sama seperti jurnal gaji.

*Keputusan W33 (bukti potong 1721-A1, 2026-12-15):*
- Migration `00029_w33_a1.sql`: tabel `payroll_a1_slips` ber-RLS; angka payroll disalin saat terbit (tidak bisa diubah), rincian bulanan di kolom `months jsonb`. Unik per karyawan+tahun dan per nomor. Nomor `A1/<tahun>/<urut>` (jenis dokumen `tax_1721a1`).
- Layak terbit hanya untuk karyawan yang punya run Desember; yang lain tampil di daftar "belum ada perhitungan Desember". Jurnal tidak disentuh.
- Endpoint (modul `purchase`): `GET /api/payroll/a1?year=` (view), `POST /api/payroll/a1` (create; tanpa `employee_id` = semua yang layak, yang sudah ada dilewati), `DELETE /api/payroll/a1/{id}` (delete; nomor tidak dipakai ulang). CSV dibuat di klien (`downloadCsv`), PDF = cetak browser (`window.print`); tidak ada endpoint ekspor/PDF server.
- Kunci: selama slip tahun itu ada, simpan ulang payroll tahun itu ditolak `PAYROLL_A1_ISSUED`; hapus slip dulu. Belum ada slip pengganti/pembetulan. Tata letak lembar belum dicocokkan dengan format resmi Coretax.
- Uji `TestW33A1`; layar diuji di DB salinan (sudah dihapus).

*Keputusan W32 (PPh 26 + kunci jurnal, 2026-12-14):*
- Migration `00028_w32_pph26.sql`: tabel `payroll_pph26` ber-RLS (tanggal, penerima, negara, bruto, tarif, PPh 26, jurnal).
- `payroll3.go`: `SavePPH26`/`PPH26List`/`DeletePPH26`. Tarif bawaan 20%, boleh tarif P3B lebih rendah, maksimal 20%. PPh 26 = tarif × bruto; jurnal draf bila akun gaji diisi (beban debit, utang PPh kredit, kas kredit).
- **Kunci jurnal**: `checkDraftJournal` menolak jurnal non-draf dengan `PAYROLL_JOURNAL_POSTED`. Simpan ulang gaji, hapus honorarium, dan hapus PPh 26 dicek sebelum data diubah, jadi jurnal terposting tidak pernah hilang tanpa jejak dan transaksi dibatalkan utuh.
- Endpoint `GET/POST /api/payroll/pph26`, `DELETE /api/payroll/pph26/{id}`; layar `/payroll` punya bagian PPh 26 dan pesan galat id/en.
- Uji `TestW32PPH26`: 50jt × 20% = 10jt (jurnal 50jt/10jt/40jt); tarif P3B 10% = 1jt; tarif 25% ditolak; hapus PPh 26 draf menghapus jurnal; setelah jurnal gaji dan PPh 26 diposting, simpan ulang dan hapus ditolak `PAYROLL_JOURNAL_POSTED` serta data lama utuh; RLS + viewer ditolak menulis.

*Keputusan W31 (honorarium + jurnal gaji, 2026-12-14):*
- **Verifikasi B/C**: 10 baris kunci kategori B dan C dicek ulang ke Lampiran PP 58/2023, PDF TER DJP, dan ringkasan RSM Indonesia. Semua cocok; jumlah baris B 40 dan C 41. Tidak ada perubahan data.
- Migration `00027_w31_honorarium_journal.sql`: tabel `payroll_settings` (3 akun, RLS), `payroll_honoraria` (RLS), dan `payroll_runs.journal_id`.
- **Honorarium** (`payroll2.go`): bukan pegawai DPP 50% bruto × Pasal 17; harian ≤450rb 0%, ≤2,5jt 0,5%, di atas 2,5jt 50% bruto × Pasal 17. Jurnal ikut dibuat bila akun gaji diisi. Hapus honorarium menghapus jurnalnya.
- **Jurnal gaji**: dibuat **draf** (bukan langsung posted) agar simpan ulang bisa menggantinya; posting lewat menu Jurnal. Baris: beban gaji debit, utang PPh 21 kredit, kas/bank kredit (bruto − PPh). DTP tidak menambah utang karena PPh 0.
- Endpoint: `GET/PUT /api/payroll/settings`, `GET/POST /api/payroll/honoraria`, `DELETE /api/payroll/honoraria/{id}`. Layar `/payroll` menampilkan setelan akun, form honorarium, dan catatan draf jurnal.
- Galat lama `PAYROLL_DECEMBER_TODO` (kode, i18n id/en) dihapus.
- Uji `TestW31HonorariumJournal`: jurnal gaji 5jt → 100rb PPh → kas 4,9jt; simpan ulang mengganti draf (tetap 1 jurnal); honorarium 10jt → DPP 5jt, PPh 250rb; harian 400rb/2,4jt/10jt → 0/12rb/250rb; hapus honorarium menghapus jurnal; RLS + viewer ditolak menulis. `go test ./...` hijau, `bun run check` 0 error, `bun run build` sukses.

*Keputusan W30 (Desember + verifikasi TER, 2026-12-14):*
- **Templat TER resmi**: 125 baris PP 58/2023 Lampiran (A 44, B 40, C 41) ditanam sebagai `terReferenceCSV`, sumber `PP 58/2023 Lampiran (PMK 168/2023), dicek 2026-12-14`. Angka dicek silang ke PDF DJP (`statis.pajak.go.id`, PMK 168/2023) dan dua ringkasan konsultan. `GET /api/payroll/ter/template` mengirim CSV yang bisa langsung diimpor.
- **Verifikasi**: `POST /api/payroll/ter/verify` membandingkan tabel perusahaan dengan referensi baris per baris (kategori, batas, tarif). Cocok → baris `payroll_ter_verifications` dicatat. Impor tabel baru menghapus verifikasi. `GET /api/payroll/ter/status` untuk lencana layar. Selisih maksimal 10 baris ditampilkan.
- Migration `00026_w30_pph21_december.sql`: kolom rincian setahun di `payroll_run_lines` (`annual_gross`, `biaya_jabatan`, `ptkp_amount`, `pkp`, `annual_tax`, `withheld`) + tabel verifikasi TER ber-RLS.
- **Desember**: PPh = PPh setahun (Pasal 17: 5/15/25/30/35%) − PPh dipotong Jan–Nov. Bruto setahun = jumlah baris run Jan–Nov + bruto Desember. Biaya jabatan 5% maks 6.000.000; PTKP per status (54jt s.d. 72jt); PKP dibulatkan ke bawah ribuan. Run Desember memakai `method='annual'`; DTP mencatat nilai setahun dan PPh 0.
- Batas atas TER kini **inklusif** (`gross <= max`), sama dengan tabel resmi; baris berikutnya mulai dari batas+1.
- Uji `TestW30December`: templat 125 baris; verifikasi cocok lalu gugur setelah satu tarif diubah; Januari 110jt → 27,5jt (TER A 25%); Desember D001 bruto 120jt → PKP 60jt, PPh setahun 3jt, dipotong 27,5jt, PPh Desember 0; D002 K/3 DTP 120jt → PKP 42jt, PPh 2,1jt ditanggung; Desember tanpa riwayat → PKP 0. `go test ./...` hijau, `bun run check` 0 error, `bun run build` sukses.

*Keputusan W29 (PPh 21 dasar, 2026-12-14):*
- Migration `00025_w29_pph21.sql`: `payroll_employees`, `payroll_ter_brackets`, `payroll_runs`, `payroll_run_lines` (semua RLS). Tidak ada perubahan jurnal; perhitungan PPh 21 masih lembar hitung.
- **Kategori TER dari PTKP**: TK/0, TK/1, K/0 → A; TK/2, TK/3, K/1, K/2 → B; K/3 → C. Tidak ada kolom kategori manual.
- **Tabel TER tidak ditanam di kode**: operator mengunggah angka resmi Lampiran PMK 168/2023 lewat `POST /api/payroll/ter/import` (`kategori,min,max,tarif`), impor mengganti seluruh tabel. Validasi: kategori A/B/C, min ≥ 0, max > min, tarif 0–100, rentang tidak tumpang tindih (`TER_OVERLAP`). Tarif di luar tabel → `TER_NOT_FOUND`.
- **Perhitungan Jan–Nov**: PPh 21 = bruto × tarif TER, dibulatkan ke sen. Karyawan DTP: PPh 21 = 0 dan `dtp_amount` menyimpan nilai yang ditanggung. Desember ditolak `PAYROLL_DECEMBER_TODO` (W30). Simpan ulang satu masa mengganti run lama; karyawan yang sudah dipakai tidak bisa dihapus (`conflict`).
- Izin memakai modul `purchase` (tidak menambah modul RBAC): view untuk baca, create untuk karyawan/run, edit untuk impor TER, delete untuk hapus karyawan.
- API: `GET/POST /api/payroll/employees`, `PUT/DELETE /api/payroll/employees/{id}`, `GET /api/payroll/ter`, `POST /api/payroll/ter/import`, `GET/POST /api/payroll/runs`, `GET /api/payroll/run?period=`. Layar `/payroll` (menu Pembelian) memuat tiga bagian: karyawan, tabel TER, dan hitung PPh 21 + riwayat.
- Uji `TestW29Payroll`: impor TER (A 0,5% / 1%, C 2%) dan tumpang tindih ditolak; karyawan TK/0 dan K/3 DTP; bruto 5.000.000 → PPh 25.000, bruto 10.000.000 DTP → PPh 0/DTP 200.000; simpan ulang 6.500.000 → 65.000; Desember, bruto di luar tabel, masa salah ditolak; kode ganda, PTKP/NPWP salah ditolak; karyawan terpakai tidak bisa dihapus; RLS dan viewer (baca boleh, tulis 403). `go test ./...` hijau, `bun run check` 0 error, `bun run build` sukses.
- Panduan pengguna menambah bagian 4.4 PPh 21 dan memperjelas baris rekap: rekap SPT (`/tax/spt`) untuk SPT, rekap pajak per kode PPh (`/reports/tax-recap`) tetap terpisah.

*Keputusan W28 (persiapan uji unggah, 2026-12-14):*
- **Uji unggah nyata tidak dikerjakan**: butuh akun Coretax perusahaan uji dan kredensial DJP. Tidak ada data produksi yang disentuh.
- `GET /api/tax/coretax/preflight?period=` (izin `sales/view`) memeriksa 5 hal: validasi faktur, validasi bukti potong, rekap SPT = buku besar (selisih akun pajak), setoran PPh = potongan, dan tidak ada hasil Coretax `rejected`. Hasil `ready` hanya benar bila semua hijau; templat versi ikut ditampilkan.
- Layar `/tax/coretax` menambah tombol **Kesiapan unggah** dengan daftar centang dan status.
- `docs/UJI-UNGGAH-CORETAX.md` memuat langkah uji manual (perusahaan uji, NSFP/NTPN asli, unggah faktur lalu bupot, impor hasil, cocokkan SPT, kriteria lulus, dan langkah bila gagal), plus batas yang belum bisa diuji dari sini (skema resmi DJP, Excel, konfirmasi penerimaan).
- Uji `TestW28Preflight`: kondisi bersih → `ready` dengan 5 periksa hijau; hasil bupot ditolak → tidak siap (periksa `hasil_ditolak` merah); tautan setoran dilepas → tidak siap; masa tidak sah ditolak. `go test ./...` hijau.

*Keputusan W27 (kalender, kepatuhan, UMKM, 2026-12-14):*
- Tanpa tabel baru: semua laporan dibaca dari dokumen pajak, jurnal `posted`, dan hasil Coretax. Jurnal tidak berubah.
- **Kalender** `GET /api/tax/calendar?year=` mengisi 12 masa. Jatuh tempo: PPN akhir bulan berikutnya; PPh 23/4(2) bayar tanggal 10 dan lapor tanggal 20 bulan berikutnya — **aturan ini masih perlu verifikasi P5** sebelum dipakai sebagai pengingat resmi. Status per masa: `empty` (tidak ada dokumen/slip/setoran), `attention` (PPh dipotong ≠ disetor, PPN disetor < kurang bayar, atau ada hasil Coretax ditolak), `ok` selainnya.
- **Kepatuhan** `GET /api/tax/compliance?period=`: faktur terbit tanpa hasil Coretax `accepted`, faktur ditolak, slip tanpa setoran, slip ditolak, selisih setoran; tiap temuan memuat jenis, nomor, dan masalah. Izin `sales/view`.
- **UMKM** `GET /api/tax/umkm?year=`: omzet = faktur penjualan dikurangi nota kredit yang jurnalnya posted per bulan; PPh final 0,5% dibulatkan ke sen; setoran `pph_final` dibandingkan per masa. Batas peringatan 4,8 miliar setahun hanya info, tidak mengubah perhitungan.
- Layar `/tax/calendar` (menu Penjualan): tabel jatuh tempo 12 masa (klik status → pindah masa), kartu dan daftar masalah kepatuhan, tabel UMKM + jumlah setahun.
- Uji `TestW27Compliance`: kalender 1 faktur/1 faktur masukan/1 slip, PPh 2,00 disetor, PPN 99,00 kurang bayar dan 110,00 disetor → status `ok`; bulan lain `empty`; kepatuhan bersih 0 temuan, lalu faktur ditolak → 1 temuan; UMKM omzet 1.000,00 → PPh 5,00, setoran 5,00 → selisih 0, nota kredit 100,00 → omzet 900,00/PPh 4,50; RLS dan tahun/masa tidak sah ditolak. `go test ./...` hijau, `bun run check` 0 error, `bun run build` sukses. Layar `/tax/calendar` dibuka di browser: 12 masa tampil dengan tanggal jatuh tempo, Desember "Perlu dicek" karena slip dilepas dari setoran, bagian kepatuhan dan UMKM terisi.

*Keputusan W26 (ekspor/impor Coretax, 2026-12-14):*
- Migration `00024_w26_coretax.sql`: `tax_coretax_results` (jenis `faktur|bupot`, masa, nomor dokumen, `ref_id`, status `accepted|rejected`, pesan, RLS). Satu baris per dokumen; impor ulang memperbarui baris.
- **Templat berversi**: `CoretaxTemplateVersion = "siak-coretax-2026.1"` ditulis di akar XML. Format XML mengikuti kolom inti Coretax (NSFP, tanggal, kode transaksi/status, NPWP, nama, DPP, DPP nilai lain, PPN, masa) dan bupot (nomor, tanggal, NPWP, nama, kode PPh, DPP, PPh, masa). Excel dan skema resmi DJP belum dipakai; uji unggah nyata di W28.
- **Validasi sebelum ekspor**: NSFP 17 digit (faktur), nomor tidak kosong (bupot), NPWP pihak 16 digit, nama tidak kosong, DPP > 0, pajak > 0. Satu masalah saja menggagalkan seluruh ekspor (`CORETAX_INVALID`) dan daftar masalah dikirim ke layar.
- API: `GET /api/tax/coretax/check`, `GET /api/tax/coretax/export` (JSON `{filename, content, template}`), `GET /api/tax/coretax/results`, `POST /api/tax/coretax/import` (`{kind, rows:[{number,status,message}]}`). Izin: baca/ekspor `sales/view`, impor `sales/edit`. Setiap ekspor dan impor dicatat di log aktivitas.
- Layar `/tax/coretax` (menu Penjualan): pilih masa dan jenis, Periksa, Unduh XML, tempel hasil unggah (`nomor,status,pesan` per baris), dan tabel hasil per dokumen.
- Tautan slip ↔ setoran diuji di browser (DB salinan + seed pembayaran ber-PPh): setoran 6,00 dengan slip 2,00 dicentang menyimpan `1 slip · 2,00` dan slip menjadi "Sudah disetor"; tombol Lepas mengembalikan `0 slip · 0,00` dan "Belum disetor".
- Uji `TestW26Coretax`: ekspor faktur memuat NSFP, nama dengan `&`/`<` ter-escape, PPN 110,00; ekspor bupot memuat nomor BP dan PPh 2,00; slip tanpa NPWP memblokir ekspor dengan 1 masalah; impor 1 diterima + 2 baris salah; impor ulang memperbarui status; viewer boleh baca/ekspor, impor ditolak 403. `go test ./...` hijau, `bun run check` 0 error, `bun run build` sukses.

*Keputusan W25 (rekap SPT, 2026-12-14):*
- `GET /api/tax/spt?period=YYYY-MM` (izin `sales/view`) mengembalikan A1 (keluaran normal, `status='issued'` + `status_code='00'`), A2 (pengganti, `status_code='01'`; faktur asli berstatus `replaced` tidak dihitung), B1 (masukan dikreditkan), B2 (kosong — model faktur masukan belum punya penanda pengganti), B3 (tidak dikreditkan). Masa keluaran dari `doc_date`, masa masukan dari kolom `period` (masa kredit).
- **PPN keluaran** = A1 + A2 − nota retur pada masa itu; **PPN masukan** = B1 + B2 (B3 tidak mengurangi); **kurang bayar** = keluaran − masukan. PPh: dipotong (slip) dan disetor (setoran non-PPN) + selisihnya.
- **Rekonsiliasi buku besar**: saldo jurnal `posted` pada akun PPN keluaran, PPN masukan, dan utang PPh (dari pengaturan penjualan/pembelian) dibandingkan dengan angka rekap; selisih bukan nol ditampilkan merah. B3 sengaja menghasilkan selisih PPN masukan sebesar PPN B3 (buku besar mencatat, rekap tidak mengkreditkan).
- Layar `/tax/spt` (menu Penjualan): pemilih masa, kartu keluaran/masukan/kurang bayar, tabel A1/A2/B1/B2/B3, kartu PPh, dan tabel rekonsiliasi. Belum ada ekspor (W26).
- Uji `TestW25SPT`: A1 2 faktur (132,00), A2 1 (55,00), retur 11,00 → keluaran 176,00; B1 11,00, B3 22,00 → masukan 11,00, kurang bayar 165,00; GL PPN keluaran selisih 0, PPN masukan selisih 22,00 (B3), PPh selisih 0; RLS dan masa tidak sah ditolak. `go test ./...` hijau, `bun run check` 0 error, `bun run build` sukses; layar `/tax/spt` dibuka di browser dan menampilkan semua bagian.

- `docs/PANDUAN-PENGGUNA.md` ditulis ulang: alur harian, penjualan/pembelian/persediaan/valas, pajak (profil, faktur keluaran + NSFP + pengganti/batal + nota retur, faktur masukan/B3, rekap), laporan, dan batasan.

**Gerbang R3a:** satu masa pajak (PPN + PPh 23/4(2)) diekspor dan **berhasil diunggah** di Coretax; rekap = buku besar; daftar verifikasi PRD Pajak §16 butir 1–4 dan 9 berstatus `verified`.

## 7. R3b — Pajak lanjut, aset, lain-lain (W29–37, 5 Jul – 29 Agu)

- [x] **W29–30** PPh 21: master karyawan pajak, TER (tabel dari Lampiran PMK 168/2023), Desember, DTP — selesai 2026-12-14.
- [x] **W31** Honorarium bukan pegawai/harian, setelan akun gaji, jurnal gaji draf — selesai 2026-12-14.
- [x] **W32** PPh 26 (bukan penduduk, tarif 20%/P3B) dan kunci jurnal payroll terposting — selesai 2026-12-14. 
- [x] **W33** Bukti potong PPh 21 1721-A1 (nomor urut, tanggal, cetak/PDF, CSV) — selesai 2026-12-15.
- [x] **W34** Aset tetap: daftar, penyusutan komersial, perolehan dari faktur, pelepasan, jadwal — selesai 2026-12-15.
- [x] **W35** Penyusutan fiskal (tarif PMK 72/2023 diimpor + sumber, **tidak ditanam**), laporan beda komersial-fiskal — selesai 2026-12-15.
- [x] **W36** Revaluasi valas (jurnal balik otomatis — sudah di W20), anggaran, pusat biaya/laba, laporan kustom; pemilik barang/konsinyasi (sudah di W17–18); hutang pembiayaan + laporan ekuitas (FR-EQ-03/04) — selesai 2026-12-15.
- [x] **W37** Pengerasan, uji beban, dokumentasi, rilis kandidat — selesai 2026-12-15 (lihat `docs/RILIS-KANDIDAT.md` untuk yang belum).
- [ ] **Belum dijadwalkan** (sisa baris lama): faktur pajak masukan impor (B1), ekspor (A1), penjualan ke pemungut (C), pembetulan skema *replace*, slip 1721-A1 pengganti. (PPh 26/P3B sudah selesai di W32.)

**Gerbang R3b:** setara Accurate dasar untuk UKM dagang/jasa PKP; aturan PPh 21, 26, dan penyusutan `verified`.

## 8. Beta tertutup (W33–40, 9 Agu – 3 Okt)

- [ ] 5–10 perusahaan nyata (P10), termasuk 1–2 konsultan multi-klien
- [ ] Kanal dukungan, pelacak bug, survei mingguan
- [ ] Ukur: waktu input faktur, selisih rekonsiliasi, kegagalan unggah Coretax, keluhan UX
- [ ] Perbaikan aturan pajak berdasarkan temuan konsultan
- [ ] Keputusan peluncuran umum + harga akhir (acuan pasar: paket dasar Rp333.000/bulan)

## 9. R4 — Ekstensi (setelah W36)

Urutan prioritas **[USULAN]**, tiap butir ±4–6 minggu:
1. ✅ API publik + webhook + portal developer (FR-API-01/02), endpoint jurnal dari sumber luar — lihat *Keputusan W37 (API)* di bawah
2. Impor mutasi bank + pencocokan otomatis; kas kecil
3. PJAP mitra (bila P9 menghasilkan mitra) dan validasi status NPWP/NIK
4. Koreksi fiskal + data SPT Tahunan Badan, e-Meterai
5. Aplikasi mobile pendamping
6. Add-on: payroll penuh, POS, manufaktur, proyek/RAB, integrasi ke sistem lain

## 10. Ketergantungan kritis

```
P1 SSO ─────────────► R0 ──► R1 ──► R2 ──► R3a ──► R3b ──► Beta ──► R4
P7 pembayaran ───────────────► R1(langganan)        ▲
P2 freecurrencyapi ──────────────────► R2 W19        │
P3 API kurs DJP (opsional) ──────────► R2 W19        │
P4+P5 konsultan & verifikasi aturan ─► R2 W20 ──────►┤ (gerbang R3a)
P6 templat Coretax ──────────────────────────► R3a W26
```

## 11. Risiko jadwal

| Risiko | Dampak | Mitigasi |
|---|---|---|
| Verifikasi aturan pajak (P4/P5) terlambat | R2/R3a tertunda | Mulai W4; kerjakan teknis dengan aturan `needs_review`, aktifkan setelah disetujui |
| Templat/skema Coretax berubah atau tak terdokumentasi (tidak ada XSD resmi) | Ekspor ditolak | Templat berversi, unduh ulang tiap rilis, uji unggah nyata di W28 |
| Tidak ada konsultan pajak | Tidak ada validasi hitung | Jadikan syarat gerbang R2; alternatif: pakai data uji dari konsultan klien beta |
| Lisensi provider kurs: paket gratis dilarang untuk komersial; ToS tak terbaca | Kurs akuntansi kosong / pelanggaran lisensi | Produksi di currencyapi.com berbayar (P2), adaptor, kurs manual, konfirmasi tertulis hak cache |
| Cakupan melebar (permintaan setara Accurate penuh) | Jadwal molor | Tolak butir di luar fase; R4 menampung |
| Hanya 1–2 pengembang, satu orang sakit/libur | Semua mundur | Gerbang bisa digeser; potong R3b (PPh 21, anggaran) dulu |
| Aturan pajak berubah di tengah jalan (PMK/PER baru) | Rework | `tax_rules` bertanggal; tinjau regulasi tiap akhir sprint |

## 12. Cara kerja

- **Sprint 2 minggu**, rilis ke staging tiap akhir sprint, demo ke pemilik produk.
- **Definisi selesai** tiap fitur: test invarian, i18n id/en, log aktivitas, RLS + test isolasi, dokumen diperbarui, tidak ada secret di repo.
- **Spec test** hitung manual (jurnal, PPN, PPh, kurs) disetujui akuntan/konsultan sebelum dianggap selesai.
- Perbarui `ROADMAP-SIAK.md` dan catat keputusan baru di PRD pada akhir sesi.

## 13. Langkah berikutnya (minggu ini)

1. [ ] Konfirmasi asumsi tim dan tanggal mulai (21 Des 2026)
2. [ ] Jalankan P1, P2, P3, P8 (pemilik produk)
3. [ ] Buat repo dan struktur `source/` (W1), mulai skeleton backend dan web
4. [ ] Rancang skema R0 (akun, organisasi, perusahaan, peran, audit) dan tinjau

*Keputusan W37 (API publik, webhook, jurnal sumber luar, 2026-12-15):*
- Migration `00033_w37_public_api.sql`: `api_keys`, `webhook_endpoints`, `webhook_deliveries` (tabel **direktori**, tanpa RLS: kunci dicari sebelum perusahaan diketahui dan worker lintas perusahaan; service selalu memfilter `company_id`), `external_journals` (ber-RLS, kunci `(company_id, source, ref)`).
- Auth API: header `X-Siak-Key`, `X-Siak-Timestamp` (±5 menit), `X-Siak-Signature` = HMAC-SHA256(rahasia, ts\nMETHOD\nRequestURI\nsha256(body)). Rahasia disimpan terenkripsi (`auth.Seal`), tampil sekali. Whitelist IP opsional per kunci (kosong = semua; IP/CIDR). Batas laju per kunci (memori, per instance). Scope: `journal:write`, `journal:read`.
- `GET /api/v1/company` (scope `master:read`): id dan nama perusahaan pemilik kunci (2026-12-16).
- `POST /api/v1/journals`: idempoten `(source, ref)`, selalu draf, akun lewat kode; `GET /api/v1/journals/{source}/{ref}` untuk status. Draf dari API bisa dihapus di aplikasi; `(source, ref)`-nya lepas sehingga bisa dikirim ulang (2026-12-15). Pengaturan: `/settings/api` (izin `settings`: lihat = view, ubah = approve).
- Webhook: peristiwa `journal.created|posted`, `invoice.created`, `payment.received`, `period.closed`, `ping`; dipicu dari `activity.Log` (satu tempat, outbox di transaksi yang sama). Worker 5 dtk, ulang 1m/5m/30m/2j/6j lalu `failed`; tanda tangan `X-Siak-Signature: t=,v1=`; URL wajib https dan sambungan ke IP internal diblokir (SSRF).
- W37b: tabel kunci/webhook kini **ber-RLS**; pencarian kunci dan worker lewat fungsi SECURITY DEFINER sempit (`api_key_lookup`, `api_key_touch`, `webhook_claim_due`, `webhook_finish`, migration `00034`). Batas laju lewat Redis (cadangan memori bila Redis gagal). Kunci API bertindak atas nama pembuat kunci (`Claims.Account`), izin dari scope (`Claims.Scopes`, dicek di `company.Do`; hapus/setujui tak pernah boleh). Scope: `journal:*`, `master:read`, `sales:read|write`; rute `/api/v1/{accounts,items,partners,invoices,receipts}` memakai handler ledger yang sama (`Handler.APIRoutes`).
- Batas yang diketahui: whitelist IP memakai `RemoteAddr` setelah `middleware.RealIP` → proxy di depan wajib menimpa `X-Forwarded-For`; tidak ada nonce (replay dalam 5 menit aman karena jurnal idempoten, tetapi POST faktur/pelunasan belum idempoten); API pembelian/stok belum ada.

*Keputusan W38 (laporan grup, 2026-12-15):*
- Laporan gabungan per pemilik barang: `GET /api/group/reports/owners` (penjualan, bagian pemilik/HPP, margin, nilai stok; pemilik sama antar perusahaan digabung lewat NPWP, atau nama). `sales.go` kini mengisi `stock_moves.amount_ref` untuk semua baris stok (bukan hanya titipan); penjualan barang milik sendiri **sebelum** perubahan ini tidak punya pendapatan tercatat di laporan itu.
- Filter perusahaan (`?companies=id,id`) pada laporan gabungan dan laporan pemilik. Laporan gabungan dibuka untuk semua anggota organisasi; perusahaan tanpa izin `reports:view` dilewati (daftar perusahaan di respons menunjukkan yang tergabung). Pemetaan/akun grup tetap owner/admin.
- `POST /api/group/auto-map`: memetakan akun yang belum terpetakan ke akun grup berkode dan kelas sama.
- Belum: manufaktur penuh. (Eliminasi antar perusahaan FR-CO-12: selesai, lihat *Keputusan W39*.)

*Keputusan W39 (eliminasi antar perusahaan FR-CO-12, 2026-12-15):*
- Penanda: kolom `partners.affiliate_company_id` (migration 00035) = pelanggan/pemasok yang merupakan perusahaan saudara; divalidasi satu organisasi dan bukan diri sendiri. Dipilih di layar mitra (badge "Afiliasi").
- Laporan gabungan: per pasangan penjual→pembeli yang keduanya ikut laporan, pendapatan penjual (jurnal faktur ke mitra afiliasi) dieliminasi terhadap beban pembeli (jurnal tagihan dari pemasok afiliasi), dan sisa piutang terhadap sisa hutang, sebesar min(kedua sisi). Baris eliminasi dipetakan ke akun grup lewat pemetaan akun yang ada dan ditampilkan terpisah; neraca saldo/laba rugi/neraca sudah setelah eliminasi dan tetap seimbang. Selisih kedua sisi tidak dieliminasi dan tampil sebagai peringatan.
- Batas (shortcut): pembelian yang dikapitalisasi (persediaan/aset) tidak dieliminasi dan laba belum terealisasi tidak dihitung; faktur valas dianggap sudah dalam IDR; eliminasi akun nominal memakai mutasi periode laporan saja (tanpa menggeser saldo laba tahun lalu). Kedua perusahaan harus menautkan mitra masing-masing agar terpasang.
- Test: `TestIntercompanyElimination` di `internal/group/group_test.go`.

*Keputusan UX jurnal (2026-12-15):*
- `companies.code` (migration `00041`): kode singkat untuk tampilan, tidak unik; perusahaan lama diisi inisial nama, perusahaan baru boleh mengisi sendiri (kosong = inisial). Diubah di `/settings/company` (izin `company.profile`: edit).
- `GET /api/journals` menerima `q` (nomor/keterangan), `from`, `to`. Formulir jurnal: F1 cari akun, panah kiri/kanan dan Enter antar sel, bersihkan tabel (bisa diurungkan).
- Semua pilihan akun memakai `AcctOptions.svelte`: seluruh bagan akun tampil, yang tidak boleh dipilih di kolom itu merah dan nonaktif. Formulir jurnal: panah atas/bawah dan Ctrl+Del (hapus baris).

*Keputusan Referensi API (2026-12-15):*
- Halaman Referensi API memuat seluruh 340 endpoint (publik `/api/v1`, aplikasi, operator, tanpa login), bukan hanya `/api/v1`. Kontraknya dibaca dari kode oleh `cmd/apidocs`, penjelasannya di `apidocs.text.ts` (id/en; ja/ko/zh memakai en). Cara memperbarui: `docs/DEV-ENV.md`.
- `/api/v1` tetap satu-satunya kontrak integrasi; endpoint aplikasi didokumentasikan dengan catatan bahwa bentuknya dapat berubah.

*Keputusan webhook lengkap (2026-12-15):*
- Peristiwa webhook mencakup jurnal (dibuat/diubah/dihapus/diposting/dibalik), periode, penjualan, pembelian, kas/bank, kurs, data master, persediaan, aset, modal/pinjaman, pajak, dan gaji (agregat). Peta: `webhookEvents` di `internal/activity/activity.go`; nama dan keterangan: `EVENT_GROUPS` di `apidocs.text.ts`; `bun test` gagal bila keduanya berbeda.
- Payload: `detail.id` = uuid objek (kecuali proses massal); jurnal asal API membawa `detail.source`/`detail.ref` di semua peristiwa. Jurnal draf dari penggajian/penyusutan kini juga tercatat di log (`journal.create|update|delete`).
- Penyempurnaan jurnal API (2026-12-16): `POST /api/v1/journals` menolak (422) jurnal baru yang tidak seimbang, kurang dari 2 baris, atau memakai akun nonaktif/grup, atau bertanggal di periode tertutup. `PUT` dan `DELETE /api/v1/journals/{source}/{ref}` mengganti/menghapus draf (terposting → 422 `JOURNAL_POSTED`). Peristiwa jurnal pembalik membawa `detail.reverses`, `reverses_source`, `reverses_ref`. Respons jurnal API memuat `date`, `total`, `lines`, `reversal_status`.
- Sengaja tidak ada: anggota/izin/kunci API, pengaturan, laporan tersimpan, honorarium/PPh 26/1721-A1 per orang, kurs yang diambil otomatis.

*Keputusan laporan operasional (2026-12-16):*
- Enam laporan baru di menu Laporan, hanya membaca, tanpa tabel baru (`reports_ops.go`): gaji & PPh 21, honorarium & PPh 26, laba per barang, bukti potong PPh, biaya, dan aset (memakai API aset yang ada). Kerangka layarnya `ReportPage.svelte`.
- Izin mengikuti modul datanya: gaji dan honorarium = `purchase.payroll`, bukti potong = `purchase.tax`, aset = `purchase.assets`; laba per barang = `reports.subledger`, biaya = `reports.financial`.
- Laba per barang: HPP dari `stock_moves`; baris tanpa HPP (jasa, barang tanpa stok) tidak masuk laba dan margin. Rekap biaya tidak memuat HPP.
- Buku besar di rekap SPT dan rekap PPN/PPh hanya menghitung pajak yang timbul (`taxBook`); setoran dan kompensasi dikenali dari bentuk jurnal, bukan tautan.
- Cetak: `dreams.css` menyembunyikan seluruh isi halaman saat cetak; dipulihkan di `app.css`, dan mode gelap dicetak dengan warna terang.
- Belum: rincian gaji (tunjangan, BPJS, potongan) karena payroll hanya menyimpan bruto; stok di bawah minimum (dilewati atas permintaan).

*Keputusan neraca dan laba rugi (2026-12-16):*
- Neraca dipisah lancar/tidak lancar dan jangka pendek/panjang (`statement.go`): aset tidak lancar = akun aset tetap dan kelompoknya; kewajiban jangka panjang = pokok pinjaman pembiayaan yang jatuh tempo lebih dari 12 bulan. Akun lain lancar kecuali ditandai `gl_accounts.noncurrent` (migration 00045; pada folder berlaku untuk isinya); akun berjadwal pinjaman tetap mengikuti jadwal.
- Laba rugi menampilkan laba usaha (`operating_profit`). Beban pajak penghasilan belum dipisah karena bagan akun belum punya bagiannya.
- Pembanding dan persen (FR-RP-02) dihitung di klien dengan memanggil endpoint yang sama dua kali. Isian baru di API v1 hanya tambahan. Lembarnya `StatementSheet.svelte`, penyusun baris `statement.ts`.

*Keputusan profil perusahaan dan saldo awal (2026-12-16):*
- Menu Saldo Awal dihapus dari Akuntansi; halaman `/opening` tetap ada dan dibuka dari Profil Perusahaan (atau tautan di Bagan Akun). Izinnya tetap `journal.opening`.
- `GET /api/company` memuat `created_at` (tanggal registrasi) dan `books_start` (awal periode akuntansi pertama) untuk kartu Informasi Awal.
- Saldo awal terkunci = jurnal pembuka sudah diposting. Bagan akun hanya bertanda terkunci untuk akun bawaan perusahaan grup.

*Keputusan lima bahasa (2026-12-16):*
- Kamus ja/ko/zh dilengkapi (397 teks per bahasa) dan bertipe lengkap, bukan lagi `Partial`. `i18n.test.ts` menolak kunci yang kurang dan teks yang ditulis langsung di halaman.
- Judul kolom unduhan CSV mengikuti bahasa aktif, kecuali 1721-A1 dan log aktivitas (nama kolom teknis).
- Belum lima bahasa: Referensi API (id/en), email sistem, dan kalimat hasil pemeriksaan pajak dari server (validasi Coretax, kepatuhan data).

*Keputusan daftar berkursor (2026-12-16):*
- Semua daftar dokumen (penjualan, pembelian, stok, pajak, bukti potong) memakai `listPage` (`ledger/page.go`): `limit` (bawaan dan maksimal 500) dan `cursor`, respons memuat `next_cursor`. Daftar baru wajib memakainya, bukan `LIMIT 500`.
- Daftar `/api/tax/*` yang tadinya larik polos kini objek (`docs`, `returns`, `serials`, `slips`, `payments`, `deposits`) supaya muat `next_cursor`. API publik `/api/v1` hanya bertambah isian.
- Pilihan di layar disaring server, bukan dari daftar terbaru: `only=open` (belum lunas), `only=untaxed` (belum punya faktur pajak/nota retur/pajak masukan), `status=available` (nomor seri).
- Kartu stok: saldo akhir dihitung dari seluruh mutasi rentang; baris berhalaman.
- Web: `paged()` + `More.svelte`.

*Keputusan data master dan Idempotency-Key (2026-12-16):*
- Pelanggan, pemasok, dan barang berhalaman (`q`, `active`, `id`, `track`, `limit`, `cursor`). Pilihan di layar memakai `MasterSelect.svelte` (50 teratas, sisanya dicari di server); jangan memuat seluruh mitra/barang ke `<select>`.
- `GET /api/v1/partners` dan `/items` tanpa `limit`/`cursor` tetap mengembalikan semuanya (kontrak lama API publik).
- Bagan akun sengaja tetap dimuat utuh: pohonnya dibutuhkan lengkap dan jumlahnya tidak tumbuh bersama transaksi (5.000 akun = 4 ms di database).
- NFR-05: header `Idempotency-Key` di semua POST pembukuan (`company/idempotency.go`). Kunci diklaim di transaksi tulis pertama `company.Do`, jadi dokumen baru otomatis terlindungi selama lewat `Do` dan rute yang memakai middleware `Idempotent`. Berlaku 7 hari per perusahaan dan akun.
- Web mengirim kunci otomatis di `api()`: kunci dipertahankan selama hasilnya belum pasti (jaringan putus, 5xx), dibuang setelah ada jawaban pasti.

*Keputusan tampilan laporan (2026-12-16):*
- Jurnal umum, neraca saldo, buku besar, arus kas, dan rekap PPN/PPh memakai lembar resmi `ReportSheet.svelte` (kop, tanda tangan, tanggal cetak, nomor halaman). Laporan berhalaman memuat semua sisa data dulu (`loadAll`) sebelum cetak/CSV.
- Neraca saldo dua sisi debit/kredit per kelas (`trial.ts`); nama akun membuka buku besarnya. Buku besar tanpa akun terpilih menampilkan ringkasan semua akun.
- API bertambah isian: buku besar `journal_id`, `contra` (akun lawan, nilai terbesar dulu), `total_debit`, `total_credit`; rekap pajak `months` per masa.
- Pengelompokan arus kas (mengganti aturan W7, berlaku juga untuk `/api/v1/reports/cash-flow`): investasi = aset tidak lancar menurut neraca (`longTerm`) dan seluruh jurnal pelepasan aset tetap; pendanaan = ekuitas, pinjaman pembiayaan/pemilik, dan kewajiban berpenanda tidak lancar; selain itu operasi. Jurnal saldo awal menjadi kas awal, bukan arus kas. Batas: aset tetap yang dibeli lewat tagihan dibayar melalui utang usaha, jadi tampil di operasi.

*Keputusan hak akses perangkat (2026-12-17):*
- `company_members.platforms` (desktop, web, mobile; bawaan semua) diatur per anggota di halaman Anggota. Berlaku per perusahaan; login ditolak bila tidak satu pun perusahaan akun itu boleh dari perangkat tersebut. Pemilik tidak bisa dibatasi.
- Perangkat dibaca dari User-Agent (`rbac.WithPlatform`): pembatas kebijakan, bukan pengaman terhadap pengguna yang memalsukan User-Agent. Kunci API tidak terpengaruh.
- Pemeriksaan keanggotaan baru yang tidak lewat `company.Do` wajib ikut menyaring `platforms`.

*Keputusan sesi habis karena tidak ada aktivitas (2026-12-22):*
- Lamanya diatur tiap akun di Profil (`accounts.idle_minutes`, 5–480 menit, bawaan 15); satu hitungan untuk semua jendela dan tab; sisa waktu tampil di bilah bawah.
- `accounts.idle_action`: `lock` (bawaan; lanjut dengan PIN atau keluar) atau `logout`, dipilih di Profil. `lock` tanpa PIN = keluar.
- Ditegakkan di peramban, bukan di server: refresh token tetap 30 hari.

*Keputusan alur tutup periode (2026-12-22):*
- `accounting_periods`: `open` → `submitted` → `closed`, dengan `review_step` 0–3 (pendapatan, pengeluaran, kas/bank). Periode `submitted` sudah menolak jurnal. Semua pemeriksaan ada di `ledger/period_close.go`; wizard hanya tampilannya.
- Pengaju tidak boleh menyetujui sendiri, kecuali tidak ada anggota lain yang punya izin `settings:approve`.
- Persetujuan memposting jurnal penutup bulanan: Laba Tahun Berjalan (D) ke Laba Ditahan (K). Akun nominal tidak dinolkan, jadi laba yang belum ditutup = akun nominal + akun `current_earnings` (`earningsAccounts`); neraca, perubahan ekuitas, dan penutup tahun memakai rumus itu. Buka kembali membalik jurnalnya.
- Akun kas/bank wajib punya pernyataan per akhir periode; selisih boleh bila dijelaskan di catatan.
- Jurnal `kind = adjustment` tampil di kolom penyesuaian neraca lajur. Jurnal penutup tahun diposting sebelum bulan terakhir diajukan.
- Rekening koran diunggah sebagai CSV memakai format per rekening; belum ada koneksi langsung ke bank.

*Keputusan whitelabel (2026-12-22):*
- Satu merek untuk seluruh instalasi (`app_brand`, tepat satu baris), bukan per organisasi: halaman login tampil sebelum pelanggan diketahui. Diatur operator platform di `/settings/whitelabel`; tercatat di audit operator.
- Isinya nama aplikasi, logo, favicon, warna utama, dan teks login. Kosong = bawaan. Nama juga dipakai di email dan MFA (`brand.Name`); nama pengirim email tetap dari `MAIL_FROM`.
- Gambar diubah menjadi PNG di peramban (SVG tidak pernah disimpan). Skala warna diturunkan dari satu warna di `app.css` (`:root[data-brand]`); warna grafik tidak ikut.

*Keputusan whitelabel lanjutan (2026-12-22):*
- Kop dokumen per perusahaan (`company_letterheads`, RLS): logo, alamat, kontak, penanda tangan. Diubah dengan izin `company.profile:edit`, dibaca semua anggota karena dipakai saat mencetak. Komponen `Letterhead.svelte` dipakai faktur, tagihan, dan semua halaman laporan yang punya tombol cetak.
- Gambar tanda tangan hanya tercetak di faktur penjualan dan nota kredit. Laporan hanya memuat nama penanda tangan. Formulir 1721-A1 tidak memakai kop.
- `app_brand` bertambah: sembunyikan tombol Eraya/Google (hanya tampilan; mematikannya lewat `SSO_ISSUER`), sembunyikan tautan Referensi API, kontak bantuan, dan latar login.
- Domain dan alamat email klien diatur di server (`WEB_BASE_URL`, `MAIL_FROM`, `SMTP_*`). Pembagian paket dasar/premium belum ditegakkan di aplikasi.

*Keputusan mode on-premise (2026-12-22):*
- `PAYMENT_PROVIDER=off` mematikan langganan untuk satu instalasi: `checkPlanLimit` tidak membatasi, rute `/api/billing` tidak didaftarkan, dan izin `settings.billing` dibuang dari `/api/me/permissions` sehingga menunya hilang. Bawaan tetap `sandbox`.
- Diatur di `.env` server, bukan di panel. Ini bukan lisensi: klien yang memegang server bisa mengubahnya sendiri.

*Keputusan tingkat akses platform (2026-12-22):*
- `platform_operators.level`: `super`, `platform` (bawaan, termasuk operator lama), `org` (terikat `organization_id`). Super mengangkat dan mencabut platform/org; platform hanya org; org tidak bisa mengangkat. Diatur di `/operator`, tercatat di audit.
- Super user hanya dibuat dan dicabut lewat SQL pemilik: RLS di `platform_operators` menolak `siak_app` menambah atau menghapus baris `super`.
- `org` hanya melihat, menangguhkan, dan mengaktifkan perusahaan di organisasinya, tidak bisa membuka penangguhan oleh platform (`companies.suspended_by_org`), dan gugur begitu akunnya keluar dari organisasi. Rute untuk seluruh instalasi dijaga `requireWhole`; `IsOperator` tidak mencakup `org`.
- Tidak ada tingkat yang membuka isi pembukuan tanpa keanggotaan perusahaan; super user memakai akses dukungan di bawah.

*Keputusan akses dukungan (2026-12-22):*
- `company/support.go`: super user masuk ke perusahaan mana pun sebagai `admin` sementara (`company_members.support_until`, 2 jam) dengan alasan wajib. Tidak perlu persetujuan klien, tetapi selalu terlihat: email ke pemilik, pita di aplikasi (7 hari), log aktivitas perusahaan, dan audit operator.
- Batas waktu ditegakkan RLS di `company_members`: baris yang lewat waktu, atau yang super user-nya dicabut, tidak terlihat oleh aplikasi. Penambahan anggota baru wajib memanggil `purge_support` lebih dulu agar tidak bentrok dengan baris tersembunyi.
- `rbac.SupportDenied` melarang perubahan anggota, peran, kunci API, dan webhook supaya akses sementara tidak bisa dijadikan tetap.
- Hanya masuk, keluar, dan perubahan data yang dicatat; membuka halaman tidak dicatat satu per satu.

*Keputusan login lewat Eraya HR (2026-12-23):*
- `SSO_PROVIDER=hr` menjadikan Eraya HR pengelola sandi. Sandi dan MFA lokal dihapus pada login SSO yang membuktikan tautan; pemilik perusahaan dan semua `platform_operators` tetap punya sandi lokal agar tidak terkunci bila HR mati.
- Penghapusan dicatat di log server, bukan `activity_log`: log itu per perusahaan, sedangkan akun bisa ada di banyak perusahaan.
- Tanpa env itu tidak ada perubahan perilaku. Langkah dan pembatalan: `docs/PERALIHAN-LOGIN-HR.md`.
