# PITR (pulih ke titik waktu) — prosedur & hasil latihan

> Latihan dijalankan **2026-12-14** di stack PostgreSQL terpisah di komputer dev (bukan host staging).
> Skrip: `scripts/pitr-test.ps1`. Data uji: 1.010 jurnal awal (perusahaan 1: 1.000, perusahaan 2: 10), 500 jurnal setelah base backup, 500 jurnal setelah waktu target.

## Prasyarat
- PostgreSQL 16 dengan `wal_level=replica`, `archive_mode=on`, `archive_command` menulis ke direktori WAL (di staging: volume `wal`).
- Base backup harian (`pg_basebackup -Ft -z`) dari sidecar `backup` (bukan `pg_dump`: dump tidak bisa PITR).
- WAL **dan** base backup harus selamat. Selama keduanya di host yang sama, PITR tidak menolong saat host hilang — salin ke luar host (lihat `README.md`, tugas unggah luar host).

## Menjalankan latihan (otomatis)
```powershell
powershell -File scripts/pitr-test.ps1
```
Skrip membuat container `siak-pitr-pg` (port 127.0.0.1:5499) + volume `siak-pitr-pg-*`, menjalankan migration sebagai pemilik lewat `go run ./cmd/migrate`, lalu: data awal → base backup → perubahan → catat waktu target → perubahan terlarang → `DROP SCHEMA ... CASCADE` → pulih → verifikasi → hapus container dan volume. Container dev (`siak-postgres-1`) tidak disentuh.

## Prosedur manual di staging (host sungguhan)
1. **Base backup** (sudah otomatis tiap 24 jam): `/backups/base-<ts>/base.tar.gz`; WAL terarsip ke volume `wal`.
2. **Hentikan API** agar tidak ada tulis baru: `docker compose ... stop api web monitor` (postgres tetap jalan atau ikut berhenti; yang penting PGDATA lama tidak dipakai lagi).
3. **Kosongkan PGDATA**: buat volume baru atau `find /var/lib/postgresql/data -mindepth 1 -delete` di container bantu.
4. **Ekstrak base backup**: `tar -xzf base.tar.gz -C <PGDATA>`, lalu `chown -R 70:70 <PGDATA>` (uid `postgres` di image alpine).
5. **Pasang recovery** di `<PGDATA>/postgresql.auto.conf`:
   ```
   restore_command = 'cp /wal/%f %p'
   recovery_target_time = '2026-12-14 07:17:49.098267+00'
   recovery_target_action = 'promote'
   ```
   lalu `touch <PGDATA>/recovery.signal`.
6. **Nyalakan PostgreSQL.** Pantau log: `starting point-in-time recovery`, `recovery stopping before ... commit`, `database system is ready to accept connections`.
7. **Verifikasi** sebelum API dinyalakan:
   ```sql
   SELECT pg_is_in_recovery();                         -- harus f (sudah promote)
   SELECT count(*) FROM journals;                      -- sama dengan hitungan pada waktu target
   SELECT set_config('app.company_id','<uuid>',false);
   SELECT count(*) FROM journals;                      -- sebagai siak_app: hanya baris perusahaan itu
   ```
8. **Nyalakan API**; `docker exec ... wget -qO- http://127.0.0.1:8083/readyz` harus hijau. Periksa `docker exec ... psql -c "SELECT version_id FROM goose_db_version ORDER BY version_id DESC LIMIT 1"` (skema sesuai migration terakhir sebelum titik waktu; bila perlu jalankan `cmd/migrate`).
9. Catat hasil (waktu target, waktu selesai, jumlah baris) di log insiden.

## Hasil latihan 2026-12-14
| Langkah | Hasil |
|---|---|
| Base backup (`pg_basebackup -Ft -z`) | OK, ±25 detik (DB kecil) |
| WAL setelah perubahan terarsip | OK (`pg_stat_archiver.archived_count` naik setelah `pg_switch_wal`) |
| Target waktu | `2026-12-14 07:17:49.098267+00` (UTC) |
| Pemulihan | batch-A (1.000) + batch-B (500) kembali; batch-C (500) tidak ikut |
| RLS | tanpa konteks `siak_app` melihat 0 jurnal; dengan konteks perusahaan 1 melihat 1.500; perusahaan 2 melihat 10 |
| RLS aktif | semua tabel ber-`company_id` ber-RLS (kecuali direktori) |
| **RTO terukur** | **2 detik** (ekstrak base backup → start → promote → verifikasi), DB uji ±2 ribu baris |
| RPO | sejak WAL terakhir terarsip; di staging ±beberapa detik–1 menit bila arsip berjalan, bukan 24 jam |

Catatan: RTO ini hanya untuk data kecil dan disk lokal. Di staging dengan base backup lebih besar, RTO ≈ (waktu ekstrak + start + replay WAL + verifikasi). RPO bergantung pada `archive_command` yang berjalan (arsip gagal = WAL menumpuk di `pg_wal`, bukan hilang, asalkan `PGDATA` selamat).

## Belum diuji
- PITR dari salinan **di luar host** (WAL/base backup belum diunggah ke penyedia).
- PITR di host staging sungguhan.
