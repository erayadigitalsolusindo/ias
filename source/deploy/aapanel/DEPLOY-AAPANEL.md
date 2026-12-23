# Deploy SIAK Accounting di aaPanel (VPS sendiri)

Pola sama dengan ARUS (`aciraba_newgen/source/deploy/aapanel`): build **di server**, satu perintah update (`~/update-ias.sh`).
Bedanya: SIAK **satu domain** (web + API satu origin, cookie `siak_rt` Path=/api/auth) dan **migrasi ter-embed di binary API** (jalan otomatis saat start), jadi tidak perlu `goose`.

```
Browser ──► (Cloudflare opsional) ──► Apache aaPanel (80/443)   ias.erayadigital.co.id
                                        ├─ /api/ /auth/eraya/ /healthz → 127.0.0.1:8083 (program Go, systemd)
                                        │                                 ├─ 127.0.0.1:5441 PostgreSQL 16 (Docker)
                                        │                                 └─ 127.0.0.1:6391 Redis 7 (Docker)
                                        └─ selain itu → berkas statis /www/wwwroot/ias/web (SPA)
```
Port sengaja beda dari ARUS (5433/6380/8080) supaya bisa serumah di VPS yang sama. Ganti `ias.erayadigital.co.id` di bawah dengan domain Anda.

## 0. Prasyarat
- DNS: record `ias` → IP server. Bila lewat Cloudflare: SSL/TLS **Full (strict)**, bukan Flexible (cookie `Secure` → login berputar).
- aaPanel: **Docker** terpasang; situs `ias.erayadigital.co.id` dibuat di Website (PHP: *pure static*), SSL Let's Encrypt aktif + Force HTTPS.
- Server: `git`, `rsync`. Firewall: hanya 80, 443, SSH, port panel. **Jangan buka 5441/6391/8083.**
- SMTP aktif (verifikasi email & undangan).
- (Opsional) Klien OIDC Eraya SSO produksi: lihat `source/deploy/staging/OIDC-PRODUKSI.md`.

## 1. Folder dan kode
```bash
sudo mkdir -p /www/wwwroot/ias/{api,web,deploy,backups}
sudo chown -R www:www /www/wwwroot/ias/{api,web}

git clone --depth 1 -b main https://github.com/erayadigitalsolusindo/ias.git ~/ias-src
sudo cp -r ~/ias-src/source/deploy/. /www/wwwroot/ias/deploy/
ls /www/wwwroot/ias/deploy        # harus ada: aapanel  initdb  staging
```
Repo privat: *Username* = akun GitHub, *Password* = **Personal Access Token** fine-grained (repo ini saja, **Contents: Read-only**). Agar tidak ditanya tiap update: `git config --global credential.helper store` lalu `git pull` sekali.

## 2. PostgreSQL + Redis (Docker)
```bash
cd /www/wwwroot/ias/deploy/aapanel
sudo cp .env.example .env && sudo nano .env      # tiap password: openssl rand -hex 24
sudo chmod 600 .env
sudo docker compose --env-file .env up -d
sudo docker ps                                    # siak_postgres & siak_redis (healthy)
sudo ss -tlnp | grep -E '5441|6391'               # harus 127.0.0.1, bukan 0.0.0.0
```
Pakai password **hex** agar aman di URL koneksi. `SIAK_APP_PASSWORD` hanya terbaca saat volume pertama dibuat; mengubahnya kemudian: `ALTER ROLE siak_app PASSWORD '…'`.

