Kamu melanjutkan proyek **SIAK Accounting** (produk akuntansi & pajak online untuk UKM Indonesia, mandiri). Folder kerja: `D:\Coding\apps\eraya_accounting`. Bahasa komunikasi: Indonesia; identifier kode: Inggris.

## Baca dulu (urut)
1. `AGENTS.md` (keputusan terkunci + konvensi — wajib), `docs/AKUN-DEV.md`, `docs/DEV-ENV.md`
2. `workspace/prd/ROADMAP-SIAK.md` — tugasmu = **W7–8 (Laporan & kas/bank)**; baca "Keputusan W4/W5/W6"
3. `workspace/prd/PRD-SIAK-Accounting.md` §7 (FR-GL laporan, FR-BK kas/bank), §8 NFR, Lampiran A
4. Kode: `source/backend/internal/ledger/` (money.go, journals.go, extras.go, periods.go, accounts.go, http.go, tests), migration `00004`–`00006`, web `routes/journals`, `routes/opening`, `lib/money.ts`, `lib/permissions.svelte.ts`

## Keadaan saat ini (W1–W6 selesai)
Ada: login dua jalur, multi-perusahaan + RLS, izin, log aktivitas, COA, periode (tutup/buka), jurnal (draf → posting, balik, templat, massal, saldo awal `kind=opening`), prefix nomor, panel operator + penangguhan, `/readyz`, backup + uji pulih, artefak staging. Tidak ada kolom saldo di akun: **saldo selalu diturunkan dari `journal_lines` jurnal posted** (jurnal posted immutable).
Pola wajib: `company.Service.Do(ctx, claims, modul, aksi, fn)`; tabel baru ber-`company_id` + RLS `NULLIF(current_setting('app.company_id', true), '')::uuid`; `activity.Log` di tx yang sama; uang = `ledger.Money` (int64 sen; SQL `(x*100)::bigint`); error domain berupa kode (HTTP 422, i18n `err.<KODE>`, daftar di `domainErrs`). Test integrasi butuh `TEST_DATABASE_URL`/`TEST_DATABASE_OWNER_URL` (di-SKIP bila tak ada: jangan klaim hijau). Email test unik per paket. i18n: `id.ts` (LF, sumber) dan `en.ts` (CRLF) wajib sama kuncinya; import web `#lib/...`.
Pitfall: baca `roles`/`role_permissions` di luar `db.WithCompany` kosong (RLS); `FOR UPDATE` hanya melihat baris draf pada `journals`.

## Tugas sesi ini: W7–8
1. **Buku besar** per akun (rentang tanggal, saldo awal periode + mutasi + saldo berjalan, paginasi keyset, hanya jurnal posted; saldo awal dari jurnal `opening` ikut terhitung), **jurnal umum** (laporan), **neraca saldo** (harus seimbang; kolom awal/mutasi/akhir).
2. **Laba rugi** (pendapatan − HPP − beban ± lain-lain), **neraca** (aset = kewajiban + ekuitas, laba berjalan masuk ekuitas), **arus kas** metode langsung dari akun `is_cash_bank`. Satu fungsi saldo bersama; uji identitas akuntansi dengan data acak (properti: Σdebit=Σkredit, neraca seimbang).
3. **Kas/bank**: halaman penerimaan, pengeluaran, transfer antar akun kas/bank — menghasilkan jurnal posted lewat aturan service yang sama (nomor, periode tertutup ditolak), saldo per akun kas/bank; aktifkan langkah onboarding `bank` (`availableSteps` di company service). Izin modul `banking`.
4. **Rekonsiliasi bank manual**: tandai baris jurnal akun bank sebagai cocok, saldo rekening koran vs saldo buku, selisih; riwayat.
5. **Ekspor** PDF dan Excel semua laporan (putuskan pustaka dengan prinsip dependensi seminimal mungkin; catat keputusan).
6. **Dasbor**: kas, laba bulan ini (kartu di beranda).
7. **Performa**: indeks untuk laporan; `EXPLAIN ANALYZE` sebagai `siak_app` pada data uji besar (≥1 juta baris `journal_lines`) — jangan menyatakan cepat tanpa angka.
8. **Test**: unit (aritmetika laporan, aturan transfer/rekonsiliasi), integrasi lewat `siak_app` (RLS tabel baru dua perusahaan, izin `reports`/`banking`, laporan tak menyertakan draf, periode tertutup menolak transaksi kas/bank), spec hitung manual untuk disetujui akuntan. CI lokal (`scripts/ci.ps1`) hijau dengan env test dimuat; i18n lengkap; uji alur di browser.

**Di luar lingkup:** impor Excel/CSV dan langganan (W9); pengerasan/tutup tahun (W10); penjualan/pembelian; pajak; kurs.

## Cara kerja
- Gunakan daftar tugas; kerjakan berurutan; verifikasi dengan build/test sungguhan dan laporkan apa adanya (gagal/di-skip/belum diuji).
- Muat env test sebelum `go test`. DB dev/Docker sudah ada (`siak-postgres-1`, :5440). Server dev :8083/:5203 milik pengguna: jangan dihentikan; untuk uji browser jalankan API/Vite di port lain (mis. 8084/5204 + konfigurasi Vite sementara, hapus setelahnya), hentikan hanya proses yang kamu mulai.
- Jangan commit/push kecuali diminta (repo belum git; tanyakan sebelum `git init`). Jangan sentuh `aciraba_newgen`/`sso_eraya` selain membaca. Jangan cetak secret.
- Akhir sesi: perbarui centang W7–8 di roadmap, petunjuk "apa yang kini bisa dilihat" di `docs/AKUN-DEV.md`, keputusan baru + langkah berikutnya (W9 impor & langganan), dan buat `PROMPT-SESI-W8.md` bila W7–8 dipecah, atau `PROMPT-SESI-W9.md`.
