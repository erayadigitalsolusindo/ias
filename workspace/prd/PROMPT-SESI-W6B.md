Kamu melanjutkan proyek **SIAK Accounting** (akuntansi & pajak online untuk UKM Indonesia, produk mandiri). Folder kerja: `D:\Coding\apps\eraya_accounting`. Bahasa komunikasi: Indonesia; identifier kode: Inggris.

Sesi ini = **sisa W6 (Operasional)** yang butuh akses/keputusan pemilik produk. W6 inti sudah selesai; jangan dikerjakan ulang.

## Baca dulu (urut)
1. `AGENTS.md`, `docs/AKUN-DEV.md`, `docs/DEV-ENV.md`
2. `workspace/prd/ROADMAP-SIAK.md` — blok W6 ("Keputusan W6", "Ditambahkan setelahnya", "Sisa")
3. `source/deploy/staging/` (compose, Caddyfile, `backup.sh`, `monitor.sh`, `README.md`), `scripts/backup.ps1`, `scripts/restore-test.ps1`, `source/backend/cmd/api/main.go`

## Sudah ada (teruji lokal)
Panel operator + penangguhan, `/healthz` + `/readyz`, backup `pg_dump` + base backup + arsip WAL, unggah backup via `BACKUP_UPLOAD_CMD` (diuji ke remote rclone lokal), monitor `/readyz` + webhook, peringatan webhook bila migration gagal, artefak staging yang lolos `docker compose up` lokal.

## Tugas (tanyakan dulu ke pengguna data yang dibutuhkan; jangan menebak host/kredensial)
1. **Latihan PITR** di stack staging lokal: buat data, ambil base backup, buat perubahan, catat waktu, hancurkan data, pulihkan ke titik waktu (`restore_command` dari `/wal`, `recovery_target_time`); verifikasi jumlah baris dan RLS. Tulis prosedur langkah demi langkah + skrip `scripts/pitr-test.ps1`, catat RTO terukur.
2. **Unggah ke luar host**: konfirmasi penyedia (S3/R2/SFTP) dan kredensial dari pengguna (disimpan hanya di `.env.staging`, git-ignored; jangan dicetak). Uji unggah nyata, termasuk base backup dan WAL (perluas `backup.sh`; WAL via `archive_command` ke luar host atau sinkron berkala). Uji pulih dari salinan luar host.
3. **Deploy staging nyata** (hanya setelah pengguna memberi host, akses SSH/registry, DNS, dan konfirmasi eksplisit): ikuti `source/deploy/staging/README.md`; periksa `/readyz` dari dalam, TLS Caddy, cookie `siak_rt` Path=/api/auth, operator pertama lewat SQL pemilik. Sebelum aksi apa pun ke host luar, sebutkan perintahnya dan minta persetujuan.
4. **Klien OIDC produksi (P1)**: daftarkan klien "SIAK Accounting" di SSO produksi dengan redirect `https://accounting.erayadigital.co.id/auth/eraya/callback` — dilakukan pemilik produk/di repo `sso_eraya` (jangan diubah, hanya baca); kamu menyiapkan daftar nilai yang harus diisi di `.env.staging` dan menguji login Eraya end-to-end setelah klien ada.
5. **Alert nyata**: arahkan `ALERT_WEBHOOK_URL` ke kanal sungguhan; uji peringatan gagal/pulih dan migration gagal (simulasikan migration rusak di DB sementara).
6. Perbarui roadmap (centang sisa W6), `docs/AKUN-DEV.md`/README staging, dan catat keputusan baru.

**Di luar lingkup:** laporan dan kas/bank (W7–8, lihat `PROMPT-SESI-W7.md`), langganan berbayar (W9), fitur akuntansi baru.

## Cara kerja
- Gunakan daftar tugas; verifikasi dengan perintah sungguhan dan laporkan apa adanya (gagal/di-skip/belum diuji). Test integrasi butuh `TEST_DATABASE_URL`/`TEST_DATABASE_OWNER_URL` (di-SKIP bila tak ada: jangan klaim hijau).
- Server dev :8083/:5203 milik pengguna: jangan dihentikan. Hentikan hanya proses/container yang kamu mulai; hapus stack uji (`down -v`) dan file env sementara setelahnya.
- Jangan commit/push kecuali diminta (repo belum git). Jangan sentuh `aciraba_newgen`/`sso_eraya` selain membaca. Jangan cetak secret (`.env`, `SECRET_KEY`, `SSO_CLIENT_SECRET`, kredensial penyedia).