## 3. Konfigurasi API (`api/.env`)
```bash
sudo bash <<'EOF'
set -euo pipefail
D=/www/wwwroot/ias
get() { grep -E "^$1=" "$D/deploy/aapanel/.env" | head -1 | cut -d= -f2-; }
grep -q ganti "$D/deploy/aapanel/.env" && { echo "STOP: deploy/aapanel/.env masih berisi password contoh"; exit 1; }
[ -e "$D/api/.env" ] && { echo "STOP: api/.env sudah ada, tidak ditimpa"; exit 1; }
cp "$D/deploy/aapanel/env.production.example" "$D/api/.env"
sed -i \
  -e "s|GANTI_APP_PASSWORD|$(get SIAK_APP_PASSWORD)|" \
  -e "s|GANTI_OWNER_PASSWORD|$(get POSTGRES_PASSWORD)|" \
  -e "s|GANTI_REDIS_PASSWORD|$(get REDIS_PASSWORD)|" \
  -e "s|^SECRET_KEY=.*|SECRET_KEY=$(openssl rand -base64 32)|" \
  "$D/api/.env"
chmod 600 "$D/api/.env"; chown www:www "$D/api/.env"
echo "api/.env dibuat"
EOF
sudo nano /www/wwwroot/ias/api/.env     # isi WEB_BASE_URL, SMTP_ADDR, MAIL_FROM, SSO_*, SSO_REDIRECT_URI
```
- **Simpan `SECRET_KEY` di password manager**; jangan diganti setelah live (rahasia TOTP jadi tak terbaca).
- `sudo grep -c GANTI /www/wwwroot/ias/api/.env` harus `0`.
- `WEB_BASE_URL` harus persis `https://ias.erayadigital.co.id` (tanpa slash akhir); `SSO_REDIRECT_URI` = host yang sama + `/auth/eraya/callback`.
- **Di balik Cloudflare** (awan oranye): isi `TRUSTED_PROXIES` dengan rentang IP Cloudflare, lalu restart API. Tanpa ini API mengira IP Cloudflare sebagai IP pengguna: daftar IP pada kunci API menolak pengguna yang sah, dan pembatas laju dipakai bersama. Tanpa Cloudflare, biarkan kosong.
  ```bash
  { curl -fsS https://www.cloudflare.com/ips-v4; echo; curl -fsS https://www.cloudflare.com/ips-v6; } | grep . | paste -sd,
  ```

## 4. Alat build di server (sekali, terisolasi)
`go.mod` mewajibkan **Go ≥ 1.27.4**. Go ke `/usr/local/go`, Node ke `/opt/node26`, Bun ke `~/.bun` — Node/PHP sistem untuk situs lain **tidak diganti**.
```bash
# Go — ambil tautan + SHA256 dari https://go.dev/dl/ (pilih linux-amd64, versi ≥ 1.27.4)
cd /tmp
curl -fLO https://go.dev/dl/go1.27.4.linux-amd64.tar.gz
echo "<SHA256_DARI_go.dev/dl>  go1.27.4.linux-amd64.tar.gz" | sha256sum -c -
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.27.4.linux-amd64.tar.gz
/usr/local/go/bin/go version && rm go1.27.4.linux-amd64.tar.gz

# Node 26 (Vite 8 / SvelteKit 3) — dicek lewat SHASUMS256.txt
BASE=https://nodejs.org/dist/latest-v26.x
curl -fsSO $BASE/SHASUMS256.txt
F=$(grep -o 'node-v26[0-9.]*-linux-x64\.tar\.xz' SHASUMS256.txt | head -1)
curl -fsSO $BASE/$F
grep " $F\$" SHASUMS256.txt | sha256sum -c -
sudo mkdir -p /opt/node26 && sudo tar -xJf $F -C /opt/node26 --strip-components=1
/opt/node26/bin/node -v && rm -f $F SHASUMS256.txt

# Bun (web memakai bun.lock)
curl -fsSL https://bun.sh/install | bash
```
Kedua pemeriksaan hash harus `OK`; bila tidak, jangan dipasang.

## 5. Skrip build, update, dan cek
Salin ke home user admin (bukan dijalankan dari repo, supaya `git pull` tidak mengubah skrip yang sedang berjalan):
```bash
cp ~/ias-src/source/deploy/aapanel/{build-release,update-ias,cek-ias}.sh ~/
chmod +x ~/build-release.sh ~/update-ias.sh ~/cek-ias.sh
```
Bila skrip itu berubah di repo, salin ulang dengan perintah yang sama. (`update.sh` dan `backup.sh` dibaca langsung dari `/www/wwwroot/ias/deploy/aapanel/`; segarkan dengan `sudo cp -r ~/ias-src/source/deploy/. /www/wwwroot/ias/deploy/` — **jangan** menimpa `.env`; berkas itu git-ignored sehingga tidak ikut tertimpa.)

## 6. Rilis pertama dan service API
Restart dilewati pada rilis pertama karena service belum ada:
```bash
~/build-release.sh                                  # menghasilkan ~/release.tar.gz (beberapa menit)
sudo env RESTART_CMD=true bash /www/wwwroot/ias/deploy/aapanel/update.sh ~/release.tar.gz
```
Di akhir muncul `PERINGATAN: /readyz tidak sehat`; itu wajar. Lalu daftarkan API sebagai service **systemd**:
```bash
sudo cp ~/ias-src/source/deploy/aapanel/siak-api.service /etc/systemd/system/siak-api.service
sudo systemctl daemon-reload
sudo systemctl enable --now siak-api
sleep 5; curl -s http://127.0.0.1:8083/readyz; echo ; curl -s http://127.0.0.1:8083/healthz; echo
```
Log: `sudo journalctl -u siak-api -n 50 --no-pager`. Saat start pertama API membuat seluruh skema (migrasi) — beri beberapa detik.

