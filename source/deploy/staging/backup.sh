#!/bin/sh
# Sidecar backup, tiap 24 jam: (1) pg_dump -Fc, (2) base backup fisik untuk PITR bersama arsip WAL (/wal, diisi postgres),
# (3) unggah ke luar host bila BACKUP_UPLOAD_CMD diisi (dijalankan lewat sh -c dengan $FILE = berkas dump; contoh di README).
# Retensi BACKUP_KEEP_DAYS. Uji pulih dump: scripts/restore-test.ps1 (dev) atau pg_restore manual (README).
set -e
export PGPASSWORD="$POSTGRES_PASSWORD"
[ -n "$BACKUP_UPLOAD_CMD" ] && apk add --no-cache rclone >/dev/null
keep="${BACKUP_KEEP_DAYS:-14}"
while true; do
  ts=$(date +%Y%m%d-%H%M%S)
  f="/backups/siak-$ts.dump"
  pg_dump -h postgres -U siak -Fc -f "$f.tmp" siak && mv "$f.tmp" "$f" && echo "backup ok $f"
  b="/backups/base-$ts"
  pg_basebackup -h postgres -U siak -D "$b" -Ft -z -X none && echo "basebackup ok $b"
  if [ -n "$BACKUP_UPLOAD_CMD" ]; then
    FILE="$f" sh -c "$BACKUP_UPLOAD_CMD" && echo "upload ok $f" || echo "UPLOAD GAGAL $f"
  fi
  find /backups -maxdepth 1 \( -name 'siak-*.dump' -o -name 'base-*' \) -mtime +"$keep" -exec rm -rf {} +
  find /wal -type f -mtime +"$keep" -delete
  sleep 86400
done
