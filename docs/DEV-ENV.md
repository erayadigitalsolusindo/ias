# Dev environment

| Layanan | Port |
|---|---|
| Web (Vite) | 5203 |
| API (Go) | 8083 |
| PostgreSQL 16 | 5440 (db `siak`, `siak_test`) |
| Redis | 6390 |
| Mailpit (email dev) | SMTP 1027, UI http://localhost:8027 |
| SSO Eraya (di repo lain) | 5202 / 8082 |

```powershell
docker compose -f source/deploy/docker-compose.dev.yml up -d
# sekali saja: DB test
docker exec siak-postgres-1 psql -U siak -d siak -c "CREATE DATABASE siak_test OWNER siak" -c "GRANT CONNECT ON DATABASE siak_test TO siak_app"
copy .env.example .env   # lalu isi SSO_*
cd source/backend; go run ./cmd/api     # migration jalan saat start
cd source/web; bun install; bun run dev
powershell -File scripts/ci.ps1         # semua cek
```
Test RLS butuh `TEST_DATABASE_URL` & `TEST_DATABASE_OWNER_URL` (ada di `.env.example`); tanpa itu di-SKIP. Di PowerShell, muat `.env` ke environment sebelum `go test`.

## Data contoh
Mengisi satu perusahaan contoh lengkap (semua modul, setahun 2026) dan satu cabang lewat API. Berhenti bila sudah ada; perusahaan lain tidak disentuh.
```powershell
$env:SEED_EMAIL='<email akun dev>'; $env:SEED_PASSWORD='<sandi>'; bun scripts/seed-demo.mjs
```
Bila batas paket uji coba tercapai, skrip menaikkan langganan akun itu ke paket Konsultan lewat pembayaran sandbox.

Mengisi perusahaan yang **sudah ada dan masih kosong** (boleh server https): tambahkan `SEED_API` dan `SEED_COMPANY`. Tanpa `SEED_CONFIRM=ya` skrip hanya memeriksa. Kurs (tabel bersama semua perusahaan), undangan email, tagihan paket, cabang, dan penutupan periode dilewati. Menghapusnya: Danger Zone di pengaturan perusahaan.
```powershell
$env:SEED_API='https://<domain>'; $env:SEED_COMPANY='<nama perusahaan>'; bun scripts/seed-demo.mjs
```

## Referensi API
Halaman `/settings/api` → Referensi API memuat semua endpoint. Setelah menambah/mengubah rute, parameter, atau tipe badan/respons:
```powershell
cd source/backend; go run ./cmd/apidocs   # tulis ulang source/web/src/lib/apidocs.gen.json
cd source/web; bun test src               # menyebut endpoint/isian yang belum dijelaskan di apidocs.text.ts
```
Daftar isian wajib (`REQUIRED`, `OPTIONAL_QUERY`) ditulis tangan di `apidocs.ts`. `go test ./...` gagal bila berkas hasil usang atau ada rute yang tidak tercantum.

## Kurs (W19)
- `FX_PROVIDER=freecurrencyapi` (dev/uji) atau `currencyapi` (produksi berbayar), `FX_API_KEY` wajib untuk pengambilan otomatis, `FX_BASE_URL` opsional.
- Tanpa kunci provider: jadwal mati; isi kurs manual di `/settings/currency` atau per dokumen.

## Auth (W2)
- `.env` wajib `SECRET_KEY` (`openssl rand -base64 32`). Tanpanya API menolak start.
- Web dan API satu origin lewat proxy Vite (`/api`, `/auth/eraya`); produksi: reverse proxy yang sama, cookie refresh `siak_rt` Path=/api/auth.
- Eraya SSO butuh SSO lokal berjalan di :5202 dan `SSO_*` terisi.