## 7. Situs di aaPanel (Apache)
Server ini memakai **Apache** (sama seperti ARUS). Website → Add site → `ias.erayadigital.co.id` (PHP: *Pure static*, root `/www/wwwroot/ias/web`), lalu di Settings:
1. **SSL**: Let's Encrypt + Force HTTPS. Di balik Cloudflare: mode **Full (strict)**; bila validasi gagal, matikan proxy oranye sementara.
2. **Site directory** → `/www/wwwroot/ias/web`. **Matikan "Anti-cross-site attack"** (`open_basedir`): bila menyala aaPanel menaruh `.user.ini` terkunci dan `rsync --delete` di `update.sh` gagal.
3. **Config** → tempel isi `apache-site.conf` di dalam `<VirtualHost *:443>`.
4. **URL rewrite**: tidak perlu diisi. `build-release.sh` membawa `apache-web-rewrite.conf` sebagai `web/.htaccess` di setiap rilis (jadi tidak hilang oleh `rsync --delete`).

Uji:
```bash
curl -s https://ias.erayadigital.co.id/healthz; echo
curl -sI https://ias.erayadigital.co.id/journals | head -3     # 200, bukan 404 (fallback SPA)
```
Lalu buka `https://ias.erayadigital.co.id/login`.

*Bila aaPanel Anda memakai Nginx:* tempel `nginx-site.conf` di Config situs (jangan bersama fitur Reverse proxy aaPanel).

## 8. Operator platform pertama
Daftar akun lewat web (atau Eraya SSO), verifikasi email, lalu jadikan operator:
```bash
sudo docker exec -i siak_postgres psql -U siak -d siak -c "INSERT INTO platform_operators SELECT id FROM accounts WHERE lower(email) = lower('<email-anda>')"
```
Cabut: `DELETE FROM platform_operators WHERE …`.

**Super user** (di atas semua operator; bisa mengangkat dan mencabut akses platform dari panel Operator) hanya bisa dibuat dari server:
```bash
sudo docker exec -i siak_postgres psql -U siak -d siak -c "INSERT INTO platform_operators (account_id, level) SELECT id, 'super' FROM accounts WHERE lower(email) = lower('<email-anda>') ON CONFLICT (account_id) DO UPDATE SET level = 'super', organization_id = NULL"
```
Hasilnya harus `INSERT 0 1`; `INSERT 0 0` berarti emailnya belum terdaftar.

| Tingkat | Cakupan | Bisa mengangkat dan mencabut |
|---|---|---|
| `super` | seluruh instalasi | platform dan pengelola organisasi |
| `platform` (operator yang sudah ada) | seluruh instalasi | pengelola organisasi |
| `org` | perusahaan di satu organisasi: melihat, menangguhkan, mengaktifkan | tidak ada |

**Akses dukungan (khusus super user):** Operator → Perusahaan → **Masuk**, isi alasan. Super user menjadi admin sementara di perusahaan itu selama 2 jam, tanpa kata sandi klien. Pemilik mendapat email, semua anggota melihat pita pemberitahuan, dan masuk, keluar, serta setiap perubahan tercatat di Log Aktivitas klien. Klien bisa menghentikannya di Pengaturan → Anggota → Keluarkan. Selama akses ini anggota, peran, kunci API, dan webhook tidak bisa diubah.

Tingkat lain tidak bisa membuka isi pembukuan; akunnya harus diundang sebagai anggota perusahaan.

### Domain dan email klien (whitelabel)
Satu instalasi = satu merek, jadi tiap klien whitelabel memakai server (atau folder, port, dan database) sendiri.
1. DNS klien: `A keuangan.klien.co.id → IP server`. Buat situsnya seperti langkah 7 dengan domain itu.
2. `api/.env`: `WEB_BASE_URL=https://keuangan.klien.co.id` (dipakai tautan di email), `MAIL_FROM="Klien Finance <noreply@klien.co.id>"`, `SMTP_ADDR` (port 587), `SMTP_USER`, `SMTP_PASSWORD`. Lalu `sudo systemctl restart siak-api`.
3. Minta klien memasang catatan SPF dan DKIM dari penyedia emailnya; tanpa itu email mudah masuk spam.
4. Login Eraya dimatikan dengan mengosongkan `SSO_ISSUER`. Bila tetap dipakai, `SSO_REDIRECT_URI` harus memakai domain baru dan didaftarkan di SSO. Menu Whitelabel hanya menyembunyikan tombolnya. Login lewat Eraya HR (`SSO_PROVIDER=hr`): lihat `docs/PERALIHAN-LOGIN-HR.md`.
5. Masuk sebagai operator → Pengaturan → Whitelabel: isi merek. Uji dengan Lupa Kata Sandi: periksa nama pengirim dan tautannya.
6. Aplikasi desktop bermerek klien: lihat `docs/TAURI.md`.

