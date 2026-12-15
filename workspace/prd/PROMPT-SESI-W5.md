Kamu melanjutkan proyek **SIAK Accounting**: software akuntansi & pajak online untuk UKM Indonesia (produk mandiri, setara Accurate Online). Folder kerja: `D:\Coding\apps\eraya_accounting`. Bahasa komunikasi: Indonesia; identifier kode: Inggris.

## Baca dulu (urut)
1. `AGENTS.md` (peta dokumen, keputusan terkunci, konvensi — wajib dipatuhi)
2. `docs/AKUN-DEV.md` (cara menjalankan + apa yang bisa dilihat) dan `docs/DEV-ENV.md`
3. `workspace/prd/ROADMAP-SIAK.md` — tugasmu = **W5**; baca juga blok "Keputusan W4" dan "Langkah berikutnya"
4. `workspace/prd/PRD-SIAK-Accounting.md` §7.2 (FR-GL-02, FR-GL-03, FR-GL-05), §8 (NFR), Lampiran A
5. Kode W4 yang kamu perluas: `source/backend/internal/ledger/` (`rules.go`, `journals.go`, `periods.go`, `accounts.go`, `http.go`, `service_test.go`), `internal/period/`, migration `00004_ledger.sql`, web `routes/journals`, `routes/settings/periods`, `lib/permissions.svelte.ts`, `lib/money.ts`

## Keadaan saat ini (W1–W4 selesai, semua teruji)
- Ada: login dua jalur, perusahaan/peran/izin, log aktivitas, layout sidebar, COA + templat, periode bulanan (status `open|closed` ada di `accounting_periods`, belum ada UI/aksi tutup), jurnal manual draf → posting, nomor `JU/<tahun>/<urut>` (`doc_sequences`, kolom `prefix` ada tetapi belum bisa diatur dari UI).
- Pola wajib: `company.Service.Do(ctx, claims, modul, aksi, fn)`; tabel baru ber-`company_id` + RLS dengan `NULLIF(current_setting('app.company_id', true), '')::uuid`; `activity.Log` di tx yang sama; uang = `ledger.Money` (int64 sen, JSON string desimal, SQL `$n::numeric` / `(x*100)::bigint`); error domain berupa kode (`JOURNAL_UNBALANCED` dst., HTTP 422, kunci i18n `err.<KODE>`).
- Posted immutable dijaga policy RLS di `journals`/`journal_lines`: INSERT hanya draf; UPDATE/DELETE hanya baris draf. Catatan: `FOR UPDATE` hanya melihat baris draf, jadi baca status dulu (lihat `lockDraft`).
- Pitfall yang sudah kena: query ke `roles`/`role_permissions` di luar `db.WithCompany` mengembalikan kosong (RLS). Import web `#lib/...`; teks UI hanya lewat `src/lib/i18n` (id sumber, en wajib sama kuncinya); file i18n berakhir baris CRLF, pertahankan.

## Keputusan yang sudah dikunci (jangan diperdebatkan ulang)
- Semua keputusan di `AGENTS.md` dan blok "Keputusan W4" di roadmap.
- Jurnal posted **tidak pernah diubah/dihapus**; koreksi hanya lewat jurnal balik (jurnal baru, tertaut ke asal).
- Aturan bisnis di service Go, bukan trigger; satu use-case = satu transaksi; efek samping setelah commit.

