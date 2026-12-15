#!/usr/bin/env bash
# Cron harian (aaPanel → Cron → Shell Script, mis. 02:30):  bash /www/wwwroot/ias/deploy/aapanel/backup.sh
# Salin juga ke LUAR VPS (rclone / Cloud Storage aaPanel): backup di disk yang sama tidak menolong bila VPS hilang.
set -euo pipefail
D=/www/wwwroot/ias/backups; mkdir -p "$D"
docker exec siak_postgres pg_dump -U siak -Fc siak > "$D/db-$(date +%F).dump"
find "$D" -name 'db-*.dump' -mtime +14 -delete
find "$D" -name 'pre-update-*.dump' -mtime +30 -delete