### On-premise (server milik klien)
Ikuti langkah 1–8 di server klien, lalu matikan langganan di `/www/wwwroot/ias/api/.env`:
```bash
PAYMENT_PROVIDER=off
```
Lalu `sudo systemctl restart siak-api`. Akibatnya jumlah perusahaan dan pengguna tidak dibatasi, masa coba tidak berlaku, dan menu Langganan serta API `/api/billing` tidak ada. Data pembukuan tidak berubah. Panel Operator tetap menampilkan paket dan status langganan; abaikan. Kembalikan ke `sandbox` dan restart untuk mengaktifkan lagi; masa coba lama dihitung dari tanggal organisasi dibuat.
**Jangan dipasang di server SaaS bersama:** batas paket semua organisasi ikut hilang.

## 9. Backup terjadwal
aaPanel → **Cron** → Shell Script, harian 02:30:
```bash
bash /www/wwwroot/ias/deploy/aapanel/backup.sh >> /var/log/siak-backup.log 2>&1
```
Uji sekali: `sudo bash /www/wwwroot/ias/deploy/aapanel/backup.sh && ls -lh /www/wwwroot/ias/backups`. Retensi 14 hari. **Wajib** disalin ke luar server (rclone / Cloud Storage aaPanel) dan **uji restore sekali** sebelum dipakai produksi:
`sudo docker exec -i siak_postgres pg_restore -U siak -d <db_uji> --no-owner < db-YYYY-MM-DD.dump`.
Untuk PITR/WAL (RPO menit): lihat `source/deploy/staging/PITR.md` — jalur aaPanel ini RPO ±24 jam.

## 10. Update rilis berikutnya
Satu perintah, sebagai user biasa:
```bash
~/update-ias.sh
```
Urutan: `git pull` → build → backup (`pre-update-*.dump`) → ganti program → ganti web → restart (API migrasi otomatis) → tunggu `/readyz` sehat. Berhenti di langkah pertama yang gagal.

Mundur: migrasi hanya maju. Kembalikan program lama hanya bila migrasi rilis itu kompatibel:
```bash
cd /www/wwwroot/ias/api
sudo install -m 755 -o www -g www siak-api.prev siak-api
sudo systemctl restart siak-api
```
Bila tidak kompatibel: `sudo systemctl stop siak-api`, restore dump `pre-update-*.dump` (transaksi sesudahnya hilang), lalu jalankan program lama.

## 11. Cek kesehatan
```bash
~/cek-ias.sh            # DOMAIN=host-lain ~/cek-ias.sh bila domain beda
```
`[MASALAH]` pada baris Backup wajar sampai langkah 9 dijalankan.

## Pemecahan masalah
| Gejala | Penyebab umum |
|---|---|
| API mati saat start: `SECRET_KEY must be 32 bytes` | `SECRET_KEY` kosong/placeholder (butuh `openssl rand -base64 32`) |
| `journalctl`: migration gagal / `permission denied` | `DATABASE_OWNER_URL` salah (harus role `siak`, port 5441) |
| `readyz` ≠ 200 | Redis/Postgres belum healthy, atau password di `api/.env` beda dengan `deploy/aapanel/.env` |
| `bun install --frozen-lockfile` gagal | `bun.lock` tak sinkron dengan `package.json`; jalankan `bun install` lokal lalu commit `bun.lock` |
| Build Go: `go.mod requires go >= …` | Go di `/usr/local/go` terlalu lama (langkah 4) |
| Halaman putih / refresh `/journals` 404 | `apache-web-rewrite.conf` belum dipasang, atau memakai `%{REQUEST_FILENAME}` |
| `update.sh` gagal di `rsync` | `.user.ini` terkunci di `/www/wwwroot/ias/web`: matikan anti-cross-site, `sudo chattr -i` lalu hapus berkasnya |
| Login berhasil lalu langsung keluar | Cloudflare mode Flexible, atau `WEB_BASE_URL` bukan `https://…` persis domain |
| Login Eraya gagal | `SSO_REDIRECT_URI` tak sama dengan yang terdaftar di klien OIDC (lihat OIDC-PRODUKSI.md) |
| `git pull` menolak (riwayat dangkal) | Tanpa perubahan lokal: `git fetch --depth 1 origin main && git reset --hard origin/main` |
