# IAS production (Docker, satu server dengan Eraya HR)

Lapisan di atas compose staging: database, WAL/PITR, backup, dan monitor memakai berkas di `../staging`; HTTPS ditangani gateway bersama di repo HR.
Panduan lengkap server, urutan pasang, dan update: `eraya_hr/source/deploy/production/README.md`.

```bash
cp .env.example .env && chmod 600 .env && nano .env     # COMPOSE_FILE sudah menunjuk kedua berkas compose
docker compose up -d --build --wait
```
Jaringan `eraya_proxy` dibuat oleh gateway, jadi nyalakan gateway dulu. Backup dan PITR: `../staging/README.md` dan `../staging/PITR.md` (nama proyek di sini `ias-prod`).
