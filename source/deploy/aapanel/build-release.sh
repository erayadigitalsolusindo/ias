#!/usr/bin/env bash
# Build rilis DI SERVER: ~/ias-src -> ~/release.tar.gz (siak-api + web). Salin ke ~ lalu jalankan.
set -euo pipefail
export PATH=/opt/node26/bin:/usr/local/go/bin:$HOME/.bun/bin:$PATH
SRC=$HOME/ias-src/source
OUT=$(mktemp -d); trap 'rm -rf "$OUT"' EXIT

[ "$(uname -m)" = x86_64 ] || { echo "GAGAL: server bukan x86_64"; exit 1; }
echo "==> alat"; go version; bun --version

echo "==> 1/3 build API (Go; migrasi ikut ter-embed)"
( cd "$SRC/backend" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o "$OUT/siak-api" ./cmd/api )

echo "==> 2/3 build web (SvelteKit SPA)"
( cd "$SRC/web" && bun install --frozen-lockfile && bun run build )
mkdir -p "$OUT/web" && cp -r "$SRC/web/build/." "$OUT/web/"
# Fallback SPA (Apache) ikut tiap rilis: update.sh memakai rsync --delete, jadi .htaccess buatan tangan/panel akan terhapus.
cp /www/wwwroot/ias/deploy/aapanel/apache-web-rewrite.conf "$OUT/web/.htaccess"

echo "==> 3/3 cek isi dan kemas"
for f in siak-api web/index.html web/.htaccess; do [ -e "$OUT/$f" ] || { echo "GAGAL: $f tidak ada"; exit 1; }; done
tar -czf "$HOME/release.tar.gz" -C "$OUT" .
ls -lh "$HOME/release.tar.gz"; echo "SELESAI"
