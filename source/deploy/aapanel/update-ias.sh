#!/usr/bin/env bash
# Satu perintah update: ambil kode -> build -> backup -> pasang -> restart -> cek kesehatan.
# Jalankan sebagai user biasa (sudo diminta di tahap pemasangan). Lihat DEPLOY-AAPANEL.md langkah 10.
set -euo pipefail
cd "$HOME/ias-src"
git pull --ff-only
echo "==> kode sekarang:"; git log --oneline -1
"$HOME/build-release.sh"
sudo env RESTART_CMD='systemctl restart siak-api' \
  bash /www/wwwroot/ias/deploy/aapanel/update.sh "$HOME/release.tar.gz"
