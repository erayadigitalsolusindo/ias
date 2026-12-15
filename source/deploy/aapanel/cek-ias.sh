#!/usr/bin/env bash
# Cek kesehatan SIAK dalam satu layar. Ubah DOMAIN sesuai situs Anda.
DOMAIN=${DOMAIN:-ias.erayadigital.co.id}
ok(){ echo "  [OK]       $*"; }; bad(){ echo "  [MASALAH]  $*"; }
r=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 http://127.0.0.1:8083/readyz || true)
[ "$r" = 200 ] && ok "readyz 200" || bad "readyz $r"
systemctl is-active --quiet siak-api && ok "service siak-api aktif" || bad "service siak-api mati"
for u in "https://$DOMAIN/login" "https://$DOMAIN/healthz"; do
  c=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "$u" || true); [ "$c" = 200 ] && ok "$u $c" || bad "$u $c"
done
for n in siak_postgres siak_redis; do
  s=$(sudo docker inspect -f '{{.State.Health.Status}}' $n 2>/dev/null || echo tidak-ada); [ "$s" = healthy ] && ok "$n $s" || bad "$n $s"
done
last=$(ls -t /www/wwwroot/ias/backups/db-*.dump 2>/dev/null | head -1)
if [ -z "$last" ]; then bad "belum ada backup harian"; else
  age=$(( ( $(date +%s) - $(stat -c %Y "$last") ) / 3600 )); [ "$age" -le 30 ] && ok "backup $age jam lalu" || bad "backup $age jam lalu"; fi
p=$(df --output=pcent /www | tail -1 | tr -dc 0-9); [ "$p" -lt 85 ] && ok "disk ${p}%" || bad "disk ${p}%"
n=$(sudo journalctl -u siak-api --since '1 hour ago' -p err --no-pager -q | wc -l); [ "$n" -eq 0 ] && ok "tanpa error 1 jam terakhir" || bad "$n baris error (journalctl -u siak-api -p err -n 20)"
