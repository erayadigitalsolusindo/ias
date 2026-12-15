#!/usr/bin/env bash
# Jalankan sebagai root:  bash update.sh /path/release.tar.gz
# Urutan: backup DB -> ganti binary -> ganti web -> restart (API menjalankan migrasi sendiri saat start) -> cek /readyz.
set -euo pipefail
BASE=/www/wwwroot/ias
RELEASE=${1:?pakai: update.sh /path/release.tar.gz}
RESTART_CMD=${RESTART_CMD:-systemctl restart siak-api}
APP_USER=${APP_USER:-www}
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
tar -xzf "$RELEASE" -C "$tmp"

echo "==> 1/4 backup database"
mkdir -p "$BASE/backups"
docker exec siak_postgres pg_dump -U siak -Fc siak > "$BASE/backups/pre-update-$(date +%F-%H%M%S).dump"

echo "==> 2/4 ganti binary"
[ -f "$BASE/api/siak-api" ] && cp "$BASE/api/siak-api" "$BASE/api/siak-api.prev"
install -m 755 -o "$APP_USER" -g "$APP_USER" "$tmp/siak-api" "$BASE/api/siak-api.new"
mv "$BASE/api/siak-api.new" "$BASE/api/siak-api"

echo "==> 3/4 ganti web"
rsync -a --delete "$tmp/web/" "$BASE/web/"
chown -R "$APP_USER:$APP_USER" "$BASE/web"

echo "==> 4/4 restart API (migrasi otomatis)"
$RESTART_CMD
for i in $(seq 1 20); do
  curl -fsS http://127.0.0.1:8083/readyz >/dev/null 2>&1 && { echo "OK (readyz sehat)"; exit 0; }
  sleep 2
done
echo "PERINGATAN: /readyz tidak sehat dalam 40 dtk. Cek: journalctl -u siak-api -n 50 (normal pada pemasangan pertama sebelum service dibuat)"; exit 1