## Tugas sesi ini: W5 — Periode & jurnal lanjutan
1. **Tutup buku / buka kembali** (FR-GL-02): aksi tutup & buka per periode (urut: tutup hanya bila periode sebelumnya sudah tertutup atau tidak ada; buka kembali hanya periode terakhir yang tertutup — nyatakan aturanmu di test). Izin baru yang eksplisit untuk buka kembali (mis. modul `journal` aksi `approve` tidak cukup: tambahkan modul/aksi khusus di `rbac` atau pakai `settings.approve`, putuskan dan catat), alasan wajib untuk buka kembali, `activity.Log` keduanya. Tutup ditolak bila masih ada **draf** jurnal bertanggal di periode itu (`PERIOD_HAS_DRAFTS`). UI di `/settings/periods`: tombol tutup/buka per baris.
2. **Jurnal balik**: dari jurnal posted, buat draf baru dengan debit/kredit tertukar, tanggal dipilih pengguna (default hari ini), `memo` merujuk nomor asal, kolom tertaut (`reverses_id`, unik: satu jurnal hanya boleh dibalik sekali — `JOURNAL_ALREADY_REVERSED`). Tombol di halaman jurnal posted; izin `journal.create`.
3. **Templat jurnal**: tabel templat (nama, memo, baris akun + sisi, nominal opsional) bertenant; buat dari form atau "simpan sebagai templat"; "pakai templat" membuka form jurnal baru terisi. Izin `journal` (create/edit/delete).
4. **Posting massal**: pilih beberapa draf di daftar jurnal → posting semua; **tiap jurnal transaksi sendiri**, hasil per jurnal (berhasil/gagal + kode error) dikembalikan; tidak berhenti di kegagalan pertama. Batasi jumlah per permintaan (mis. 100). Izin `journal.approve`.
5. **Saldo awal** (FR-GL-05): jurnal pembuka bertipe `opening` (kolom `kind` di `journals`: `general|opening|reversal`) yang seimbang, satu per perusahaan per tahun buku, hanya boleh di periode pertama tahun buku, lewat halaman khusus (isi saldo per akun buku, tampilkan selisih; akun ekuitas penyeimbang disediakan pengguna). Bukan kolom saldo di akun.
6. **Prefix nomor dokumen**: UI + endpoint kecil mengatur prefix jurnal (validasi: huruf/angka/`-`, maks 10) — hanya memengaruhi nomor berikutnya.
7. **Validasi periode diperkuat**: pastikan tidak ada jalur (update, posting massal, jurnal balik) yang menembus periode tertutup; tes tiap jalur.
8. **Test**: unit test aturan murni (urutan tutup/buka, draf menghalangi tutup, balik dua kali, saldo awal tidak seimbang/di luar periode pertama); integrasi lewat `siak_app` (RLS tabel baru dua perusahaan, izin: tanpa izin buka kembali ditolak, posting massal sebagian gagal tetap memposting yang valid, jurnal balik menukar sisi dengan benar, posted tetap tak bisa diubah via SQL langsung). Test integrasi di-SKIP bila `TEST_DATABASE_URL` tak ada — **jangan menyatakan hijau tanpa env itu**. Pakai awalan email unik per paket test (test antar-paket berjalan paralel pada DB yang sama).
9. CI lokal (`scripts/ci.ps1`) hijau; i18n id/en lengkap; uji alur di browser (tutup periode → posting ditolak `PERIOD_CLOSED` → buka kembali → posting lolos; jurnal balik; posting massal; saldo awal).

**Di luar lingkup:** laporan (buku besar, neraca saldo, laba rugi, neraca) dan kas/bank (W7–8); panel operator/staging/backup (W6); penjualan/pembelian; pajak; kurs; COA grup organisasi.

## Cara kerja
- Gunakan daftar tugas; kerjakan berurutan; verifikasi dengan build/test sungguhan dan laporkan hasil apa adanya (termasuk yang gagal/di-skip/belum diuji).
- Muat env test sebelum `go test` (lihat `docs/AKUN-DEV.md`); DB dev dan Docker sudah ada (`siak-postgres-1`, port 5440). Server dev di :8083/:5203 mungkin milik pengguna: jangan dihentikan; untuk uji browser jalankan API/Vite sendiri di port lain (mis. 8084/5204 dengan konfigurasi Vite sementara, hapus setelahnya) dan hentikan hanya proses yang kamu mulai.
- Jangan commit/push kecuali diminta. Repo ini belum git; tanyakan sebelum `git init`.
- Jangan menyentuh `D:\Coding\apps\aciraba_newgen` dan `D:\Coding\apps\sso_eraya` selain membaca.
- **Jangan mencetak secret ke chat/log/commit** (`.env`, `SSO_CLIENT_SECRET`, `SECRET_KEY`).
- Akhir sesi: perbarui centang W5 di `workspace/prd/ROADMAP-SIAK.md`, tambah petunjuk "apa yang kini bisa dilihat" di `docs/AKUN-DEV.md`, tulis keputusan baru dan langkah berikutnya (W6 operasional, lalu W7–8 laporan), dan buat `PROMPT-SESI-W6.md`.
