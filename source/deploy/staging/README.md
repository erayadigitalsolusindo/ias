# Staging SIAK Accounting

Artefak untuk `accounting.erayadigital.co.id` (atau subdomain staging). **Belum dideploy**; sudah diuji `docker compose up` lokal (web :8088 → API, migration otomatis, `/readyz` sehat, backup berjalan).

1. `copy source/deploy/staging/.env.staging.example source/deploy/staging/.env.staging`, isi semua nilai (sandi acak, `SECRET_KEY` = `openssl rand -base64 32`, `SSO_*` untuk klien OIDC produksi, `SITE_ADDRESS` = nama host untuk TLS otomatis Caddy, `WEB_BASE_URL`/`SSO_REDIRECT_URI` memakai host yang sama).
2. Dari root repo: `docker compose --env-file source/deploy/staging/.env.staging -f source/deploy/staging/docker-compose.staging.yml up -d --build`.
3. Migration dijalankan API sebagai pemilik sebelum melayani (`/readyz` baru hijau setelah migration terbaru terpasang).
4. Klien OIDC produksi: nilai yang harus didaftarkan dan diisi ada di [OIDC-PRODUKSI.md](OIDC-PRODUKSI.md).
5. Satu origin: Caddy meneruskan `/api/*`, `/auth/eraya/*`, `/healthz` ke API; sisanya SPA. `/readyz` tidak dibuka publik (jatuh ke SPA); pantau dari dalam jaringan compose (`docker exec ... wget -qO- http://127.0.0.1:8083/readyz`).
6. Operator pertama: `docker exec -i siak-staging-postgres-1 psql -U siak -d siak -c "INSERT INTO platform_operators SELECT id FROM accounts WHERE lower(email) = lower('<email>')"`. Cabut: `DELETE FROM platform_operators WHERE ...`.

## Backup, WAL, pulih
- Sidecar `backup` tiap 24 jam: `pg_dump -Fc` (`siak-*.dump`) **dan** base backup fisik (`base-*/base.tar.gz`); PostgreSQL mengarsipkan WAL ke volume `wal` (`archive_mode=on`). Dump = pulih logis; base backup + WAL = pulih ke titik waktu (PITR; RPO hitungan menit selama volume `wal` selamat). Retensi `BACKUP_KEEP_DAYS` (14).
- **Di luar host:** isi `BACKUP_UPLOAD_CMD` (dijalankan `sh -c`, `$FILE` = dump), mis. `rclone copy "$$FILE" offsite:siak-backups` dengan env `RCLONE_CONFIG_OFFSITE_*` sesuai penyedia (tambahkan di bagian `environment` service `backup`). Diuji lokal dengan remote `local`; **belum diuji ke S3/SFTP sungguhan**. Base backup dan WAL belum ikut terunggah: salin volume `wal`/`backups` ke luar host juga bila PITR dipakai.
- **Pantauan:** service `monitor` memeriksa `/readyz` tiap 30 dtk dan mengirim ke `ALERT_WEBHOOK_URL` saat gagal/pulih (diuji: peringatan "GAGAL" terkirim ke log saat API dimatikan). API juga mengirim peringatan webhook bila migration gagal saat start.
- Pulih dump: `pg_restore -U siak -d <db_baru> --exit-on-error file.dump`. Uji pulih dev: `powershell -File scripts/restore-test.ps1`.
- **PITR sudah dilatih** 2026-12-14 di stack terpisah (`scripts/pitr-test.ps1`): base backup + `restore_command` dari `/wal` + `recovery_target_time`; hasil 1.000+500 jurnal pulih, 500 jurnal setelah target tidak ikut, RLS utuh, **RTO 2 detik** pada DB uji kecil. Prosedur manual + catatan: [PITR.md](PITR.md). Latihan di host staging sungguhan belum dilakukan.
- Migration ulang setelah pulih ke titik waktu (atau untuk DB baru): `DATABASE_OWNER_URL=<dsn pemilik> go run ./cmd/migrate` dari `source/backend`.
- Pengukuran (DB dev kecil): backup + pulih dump + verifikasi ±6 detik.
