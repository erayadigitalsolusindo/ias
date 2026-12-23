# Panduan Developer — SIAK Accounting (IAS)

Untuk developer yang baru masuk ke proyek ini. Isinya cara aplikasi bekerja, letak kodenya, aturan yang tidak boleh dilanggar, dan langkah menambah fitur. Disusun dari kode per 23 Desember 2026. Bila dokumen ini berbeda dengan kode, **kode yang benar**; perbaiki dokumennya.

**Baru pertama kali?** Baca bagian 1–5, jalankan aplikasinya (bagian 3), lalu ikuti [resep menambah fitur](#15-resep-menambah-fitur). Bagian lain cukup dibuka saat dibutuhkan.

## Daftar isi

1. [Gambaran aplikasi](#1-gambaran-aplikasi)
2. [Arsitektur](#2-arsitektur)
3. [Menjalankan di komputer sendiri](#3-menjalankan-di-komputer-sendiri)
4. [Struktur repo](#4-struktur-repo)
5. [Aturan yang tidak boleh dilanggar](#5-aturan-yang-tidak-boleh-dilanggar)
6. [Perjalanan satu permintaan](#6-perjalanan-satu-permintaan)
7. [Multi-perusahaan dan RLS](#7-multi-perusahaan-dan-rls)
8. [Login, sesi, dan token](#8-login-sesi-dan-token)
9. [Hak akses](#9-hak-akses)
10. [Mesin jurnal](#10-mesin-jurnal)
11. [Modul bisnis](#11-modul-bisnis)
12. [Database](#12-database)
13. [API](#13-api)
14. [Web](#14-web)
15. [Resep menambah fitur](#15-resep-menambah-fitur)
16. [Pengujian dan CI](#16-pengujian-dan-ci)
17. [Konfigurasi (.env)](#17-konfigurasi-env)
18. [Aplikasi desktop](#18-aplikasi-desktop)
19. [Deployment dan operasional](#19-deployment-dan-operasional)
20. [Masalah dan batasan yang diketahui](#20-masalah-dan-batasan-yang-diketahui)
21. [Pemecahan masalah saat development](#21-pemecahan-masalah-saat-development)
22. [Istilah](#22-istilah)
23. [Dokumen lain](#23-dokumen-lain)

---

## 1. Gambaran aplikasi

SIAK Accounting adalah aplikasi akuntansi dan pajak Indonesia berbasis web untuk banyak perusahaan sekaligus. Nama yang tampil ke pengguna adalah *Intelligent Accounting System* (IAS) atau merek klien; di kode, database, dan cookie namanya `siak`. Produk ini berdiri sendiri.

| Kelompok | Isi |
|---|---|
| Akuntansi | Bagan akun (COA), jurnal, saldo awal, tutup periode dan tahun, ekuitas, pinjaman, anggaran, pusat biaya |
| Transaksi | Penjualan, pembelian, kas/bank, rekonsiliasi, persediaan (rata-rata/FIFO, batch, rakitan, konsinyasi), aset tetap, biaya dibayar di muka |
| Pajak | PPN keluaran/masukan, bukti potong, setoran, rekap SPT, ekspor/impor Coretax, PPh 21/26, 1721-A1, PPh final UMKM |
| Laporan | Keuangan, buku pembantu, operasional, kustom, gabungan satu organisasi dengan eliminasi |
| Platform | Multi-perusahaan, peran, langganan, whitelabel, API publik, webhook, panel operator, desktop Windows |

### Model data tingkat atas

```mermaid
erDiagram
  ACCOUNTS ||--o{ MEMBERSHIPS : "anggota organisasi"
  ORGANIZATIONS ||--o{ MEMBERSHIPS : ""
  ORGANIZATIONS ||--o| SUBSCRIPTIONS : "berlangganan"
  ORGANIZATIONS ||--o{ COMPANIES : "memiliki"
  ACCOUNTS ||--o{ COMPANY_MEMBERS : "anggota perusahaan"
  COMPANIES ||--o{ COMPANY_MEMBERS : ""
  ROLES ||--o{ COMPANY_MEMBERS : "peran"
  COMPANIES ||--o{ JOURNALS : "satu set buku"
```

- **Akun** (`accounts`): satu orang yang bisa login. Jangan tertukar dengan akun buku besar (`gl_accounts`).
- **Organisasi**: pemegang langganan, berisi satu atau lebih perusahaan. Dibuat otomatis saat seseorang membuat perusahaan pertamanya.
- **Perusahaan** (*company*, *tenant*): satu set buku. Semua data akuntansi terikat ke `company_id`.
- NPWP opsional; modul pajak baru aktif bila NPWP diisi. Mata uang pembukuan selalu IDR.

---

## 2. Arsitektur

```mermaid
flowchart LR
  B[Browser / Desktop Tauri] -->|satu origin| P[Vite dev proxy<br/>atau reverse proxy]
  P -->|"/api, /auth/eraya, /healthz"| A[API Go :8083]
  P -->|selain itu| W[Berkas statis SPA]
  A --> PG[(PostgreSQL 16<br/>data + RLS)]
  A --> R[(Redis<br/>pembatas laju)]
  A --> M[SMTP]
  A --> S[Eraya SSO<br/>opsional]
  A --> F[Provider kurs<br/>opsional]
  A -->|webhook| X[Sistem luar]
  X -->|"/api/v1 + HMAC"| A
```

| Lapisan | Teknologi |
|---|---|
| Backend | Go 1.27, chi (router), pgx/v5 (SQL langsung, tanpa ORM), goose (migrasi), slog (log JSON) |
| Database | PostgreSQL 16 dengan Row Level Security (RLS) |
| Redis | Hanya untuk pembatas laju; tidak menyimpan sesi atau data bisnis |
| Web | SvelteKit 3 (SPA statis, tanpa SSR), Svelte 5 *runes*, TanStack Query, Tailwind v4, Three.js (latar) |
| Desktop | Tauri, jendela pembungkus web |

Yang perlu diketahui sejak awal:

- **Satu program API.** Semua modul ada dalam satu binary dan dirangkai di [cmd/api/main.go](../source/backend/cmd/api/main.go). Tidak ada microservice.
- **Migrasi ikut di dalam binary** dan berjalan otomatis setiap API start. Kunci sesi PostgreSQL mencegah dua instance bermigrasi bersamaan.
- **Dua pekerja latar** berjalan di proses yang sama: pengirim webhook (tiap 5 detik) dan pengambil kurs (07, 10, 13, 16, 19 WIB).
- **Web dan API harus satu origin**, karena cookie refresh dibatasi ke `Path=/api/auth`.

---

## 3. Menjalankan di komputer sendiri

**Alat:** Docker, Go ≥ 1.27.4, Bun, dan Node (untuk skrip desktop). Tauri juga membutuhkan Rust.

| Layanan | Port |
|---|---|
| Web (Vite) | 5203 |
| API | 8083 |
| PostgreSQL (`siak`, `siak_test`) | 5440 |
| Redis | 6390 |
| Mailpit (email dev) | SMTP 1027, tampilan http://localhost:8027 |

### Langkah pertama kali

Semua dari root repo.

1. Nyalakan PostgreSQL, Redis, dan Mailpit:

   ```powershell
   docker compose -f source/deploy/docker-compose.dev.yml up -d
   ```

2. Buat database untuk pengujian (sekali saja):

   ```powershell
   docker exec siak-postgres-1 psql -U siak -d siak -c "CREATE DATABASE siak_test OWNER siak" -c "GRANT CONNECT ON DATABASE siak_test TO siak_app"
   ```

3. Buat konfigurasi:

   ```powershell
   Copy-Item .env.example .env
   ```

4. Buat kunci rahasia, lalu tempel hasilnya ke `SECRET_KEY=` di `.env`. Tanpa ini API menolak start.

   ```powershell
   $b = New-Object byte[] 32; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); [Convert]::ToBase64String($b)
   ```

5. Jalankan API:

   ```powershell
   go -C source/backend run ./cmd/api
   ```

6. Di terminal lain, pasang dependensi dan jalankan web:

   ```powershell
   bun install --cwd source/web
   ```

   ```powershell
   bun run --cwd source/web dev
   ```

7. Buka http://localhost:5203, daftar akun, lalu klik tautan verifikasi yang masuk ke Mailpit. Setelah login, buat perusahaan dan terapkan templat COA.

`SSO_*` boleh kosong; tombol login Eraya tidak aktif dan login email tetap jalan.

### Data contoh

Mengisi satu perusahaan lengkap untuk setahun beserta satu cabang, lewat API sehingga semua aturan bisnis ikut berlaku:

```powershell
$env:SEED_EMAIL='<email akun dev>'; $env:SEED_PASSWORD='<sandi>'; bun scripts/seed-demo.mjs
```

Pilihan lain, misalnya mengisi perusahaan yang sudah ada, dijelaskan di [DEV-ENV.md](DEV-ENV.md).

### Menjadi operator platform

Super user hanya bisa dibuat lewat SQL pemilik database:

```powershell
docker exec siak-postgres-1 psql -U siak -d siak -c "INSERT INTO platform_operators (account_id, level) SELECT id, 'super' FROM accounts WHERE lower(email) = lower('<email>')"
```

---

## 4. Struktur repo

```
.github/workflows/ci.yml     CI GitHub
AGENTS.md                    keputusan terkunci dan konvensi (ringkas)
docs/                        dokumentasi (daftar di bagian 23)
scripts/                     CI lokal, backup, uji pulih, uji skala, data contoh
workspace/prd/               PRD, roadmap, dan catatan keputusan
source/
  backend/
    cmd/api/                 server
    cmd/migrate/             migrasi saja (untuk pemulihan)
    cmd/apidocs/             pembangkit kontrak API dari kode
    cmd/loadtest/            uji beban (hanya membaca)
    internal/                semua modul (tabel di bawah)
  web/
    src/routes/              halaman, satu folder per alamat
    src/lib/                 komponen dan fungsi bersama
    src/lib/i18n/            kamus lima bahasa
    src-tauri/               aplikasi desktop
  deploy/
    docker-compose.dev.yml   layanan dev
    initdb/                  pembuatan role siak_app
    aapanel/                 produksi di VPS aaPanel
    staging/                 Docker Compose + Caddy + WAL
```

### Paket backend (`source/backend/internal`)

| Paket | Tugas |
|---|---|
| `platform/httpx` | Router, middleware dasar, `/healthz`, `/readyz` |
| `config` | Membaca `.env` dan environment |
| `db` | Pool, migrasi, dan **`WithCompany`** (transaksi ber-RLS) |
| `auth` | Akun, login, MFA, PIN, sesi, token, Eraya SSO |
| `rbac` | Katalog izin dan peran bawaan |
| `company` | Perusahaan, anggota, undangan, peran, akses dukungan, Idempotency-Key, dan **`Service.Do`** |
| `ledger` | Inti aplikasi: COA, jurnal, dan semua modul transaksi, pajak, serta laporan |
| `period` | Pembuatan 12 periode; terpisah untuk menghindari impor melingkar |
| `fx` | Mata uang, kurs, kurs pajak, penjadwal |
| `group` | COA grup, pemetaan, laporan gabungan, eliminasi |
| `integration` | Kunci API, tanda tangan HMAC, webhook |
| `billing` | Paket, langganan, pembayaran (baru mode sandbox) |
| `operator` | Panel operator, tingkat akses platform, whitelabel, verifikasi aturan pajak |
| `activity` | Log aktivitas sekaligus pemicu webhook |
| `mail`, `brand` | Pengirim email; nama aplikasi dan pemeriksaan gambar |

Arah ketergantungan: `ledger`, `fx`, dan `integration` memakai `company`; `company` memakai `auth` dan `db`. Jangan membuat arah sebaliknya, karena Go menolak impor melingkar.

### Pola berkas di satu paket

- `service.go` atau `<fitur>.go`: aturan bisnis dan SQL.
- `http.go` atau `<fitur>_http.go`: rute dan handler tipis (baca masukan, panggil service, tulis JSON).
- `*_test.go`: pengujian.

Awalan `w20`, `w24`, dan seterusnya pada nama berkas adalah **minggu pengerjaan** di roadmap, bukan versi. Untuk mencari isi berkas `ledger`, pakai tabel di [bagian 11](#11-modul-bisnis).

---

## 5. Aturan yang tidak boleh dilanggar

1. **`company_id` dan pengguna selalu dari token**, tidak pernah dari body, query, atau header.
2. **Data tenant hanya diakses lewat `company.Service.Do`** (atau `db.WithCompany` di lapisan bawah). Memakai `pool` langsung ke tabel bertenant menghasilkan nol baris.
3. **Jurnal yang sudah diposting tidak diubah.** Koreksi lewat jurnal balik, nota kredit, atau nota debit. Satu-satunya pengecualian adalah Danger Zone (`ledger/clear.go`).
4. **Satu use-case = satu transaksi.** Dokumen, jurnal, mutasi stok, dan log berhasil atau batal bersama.
5. **Uang tidak pernah memakai float.** Go: `ledger.Money` (int64, sen). Database: `NUMERIC(18,2)`. JSON: string desimal. Web: sen.
6. **Aturan bisnis ada di service Go**, bukan trigger database.
7. **Setiap perubahan data dicatat** lewat `activity.Log` di transaksi yang sama. Tabel log hanya bisa ditambah.
8. **Teks UI selalu dari kamus** dan diisi di lima bahasa: id, en, ja, ko, zh.
9. **ID dari klien harus diperiksa lewat SELECT ber-RLS** sebelum dipakai sebagai foreign key, karena pemeriksaan FK PostgreSQL melewati RLS (contoh: `checkAccounts`).
10. **Secret tidak masuk repo, log, atau chat.**
11. **Migrasi yang sudah dirilis tidak diedit.** Buat migrasi baru.
12. **Tabel dokumen atau jurnal otomatis baru wajib didaftarkan di `clearModules`** (`ledger/clear.go`).

---

## 6. Perjalanan satu permintaan

Contoh: menyimpan faktur, `POST /api/sales/invoices`.

```mermaid
sequenceDiagram
  participant W as Web
  participant R as Router + middleware
  participant D as company.Do
  participant S as ledger.createInvoice
  participant DB as PostgreSQL
  W->>R: Bearer token + Idempotency-Key + JSON
  R->>R: simpan path dan perangkat di konteks, periksa token
  R->>S: handler memanggil service
  S->>S: validasi masukan
  S->>D: Do(ctx, claims, "sales", "create", fn)
  D->>DB: BEGIN, set app.company_id
  D->>DB: periksa izin, perangkat, dukungan, penangguhan
  D->>DB: klaim Idempotency-Key
  D->>S: fn(tx)
  S->>DB: nomor, mutasi stok, jurnal, faktur, log + webhook
  D->>DB: COMMIT
  S-->>W: 201 {"id": "..."}
```

Yang dikerjakan `company.Service.Do` ([company/service.go](../source/backend/internal/company/service.go)):

1. Menolak bila tidak ada perusahaan aktif (`no_company`).
2. Membuka transaksi dan mengisi `app.company_id` untuk RLS. Nilainya hanya berlaku di transaksi itu.
3. Memeriksa keanggotaan, izin modul × aksi, dan perangkat.
4. Membatasi anggota sementara dari tim dukungan.
5. Menolak perusahaan yang ditangguhkan (`COMPANY_SUSPENDED`).
6. Untuk aksi selain `view`, mengklaim `Idempotency-Key` bila ada.
7. Menjalankan fungsi Anda, lalu commit; galat apa pun membatalkan semuanya.

Kerangka fungsi service:

```go
func (s *Service) CreateThing(ctx context.Context, cl auth.Claims, in ThingInput) (id uuid.UUID, err error) {
	if err = in.normalize(); err != nil { // validasi tanpa database
		return uuid.Nil, err
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO things (id, company_id, name) VALUES ($1,$2,$3)`, id, cl.Company, in.Name); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "thing.create", "thing", id.String(), map[string]any{"name": in.Name})
	})
	return
}
```

**IP klien** dibaca dari `r.RemoteAddr`, yang sudah diisi `clientIP` di `httpx/router.go`. Jangan membaca `X-Forwarded-For`, `X-Real-IP`, atau `True-Client-IP` langsung, karena klien bisa memalsukannya.

**Email dikirim setelah commit** dan kegagalannya hanya dicatat, supaya SMTP yang mati tidak membatalkan data.

---

## 7. Multi-perusahaan dan RLS

Keamanan antar perusahaan dijaga dua lapis: pemeriksaan di `Do`, dan RLS di PostgreSQL. Bila kode lupa `WHERE company_id = …`, database tetap tidak memberikan data perusahaan lain.

| Role database | Dipakai untuk | RLS |
|---|---|---|
| `siak` (pemilik) | Migrasi saja, lewat `DATABASE_OWNER_URL` | Tidak berlaku |
| `siak_app` | Aplikasi berjalan, lewat `DATABASE_URL` | Berlaku |

**Jangan pernah menjalankan aplikasi dengan role pemilik**, karena seluruh isolasi antar perusahaan hilang.

### Dua jenis tabel

- **Bertenant**: punya `company_id` dan RLS. Contoh: `journals`, `sales_invoices`.
- **Direktori**: dicari berdasarkan akun, token, atau organisasi, tanpa RLS per perusahaan. Penjagaannya ada di service. Contoh: `accounts`, `companies`, `invitations`, `plans`, `fx_rates`.

Dua tabel direktori memakai RLS dengan aturan khusus:

- `company_members`: baris akses dukungan yang kedaluwarsa tidak terlihat. Kode baru yang menambah anggota wajib memanggil `purge_support` lebih dulu.
- `platform_operators`: aplikasi tidak bisa menambah atau menghapus baris `super`.

### Policy standar tabel bertenant

```sql
ALTER TABLE things ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON things
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
```

`NULLIF` wajib: koneksi pool yang pernah dipakai menyimpan string kosong, dan tanpa `NULLIF` konversi ke uuid akan gagal.

### Kunci tambahan di database

- `journals` dan `journal_lines`: aplikasi hanya bisa menambah draf dan mengubah atau menghapus draf.
- `stock_moves`, `activity_log`, `operator_audit`: tidak bisa diubah atau dihapus aplikasi.
- Operasi yang harus melewati RLS memakai fungsi `SECURITY DEFINER` yang sempit: `api_key_lookup`, `api_key_touch`, `webhook_claim_due`, `webhook_finish`, `clear_journals`, `clear_stock_moves`, `purge_support`.

---

## 8. Login, sesi, dan token

Ada dua jalur masuk yang menghasilkan sesi yang sama:

1. **Akun sendiri**: email + kata sandi (10–128 karakter, argon2id), verifikasi email, MFA TOTP opsional dengan kode pemulihan sekali pakai.
2. **Eraya SSO**: OIDC dengan PKCE S256. Identitas adalah pasangan `(issuer, sub)`. Login Google juga lewat SSO ini.

**Penautan SSO** (`auth.ResolveSSO`, dipakai login dan API anggota): cari `(issuer, sub)`, lalu email. Satu akun hanya bisa ditemukan lewat email oleh satu `sub` per issuer; `sub` lain ditolak (`identity_taken`), supaya email bekas orang lain di server SSO tidak membuka akun lamanya. Tautan yang dibuat API anggota ke akun yang sudah ada berstatus `account_identities.pending` dan baru berlaku setelah login SSO dengan email yang sama; tanpa itu pemegang kunci API bisa menautkan dirinya ke akun orang lain. Kata sandi akun yang emailnya belum terverifikasi dihapus saat ditautkan.

**`SSO_PROVIDER=hr`** ([hr_password.go](../source/backend/internal/auth/hr_password.go)): akun dengan tautan terbukti ke `SSO_ISSUER` tidak punya jalan masuk lokal. `LoginSSO` menghapus sandi, MFA, dan sesi sandinya; `Login`, `ResetPassword`, `ChangePassword`, dan `UnlinkEraya` menolak dengan `managed_by_hr`; `ForgotPassword` diam. Pengecualian ditentukan fungsi database `keeps_local_password`: pemilik perusahaan dan `platform_operators`. Jalur baru yang mengisi `password_hash` atau menghapus `account_identities` wajib memeriksa `hrManaged`.

| Token | Umur | Disimpan di |
|---|---|---|
| Access token (JWT HS256) | 15 menit | Memori browser saja |
| Refresh token (acak; database hanya menyimpan hash) | 30 hari, berganti tiap dipakai | Cookie `siak_rt`, HttpOnly, `Path=/api/auth` |
| Tautan verifikasi / reset / undangan | 24 jam / 1 jam / 7 hari | Hash di database |

- Klaim JWT: `sub` akun, `jti` sesi, `cid` perusahaan aktif. Pindah perusahaan (`POST /api/session/company`) menghasilkan token baru.
- `RequireAuth` memeriksa sesi (`auth_sessions.revoked_at`) di setiap permintaan, jadi logout dan pencabutan langsung berlaku walau access token belum habis.
- Sesi SSO menyimpan `sso_issuer` dan `sso_sid` (klaim `sid` id_token). `auth.EndSSO` mengakhirinya saat server SSO keluar; `sso_ended_sessions` menolak id_token yang terbit sesaat sebelum logout.
- Refresh token yang baru diganti masih diterima selama 1 menit, supaya beberapa tab yang memperbarui bersamaan tidak keluar sendiri.
- Izin **tidak** disimpan di token. `Do` membacanya dari database di setiap permintaan, jadi pencabutan izin langsung berlaku.
- `SECRET_KEY` menandatangani token dan mengenkripsi rahasia TOTP, kunci API, dan webhook. **Jangan diganti setelah live**: MFA, kunci API, dan webhook yang ada akan berhenti berfungsi.

**PIN dan batas waktu tanpa aktivitas.** Layar bisa dikunci dengan Ctrl+Alt+L dan dibuka dengan PIN 6 digit. Bila tidak ada aktivitas (bawaan 15 menit, diatur di Profil), layar terkunci atau sesi keluar. Keduanya hanya ditegakkan di browser.

---

## 9. Hak akses

Ada tiga hal terpisah yang sering tertukar:

| Jenis | Tabel | Menentukan |
|---|---|---|
| Peran perusahaan | `company_members` + `roles` + `role_permissions` | Yang boleh dilakukan di satu set buku |
| Peran organisasi | `memberships` (owner/admin/member) | Langganan, COA grup, pembuatan perusahaan |
| Tingkat platform | `platform_operators` | Panel operator |

### Izin perusahaan

Bentuknya `modul.submenu:aksi`, misalnya `sales.invoices:create`. Aksinya `view`, `create`, `edit`, `delete`, `approve`. Katalognya di `rbac.Tree` ([rbac.go](../source/backend/internal/rbac/rbac.go)).

| Peran bawaan | Izin awal |
|---|---|
| `owner` | Semua; tidak bisa diubah atau dibatasi perangkatnya |
| `admin` | Semua kecuali menghapus perusahaan |
| `accountant` | Semua aksi modul bisnis; melihat profil perusahaan dan log |
| `staff` | Lihat, buat, ubah kas/bank, penjualan, pembelian; melihat COA, jurnal, laporan |
| `viewer` | Hanya melihat |

**Cara izin submenu diperiksa.** Kode service cukup menulis modul induk, misalnya `Do(ctx, cl, "sales", "create", …)`. Submenunya ditentukan dari **awalan URL** permintaan lewat `Leaf.Paths`. Akibatnya:

- Rute baru harus dicakup `Paths` di `rbac.Tree`. Bila tidak, izin submenu **mana pun** di modul itu meloloskannya.
- Pencocokan memakai batas `/`: `/api/x` mencakup `/api/x/123`, tetapi tidak `/api/x-lain`.
- `can()` di web hanya menyembunyikan tampilan. Yang menjaga adalah server. Pakai modul dan submenu yang sama di keduanya.

**Batasan perangkat.** `company_members.platforms` membatasi anggota ke desktop, web, atau mobile. Perangkat dibaca dari User-Agent, jadi ini kebijakan, bukan pengaman mutlak.

### Tingkat platform

| Tingkat | Bisa |
|---|---|
| `super` | Semua hal operator, mengangkat `platform` dan `org`, dan akses dukungan. Dibuat lewat SQL pemilik saja |
| `platform` | Seluruh instalasi: perusahaan, paket, kurs, aturan pajak, whitelabel; mengangkat `org` |
| `org` | Melihat, menangguhkan, dan mengaktifkan perusahaan di satu organisasi |

Tidak ada tingkat yang otomatis membuka isi pembukuan. **Akses dukungan** memberi super user keanggotaan `admin` sementara selama 2 jam dengan alasan wajib. Pemilik diberi tahu lewat email, semua anggota melihat pita pemberitahuan, dan semuanya tercatat. Selama itu anggota, peran, kunci API, dan webhook tidak bisa diubah.

---

## 10. Mesin jurnal

Semua angka laporan keuangan diturunkan dari `journal_lines` milik jurnal yang sudah diposting. **Tidak ada kolom saldo akun.**

### Siklus jurnal

```mermaid
stateDiagram-v2
  [*] --> draft: dibuat (belum bernomor)
  draft --> draft: diubah
  draft --> [*]: dihapus
  draft --> posted: diposting (dapat nomor)
  posted --> posted: tetap; koreksi lewat jurnal balik
```

Syarat posting (`checkPostable` di [rules.go](../source/backend/internal/ledger/rules.go)):

- minimal dua baris, total debit = total kredit;
- setiap akun aktif dan bukan akun induk;
- ada periode untuk tanggalnya dan statusnya `open`;
- jurnal pembuka hanya di bulan pertama tahun buku dan hanya memakai akun neraca.

| `kind` | Kegunaan |
|---|---|
| `general` | Jurnal biasa dan jurnal otomatis dokumen |
| `opening` | Saldo awal, satu per tahun buku |
| `adjustment` | Penyesuaian; tampil di kolom sendiri pada neraca lajur |
| `reversal` | Jurnal balik, satu per jurnal asal |
| `closing` | Penutup tahun, satu per tahun buku |

### Fungsi yang dipakai saat membuat jurnal

| Fungsi | Kegunaan |
|---|---|
| `postAuto` (`sales.go`) | Buat dan langsung posting, dalam transaksi pemanggil. Pilihan untuk dokumen transaksi |
| `payrollDraft` (`payroll2.go`) | Buat sebagai draf supaya bisa dihitung ulang |
| `saveLines`, `postDraft` (`journals.go`) | Blok penyusun di balik keduanya |
| `nextNumber` (`numbering.go`) | Nomor `AWALAN/TAHUN/0001` per perusahaan, jenis dokumen, dan tahun |
| `muldiv` (`sales.go`) | Perkalian dan pembagian dengan pembulatan setengah ke atas |
| `ensureAccount` (`equity.go`) | Cari atau buat akun sistem lewat `sys_key` |

Cari akun sistem lewat **`sys_key`** (misalnya `retained_earnings`), jangan lewat nomor akun, karena pengguna bebas mengganti nomor.

### Jurnal yang dihasilkan tiap transaksi

Langsung diposting:

| Transaksi | Debit | Kredit |
|---|---|---|
| Faktur penjualan | Piutang | Pendapatan, PPN keluaran |
| …barang berstok | HPP | Persediaan |
| …barang titipan | Piutang | Komisi (pendapatan) dan hutang konsinyasi (bagian pemilik) |
| Nota kredit | Kebalikan faktur; stok kembali pada biaya asal | |
| Penerimaan pelanggan | Kas/bank | Piutang; sisanya uang muka diterima |
| Alokasi uang muka penjualan | Uang muka diterima | Piutang |
| Tagihan pembelian | Persediaan atau beban, PPN masukan (bila bisa dikreditkan) | Hutang |
| Pembayaran hutang | Hutang; sisanya uang muka pembelian | Kas/bank, utang PPh yang dipotong |
| Alokasi uang muka pembelian | Hutang | Uang muka pembelian |
| Biaya langsung | Beban | Kas/bank |
| Penerimaan / pengeluaran / transfer kas | Kas / akun lawan / kas tujuan | Akun lawan / kas / kas asal |
| Penyesuaian dan opname stok | Persediaan atau akun lawan, sesuai arah selisih | Sebaliknya |
| Setoran konsinyasi | Hutang konsinyasi | Kas/bank |
| Setor modal / pinjaman pemilik | Kas/bank | Modal / utang pemilik |
| Prive / dividen / pelunasan pemilik | Prive / dividen / utang pemilik | Kas/bank |
| Pencairan pinjaman | Kas/bank | Utang pembiayaan |
| Angsuran pinjaman | Utang pembiayaan, beban bunga | Kas/bank |
| Revaluasi kurs | Selisih ke akun laba/rugi kurs, dan dibalik otomatis keesokan harinya | |
| Setujui tutup periode | Laba tahun berjalan | Laba ditahan (terbalik bila rugi) |

Dibuat sebagai **draf**, harus diposting dari menu Jurnal:

| Transaksi | Debit | Kredit |
|---|---|---|
| Gaji, honorarium, PPh 26 | Beban gaji (bruto) | Utang PPh, kas/bank (neto) |
| Penyusutan bulanan | Beban penyusutan | Akumulasi penyusutan |
| Aset dari tagihan | Aset tetap | Beban pembelian (reklasifikasi) |
| Pelepasan aset | Akumulasi, kas/bank, rugi | Aset tetap, laba |
| Amortisasi biaya di muka | Beban | Biaya dibayar di muka |
| Jurnal balik, penutup tahun, kiriman API | Sesuai isinya | |

Transfer antar gudang tidak menghasilkan jurnal. Dokumen pajak (faktur pajak, bukti potong, setoran, 1721-A1) juga **tidak membuat jurnal**; dokumen itu hanya menyalin data transaksi yang sudah ada.

### Tutup periode

`open` → `submitted` → `closed`, diatur di [period_close.go](../source/backend/internal/ledger/period_close.go).

1. Review pendapatan, pengeluaran, lalu kas/bank (`review_step` 1–3). Draf harus beres dan setiap akun kas/bank harus direkonsiliasi.
2. Ajukan. Sejak titik ini periode menolak jurnal baru.
3. Orang lain menyetujui. Pengaju boleh menyetujui sendiri hanya bila tidak ada anggota lain yang berwenang.
4. Laba yang belum ditutup dipindah ke laba ditahan. Akun pendapatan dan beban **tidak** dinolkan; penolannya dilakukan jurnal penutup tahun.

Periode ditutup berurutan dan dibuka dari yang terakhir. Membuka kembali periode membalik jurnal penutupnya.

---

## 11. Modul bisnis

Semua berkas di tabel ini ada di `source/backend/internal/ledger/` kecuali disebut lain.

| Modul | Berkas | Halaman web |
|---|---|---|
| Bagan akun, templat | `accounts.go`, `template.go`, `coa_templates.go` | `/accounts` |
| Impor CSV | `imports.go` | `/import` |
| Jurnal, saldo awal, jurnal balik | `journals.go`, `extras.go` | `/journals`, `/opening` |
| Periode, tutup tahun | `periods.go`, `period_close.go`, `closing.go` | `/settings/periods` |
| Pelanggan dan pemasok | `partners.go` | `/master/partners` |
| Barang, satuan, rakitan | `master.go`, `inventory_master.go` | `/master/items` |
| Penjualan | `sales.go`, `sales_email.go`, `sales_reports.go` | `/sales/*` |
| Pembelian | `purchase.go`, `purchase_reports.go` | `/purchase/*` |
| Kas/bank, rekonsiliasi | `banking.go`, `bank_detail.go`, `recon.go` | `/banking/*` |
| Persediaan | `inventory.go`, `inventory_docs.go`, `inventory_reports.go`, `consignment.go` | `/inventory/*` |
| Aset tetap | `assets.go`, `assets_fiscal.go` | `/purchase/assets` |
| Biaya di muka | `prepayment.go` | `/purchase/prepayments` |
| Ekuitas, pinjaman | `equity.go`, `equity_changes.go`, `financing.go` | `/equity`, `/financing` |
| Anggaran, pusat biaya, laporan kustom | `budget.go`, `dimensions.go`, `custom_reports.go` | `/reports/budget`, `/settings/cost-centers`, `/reports/custom` |
| Valas pada dokumen, revaluasi | `fx.go`, `fx_reports.go`; tabel kurs di paket `fx` | `/settings/currency`, `/reports/fx` |
| Profil dan kode pajak | `tax.go` | `/settings/tax` |
| Faktur pajak keluaran / masukan | `tax_out.go`, `tax_in.go` | `/tax/out`, `/tax/in` |
| Bukti potong, setoran | `w24.go` | `/tax/withholding` |
| Rekap SPT, Coretax | `spt.go`, `coretax.go` | `/tax/spt`, `/tax/coretax` |
| Kalender pajak, kepatuhan, UMKM | `w27.go` | `/tax/calendar` |
| PPh 21, honorarium, PPh 26, 1721-A1 | `payroll.go`, `payroll2.go`, `payroll3.go`, `payroll4.go`, `payroll_ter_data.go` | `/payroll` |
| Laporan keuangan | `reports.go`, `statement.go` | `/reports/*` |
| Laporan operasional, rekonsiliasi buku pembantu | `reports_ops.go`, `w20_reports.go` | `/reports/*` |
| Hapus data per modul | `clear.go` | `/settings/danger` |
| Jurnal dari API | `ext_journal.go` | — |
| Laporan gabungan | paket `group` | `/group` |

### Hal penting per modul

**Bagan akun.** Lima kelas tetap: `asset`, `liability`, `equity`, `revenue`, `expense`. HPP, pendapatan lain, dan beban lain dibedakan lewat `pl_section`, bukan kelas. `is_contra` membalik saldo normal, `noncurrent` memisahkan tidak lancar di neraca, `subledger` menandai akun yang punya buku pembantu.

**Penjualan dan pembelian.** Strukturnya cerminan satu sama lain. Dokumen yang tersimpan langsung menghasilkan jurnal posted. Tarif, kode, dan versi aturan pajak **disalin ke dokumen**, sehingga perubahan tarif tidak mengubah dokumen lama. Modul harus dikonfigurasi dulu di halaman pengaturannya (akun piutang, hutang, dan lain-lain).

**Valas.** Nilai utama dokumen selalu IDR; nilai asing dan kurs disimpan di sampingnya. Nota kredit dan debit mewarisi kurs dokumen asal. Kurs manual menang atas kurs provider pada tanggal yang sama. Kurs pajak (KMK mingguan) disimpan terpisah.

**Persediaan.** `stock_moves` adalah catatan utama; `stock_balances`, `stock_layers`, dan `stock_batches` adalah turunannya. Jumlah dihitung sebagai bilangan bulat dalam satuan 0,0001. Nilai mengikuti **urutan pencatatan**, bukan tanggal dokumen. Saldo dikunci dalam urutan barang yang tetap untuk mencegah *deadlock*.

**Pajak.** `tax_rules` dan `tax_codes` adalah data global bertanggal berlaku dengan status `verified` atau `needs_review`; data awal semuanya `needs_review`. Jangan mengubah tarif tanpa sumber resmi. PPN standar dihitung 12% × 11/12 dari nilai jual.

**Laporan gabungan.** Setiap perusahaan dibaca dalam transaksi RLS-nya sendiri, lalu dijumlahkan. Transaksi antar perusahaan dieliminasi bila mitra ditautkan lewat `partners.affiliate_company_id`.

**Danger Zone.** Hanya pemilik. Menghapus permanen data satu modul termasuk jurnal posted, setelah memeriksa ketergantungan antar modul, periode tertutup, dan saldo stok.

---

## 12. Database

### Migrasi

Berkasnya di `source/backend/internal/db/migrations/`, bernama `NNNNN_keterangan.sql`, ditanam di binary, dan dijalankan saat API start.

- Selalu pakai nomor setelah yang terbesar. Nomor `00051` memang kosong; **jangan diisi**, karena goose menolak migrasi yang disisipkan di belakang versi terpasang.
- Fungsi atau blok `DO` harus dibungkus `-- +goose StatementBegin` / `-- +goose StatementEnd`.
- Role `siak_app` otomatis mendapat hak SELECT, INSERT, UPDATE, DELETE pada tabel baru. Cabut (`REVOKE`) bila tabelnya hanya boleh ditambah.
- Produksi hanya bergerak maju. Utamakan perubahan yang tetap bisa dibaca versi sebelumnya, supaya program bisa dikembalikan.
- `/readyz` tidak sehat sampai migrasi terbaru terpasang.

### Daftar tabel

Direktori dan platform (tanpa isolasi per `company_id`):

| Tabel | Isi |
|---|---|
| `accounts`, `account_identities`, `recovery_codes` | Pengguna, tautan SSO, kode pemulihan MFA |
| `auth_sessions`, `sso_ended_sessions`, `email_tokens` | Sesi; sesi server SSO yang sudah berakhir; token verifikasi dan reset |
| `organizations`, `memberships` | Organisasi dan anggotanya |
| `companies`, `company_members`, `invitations` | Perusahaan, anggota, undangan |
| `plans`, `subscriptions`, `subscription_invoices` | Langganan |
| `platform_operators`, `operator_audit` | Tingkat akses platform dan auditnya |
| `app_brand` | Whitelabel, tepat satu baris |
| `tax_rules`, `tax_codes` | Aturan dan kode pajak |
| `fx_rates`, `fx_tax_rates`, `fx_fetch_log` | Kurs, kurs pajak, log pengambilan |
| `group_accounts`, `group_account_map` | COA grup dan pemetaannya |

Bertenant (RLS per perusahaan):

| Kelompok | Tabel |
|---|---|
| Perusahaan | `roles`, `role_permissions`, `company_onboarding`, `company_letterheads`, `activity_log`, `idempotency_keys` |
| Buku besar | `gl_accounts`, `coa_templates`, `accounting_periods`, `doc_sequences`, `journals`, `journal_lines`, `journal_templates`, `journal_template_lines`, `cost_centers`, `budget_lines`, `saved_reports` |
| Kas/bank | `bank_accounts`, `bank_statements`, `bank_recon_marks`, `bank_fx_entries` |
| Master | `partners`, `items`, `item_categories`, `units`, `item_units`, `item_bom` |
| Penjualan | `sales_settings`, `sales_quotes`, `sales_invoices` (faktur dan nota kredit), `sales_lines`, `sales_receipts`, `sales_allocations` |
| Pembelian | `purchase_settings`, `purchase_orders`, `purchase_bills` (tagihan dan nota debit), `purchase_lines`, `purchase_payments`, `purchase_allocations`, `purchase_expenses` |
| Persediaan | `inventory_settings`, `warehouses`, `stock_docs`, `stock_doc_lines`, `stock_moves`, `stock_balances`, `stock_layers`, `stock_batches`, `consign_settlements` |
| Aset | `asset_settings`, `fixed_assets`, `asset_depr_runs`, `asset_depreciation`, `asset_fiscal_groups`, `asset_fiscal_source`, `prepayments`, `prepayment_amort` |
| Ekuitas | `shareholders`, `equity_entries`, `financing_loans`, `financing_payments` |
| Pajak | `company_tax_profiles`, `tax_serials`, `tax_out_invoices`, `tax_in_invoices`, `tax_return_notes`, `tax_withholding_slips`, `tax_withholding_in`, `tax_deposits`, `tax_coretax_results` |
| Gaji | `payroll_settings`, `payroll_employees`, `payroll_ter_brackets`, `payroll_ter_verifications`, `payroll_runs`, `payroll_run_lines`, `payroll_honoraria`, `payroll_pph26`, `payroll_a1_slips` |
| Valas | `currencies`, `fx_settings` |
| Integrasi | `api_keys`, `external_journals`, `webhook_endpoints`, `webhook_deliveries` |

### Melihat data saat debugging

`psql` sebagai `siak` melihat semua perusahaan. Untuk melihat persis seperti aplikasi:

```sql
SET ROLE siak_app;
BEGIN;
SELECT set_config('app.company_id', '<uuid perusahaan>', true);
SELECT count(*) FROM journals;
ROLLBACK;
```

---

## 13. API

### Dua permukaan

| | API internal `/api/...` | API publik `/api/v1/...` |
|---|---|---|
| Pemakai | Web dan desktop | Sistem luar |
| Autentikasi | `Authorization: Bearer <access token>` | Kunci API + tanda tangan HMAC |
| Izin | Peran perusahaan | Scope kunci; tidak bisa menghapus dokumen atau menyetujui (pengecualian: jurnal draf kirimannya sendiri dan mencabut anggota) |
| Stabilitas | Boleh berubah bersama web | Dipakai pihak luar, jangan diubah sembarangan |

**Daftar lengkap endpoint** (380 saat dokumen ini ditulis, dengan parameter, contoh, izin, dan galat) ada di aplikasi: **Pengaturan → API → Referensi API**, juga di halaman publik `/docs`. Kontraknya dibangkitkan dari kode dan dijaga pengujian, jadi tidak disalin ke sini.

### Kesepakatan umum

- JSON; ukuran badan maksimal 1 MB. Tanggal `YYYY-MM-DD`, masa pajak `YYYY-MM`, uang string seperti `"1500000.00"`.
- Galat selalu `{"error": "KODE"}`. Web menerjemahkannya lewat kunci kamus `err.<KODE>`.

| Status | Arti |
|---|---|
| 400 | Masukan tidak sah (`invalid_input`) |
| 401 | Token atau kredensial tidak sah |
| 403 | Tidak berizin, perangkat ditolak, atau perusahaan ditangguhkan |
| 404 | Tidak ada, atau milik perusahaan lain |
| 409 | Bentrok, atau belum memilih perusahaan |
| 422 | Melanggar aturan bisnis, misalnya `PERIOD_CLOSED` |
| 429 | Terlalu sering |

**Daftar panjang** memakai kursor: `?limit=&cursor=&q=`, jawabannya memuat `next_cursor` (kosong = habis). Di backend pakai `listPage` (`ledger/page.go`), di web `paged()` + `More.svelte`.

**Idempotency-Key.** POST di modul `ledger` dengan header ini (8–200 karakter) aman diulang: kiriman kedua menerima jawaban pertama dengan header `Idempotency-Replayed: true`. Berlaku 7 hari. `api()` di web mengisinya otomatis.

### API publik

Header wajib: `X-Siak-Key`, `X-Siak-Timestamp` (detik unix, toleransi ±5 menit), `X-Siak-Signature`.

```
signature = hex( HMAC-SHA256( secret,
    timestamp + "\n" + METHOD + "\n" + path_dan_query + "\n" + hex(SHA256(body)) ) )
```

- Scope: `journal:read`, `journal:write`, `master:read`, `sales:read`, `sales:write`, `purchase:read`, `banking:read`, `reports:read`, `members:write`, `roles:write`.
- **`members:write`** untuk server SSO instalasi ini (Eraya HR): `GET /api/v1/roles`, `PUT` dan `DELETE /api/v1/members/{sub}`, `POST /api/v1/members/{sub}/logout` ([api_members.go](../source/backend/internal/company/api_members.go)). `issuer` wajib sama dengan `SSO_ISSUER`. Hanya menyentuh perusahaan pemilik kunci; pemilik (owner) dan akses dukungan tidak bisa diubah. Mencabut anggota lewat kunci API adalah pengecualian sadar dari aturan "hapus tidak lewat API": akun dan data tetap ada. Lognya tanpa akun, dengan `api_key_name` di detail.
- **`roles:write`** (Eraya HR, tab Peran IAS): `GET /api/v1/role-permissions` (izin tiap peran + pohon izin) dan `PUT /api/v1/role-permissions/{key}` (mengganti seluruh izin satu peran). Dipisah dari `members:write` karena mengubah hak semua anggota peran itu; owner ditolak.
- Kunci bisa dibatasi per IP dan per menit (bawaan 120). Secret hanya tampil sekali saat dibuat.
- Jurnal kiriman luar selalu masuk sebagai draf dan unik per `(source, ref)`. Kiriman ulang mengembalikan jurnal yang sudah ada.
- Contoh kode berbagai bahasa: `source/web/src/lib/devdocs.ts`, tampil di halaman yang sama.

### Webhook

`activity.Log` sekaligus menulis antrean webhook bila aksinya terdaftar di `webhookEvents` ([activity.go](../source/backend/internal/activity/activity.go)). Karena satu transaksi, peristiwa tidak pernah terkirim untuk data yang batal.

- Header: `X-Siak-Event`, `X-Siak-Delivery`, dan `X-Siak-Signature: t=<detik>,v1=<hex>`, dengan `v1 = HMAC-SHA256(secret, t + "." + body)`.
- Gagal dicoba lagi setelah 1 menit, 5 menit, 30 menit, 2 jam, dan 6 jam, lalu berstatus `failed`.
- Alamat jaringan internal ditolak saat koneksi dibuka (perlindungan SSRF), jadi menguji ke `localhost` tidak bisa.
- Penerima harus tahan kiriman ganda; gunakan `X-Siak-Delivery` untuk mengenalinya.

---

## 14. Web

SPA statis (`ssr = false`). Impor memakai `#lib/...`, bukan `$lib`.

### Meja kerja berjendela

[+layout.svelte](../source/web/src/routes/+layout.svelte) adalah meja kerja. **Setiap menu dibuka sebagai jendela berisi iframe** ke halaman yang sama-origin, jadi layout berjalan dua kali: sebagai induk dan sebagai isi jendela (`embedded`). Akibatnya:

- State Svelte tidak dibagi antar jendela. Bahasa, tema, merek, dan kunci layar disinkronkan lewat event `storage`.
- Jendela meminjam token induk lewat `window.parent.__siakToken`. Fungsi induk lain: `__siakMe`, `__siakEsc`, `__siakLock`, `__siakCreated`.
- Setelah menyimpan data di satu jendela, cache query jendela lain tidak ikut disegarkan.
- Pakai `X-Frame-Options: SAMEORIGIN` di reverse proxy. `DENY` membuat semua jendela kosong.

### Berkas yang sering dipakai (`src/lib`)

| Kebutuhan | Pakai |
|---|---|
| Panggil API | `api()` dari `api.ts`: token, refresh otomatis, Idempotency-Key |
| Pesan galat | `te(errKey(e))` |
| Teks | `t('kunci')` |
| Izin | `can('sales.invoices', 'create')` |
| Perusahaan aktif | `co.active`; **wajib ada di setiap `queryKey`** |
| Daftar berkursor | `paged()`, `More.svelte`, `Search.svelte` |
| Pilih pelanggan, pemasok, barang | `MasterSelect.svelte` |
| Pilih akun | `AcctOptions.svelte` di dalam `<select>` |
| Baris dokumen | `SalesLines.svelte` |
| Halaman laporan | `ReportPage.svelte`, `ReportSheet.svelte`, `StatementSheet.svelte` |
| Uang | `toCents`, `fmtCents`, `fmtMoney` (`money.ts`) |
| Tanggal hari ini | `todayISO()`; jangan `toISOString()`, bisa mundur sehari di WIB |
| Notifikasi dan konfirmasi | `notify()`, `ask()` (`alerts.svelte.ts`) |
| CSV dan cetak | `downloadCsv`, `excelText`, `loadAll`, `printPage` (`export.ts`) |

### Yang terjadi otomatis di semua halaman

`enhance.ts`, `SelectSearch.svelte`, `DatePicker.svelte`, dan `numfmt.ts` mengubah elemen HTML biasa. Jadi **tulis HTML standar**, jangan membuat komponen baru:

- tombol mendapat ikon sesuai kata aksinya; tombol aksi baris tabel menjadi ikon;
- label mengambang di atas isian;
- tabel dengan enam baris atau lebih mendapat bilah filter;
- `<select>` mendapat pencarian; `<input type="date">` mendapat kalender satu tema;
- `<input inputmode="decimal">` tampil berformat ribuan, tetapi nilainya tetap `1234567.50`.

Matikan dengan atribut `data-noicon`, `data-nofl`, atau `data-nofilter`.

### Contoh halaman

[purchase/expenses/+page.svelte](../source/web/src/routes/purchase/expenses/+page.svelte) adalah contoh terpendek yang lengkap: daftar berkursor, formulir, izin, dan penanganan galat. Salin polanya.

### Terjemahan

`id.ts` adalah sumbernya. Setiap kunci wajib ada dan terisi di `en.ts`, `ja.ts`, `ko.ts`, dan `zh.ts`. Kunci yang kurang menggagalkan `bun run check`; teks yang ditulis langsung di halaman, termasuk judul kolom CSV, menggagalkan `i18n.test.ts`. Setiap menu juga butuh keterangan `d.<label>`.

### Tema dan merek

Warna memakai kelas Tailwind dan token di `app.css`. Mode gelap lewat `data-theme="dark"` di elemen `<html>`. Warna merek klien menurunkan skala warna utama lewat `:root[data-brand]`. Periksa tampilan baru di mode terang dan gelap.

---

## 15. Resep menambah fitur

### Fitur lengkap dengan tabel baru

1. **Migrasi**: tabel dengan `company_id uuid NOT NULL`, RLS, policy standar, dan indeks yang diawali `company_id`.
2. **Service** di paket yang sesuai: validasi, lalu `s.co.Do(...)`. Periksa semua ID dari klien lewat SELECT.
3. **Jurnal** bila perlu: `postAuto`. Jenis dokumen baru didaftarkan di `DocTypes` (`numbering.go`).
4. **Log**: `activity.Log`. Bila layak menjadi peristiwa webhook, tambahkan ke `webhookEvents` **dan** `EVENT_GROUPS` di `apidocs.text.ts`.
5. **Galat bisnis baru**: deklarasikan `ErrX = errors.New("KODE")`, masukkan ke `domainErrs` (`rules.go`) supaya menjadi 422, dan tambahkan `err.KODE` di lima bahasa.
6. **Rute** di `*_http.go`, dipasang dari `Routes` di `ledger/http.go`.
7. **Izin**: pastikan awalan URL tercakup di `rbac.Tree`. Submenu baru hanya otomatis dimiliki perusahaan yang dibuat sesudahnya; perusahaan lama butuh migrasi untuk mengisi `role_permissions`.
8. **Danger Zone**: daftarkan tabel, jurnal, dan jenis nomornya di `clearModules`.
9. **Referensi API**: bangkitkan ulang kontraknya, lalu tulis penjelasannya di `apidocs.text.ts`.

   ```powershell
   go -C source/backend run ./cmd/apidocs
   ```

10. **Halaman** di `src/routes/...`, **menu** di `menu.ts`, dan **teks** di lima kamus.
11. **Test** untuk aturan bisnisnya, minimal satu kasus berhasil dan satu ditolak.
12. **CI lokal** (bagian 16), lalu perbarui `ROADMAP-SIAK.md` bila ada keputusan baru.

### Perubahan kecil

| Ingin | Ubah |
|---|---|
| Menambah kolom | Migrasi, struct dan SQL, bangkitkan apidocs, keterangan isian, halaman |
| Menambah kolom laporan | Fungsi laporannya, halaman, dan judul CSV di lima bahasa |
| Mengubah tarif pajak | Baris baru di `tax_rules`/`tax_codes` dengan `valid_from` baru; jangan menimpa baris lama |
| Membuka endpoint ke API publik | `APIRoutes` di `ledger/http.go` dengan scope yang sesuai |
| Menambah bahasa | Berkas kamus dan `locales` di `i18n/index.svelte.ts` |

### Gaya kode

- Teks, komentar, dan pesan commit memakai bahasa Indonesia; nama di kode memakai bahasa Inggris.
- Komentar menjelaskan **alasan**, bukan mengulang isi kode.
- Jalan pintas yang disengaja ditandai `shortcut: <batasannya>, <kapan harus diperbaiki>`.
- Jangan menambah dependensi untuk hal yang bisa diselesaikan beberapa baris.

---

## 16. Pengujian dan CI

Pengujian yang memakai database **dilewati diam-diam** bila `TEST_DATABASE_URL` kosong. Hasil hijau tanpa variabel itu tidak membuktikan RLS maupun aturan bisnis. Muat dulu dari `.env`:

```powershell
Get-Content .env | Where-Object { $_ -match '^TEST_' } | ForEach-Object { $k, $v = $_ -split '=', 2; Set-Item "env:$k" $v }
```

Lalu jalankan semua pemeriksaan, sama seperti di GitHub:

```powershell
powershell -File scripts/ci.ps1
```

Isinya `go build`, `go vet`, `go test`, `svelte-check`, `bun test`, dan build web. Satu pengujian saja:

```powershell
go -C source/backend test ./internal/ledger -run TestW13Sales -count=1 -v
```

- Test memakai database `siak_test`, bukan `siak`, dan membuat perusahaan baru setiap kali jalan. Pola persiapannya ada di `TestLedgerFlow` (`service_test.go`).
- `cmd/apidocs/main_test.go` gagal bila kontrak API usang atau ada rute yang tidak tercantum.
- `apidocs.test.ts` gagal bila ada endpoint atau isian tanpa penjelasan.
- Belum ada pengujian otomatis di browser. Perubahan tampilan harus dicek langsung.
- Angka akuntansi acuan ada di [SPEK-HITUNG-MANUAL.md](SPEK-HITUNG-MANUAL.md); uji skala di [UJI-SKALA.md](UJI-SKALA.md).

---

## 17. Konfigurasi (.env)

API mencari `.env` dari folder kerja ke atas. Variabel environment sungguhan selalu menang.

| Variabel | Bawaan | Keterangan |
|---|---|---|
| `DATABASE_URL` | **wajib** | Role `siak_app` |
| `DATABASE_OWNER_URL` | **wajib** | Role `siak`, untuk migrasi |
| `SECRET_KEY` | **wajib** | 32 byte base64. Jangan diganti setelah live |
| `HTTP_ADDR` | `:8083` | Alamat API |
| `REDIS_URL` | `redis://localhost:6390/0` | |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `WEB_BASE_URL` | `http://localhost:5203` | Dipakai tautan email; `https` membuat cookie `Secure` |
| `TRUSTED_PROXIES` | kosong | CIDR proxy di luar mesin ini yang `X-Forwarded-For`-nya dipercaya. Wajib diisi bila memakai Cloudflare |
| `SMTP_ADDR` | `localhost:1027` | Hanya STARTTLS (587); 465 belum didukung |
| `SMTP_USER`, `SMTP_PASSWORD` | kosong | Kosong = tanpa login |
| `MAIL_FROM` | nama bawaan `<noreply@localhost>` | Nama digantikan nama whitelabel bila diisi |
| `SSO_ISSUER`, `SSO_CLIENT_ID`, `SSO_CLIENT_SECRET`, `SSO_REDIRECT_URI` | kosong | `SSO_ISSUER` kosong = login Eraya mati |
| `SSO_PROVIDER` | kosong | `hr` = `SSO_ISSUER` adalah Eraya HR; lihat [PERALIHAN-LOGIN-HR.md](PERALIHAN-LOGIN-HR.md) |
| `PAYMENT_PROVIDER` | `sandbox` | `off` = on-premise tanpa batas paket. Jangan dipakai di server bersama |
| `FX_PROVIDER` | `freecurrencyapi` | `currencyapi` atau `off` |
| `FX_API_KEY`, `FX_BASE_URL` | kosong | Tanpa kunci, kurs diisi manual |
| `ALERT_WEBHOOK_URL` | kosong | Pemberitahuan bila migrasi gagal saat start |
| `TEST_DATABASE_URL`, `TEST_DATABASE_OWNER_URL` | kosong | Hanya untuk pengujian |

---

## 18. Aplikasi desktop

`source/web/src-tauri` adalah pembungkus Windows. Pengguna mengisi alamat server sekali, lalu jendela memuat web dari sana, jadi perubahan web **tidak** butuh rilis desktop.

Server mengenali aplikasi ini dari kata `IASkuDesktop` di User-Agent (`tauri.conf.json`). Jangan dihapus, karena dipakai pembatasan perangkat. Cara build, versi bermerek klien, dan penandatanganan ada di [TAURI.md](TAURI.md).

---

## 19. Deployment dan operasional

| Jalur | Untuk | Panduan |
|---|---|---|
| aaPanel | VPS sendiri; API lewat systemd, PostgreSQL dan Redis di Docker | [DEPLOY-AAPANEL.md](../source/deploy/aapanel/DEPLOY-AAPANEL.md) |
| Staging | Semua di Docker Compose, Caddy, WAL + PITR | [README staging](../source/deploy/staging/README.md) |

**Urutan update aaPanel** (`update-ias.sh`): ambil kode → build → backup database → ganti binary → ganti web → restart (migrasi otomatis) → tunggu `/readyz`.

| Pemeriksaan | Arti |
|---|---|
| `/healthz` | API hidup dan database tersambung; boleh publik |
| `/readyz` | Database, Redis, dan migrasi siap; hanya dari dalam server |

- Log berupa JSON ke stdout. Di aaPanel: `journalctl -u siak-api`.
- API aman dijalankan lebih dari satu instance untuk webhook (baris diklaim dengan kunci). Penjadwal kurs berjalan di setiap instance, sehingga kuota provider terpakai berlipat.
- Backup lokal: `scripts/backup.ps1`. Uji pulih: `scripts/restore-test.ps1`. Pemulihan ke titik waktu: [PITR.md](../source/deploy/staging/PITR.md).
- Satu instalasi = satu merek. Klien whitelabel memakai instalasi sendiri.

---

## 20. Masalah dan batasan yang diketahui

### Perlu diperbaiki

1. **Sebagian perubahan memakai izin modul `settings` secara umum**, sehingga izin pengaturan mana pun meloloskannya: pengaturan penjualan, pembelian, aset, dan gaji; anggaran; profil pajak; pemegang saham; pembuatan dan persetujuan periode. Khusus penjualan dan pembelian, layar peran menampilkan `sales.settings` dan `purchase.settings`, tetapi server tidak memakainya. Memindahkannya perlu keputusan lebih dulu, karena peran `staff` bawaan memiliki kedua izin itu.
2. **Compose staging tidak meneruskan** `PAYMENT_PROVIDER`, `FX_*`, `SMTP_USER`, dan `SMTP_PASSWORD` ke API.
3. **Alamat pembaruan desktop** di `tauri.conf.json` masih placeholder.

### Batasan yang disengaja

Cari `shortcut:` di kode untuk daftar terkini. Yang terpenting:

- Login tetap diizinkan tanpa pembatas laju bila Redis mati.
- Batas waktu tanpa aktivitas hanya ditegakkan di browser.
- Laporan membaca seluruh baris jurnal di rentangnya: 1–3 detik pada 2 juta baris.
- Email faktur berupa teks tanpa lampiran PDF.
- Eliminasi grup tidak menghitung laba persediaan yang belum terealisasi.
- Pembayaran langganan baru mode sandbox.
- Format Coretax belum diuji dengan unggahan nyata: [UJI-UNGGAH-CORETAX.md](UJI-UNGGAH-CORETAX.md).
- Sebagian aturan pajak masih `needs_review` dan belum dikonfirmasi konsultan: [RILIS-KANDIDAT.md](RILIS-KANDIDAT.md).

---

## 21. Pemecahan masalah saat development

| Gejala | Penyebab dan solusi |
|---|---|
| `SECRET_KEY must be 32 bytes` | Isi `SECRET_KEY` di `.env` (bagian 3, langkah 4) |
| `role siak_app missing` | Volume database dibuat tanpa skrip `initdb`. Buat role-nya manual, atau hapus volume bila datanya boleh hilang |
| Query mengembalikan nol baris padahal ada data | Tidak lewat `Do`/`WithCompany`, sehingga RLS menyaring semuanya |
| `new row violates row-level security policy` | `company_id` berbeda dari perusahaan aktif, atau mengubah jurnal yang sudah diposting |
| `PERIOD_NOT_FOUND` | Periode tahun itu belum dibuat di Pengaturan → Periode |
| `PERIOD_CLOSED` | Periode sudah diajukan atau ditutup |
| Kunci API ditolak dengan `ip_not_allowed` padahal IP-nya terdaftar | Ada proxy lain di depan (misalnya Cloudflare) yang belum masuk `TRUSTED_PROXIES` |
| `forbidden` padahal perannya benar | Awalan URL jatuh ke submenu lain, atau perangkat dibatasi |
| `no_company` | Token belum memuat perusahaan aktif |
| Test database `SKIP` | Muat `TEST_*` (bagian 16) |
| `apidocs.gen.json usang` | Jalankan `cmd/apidocs` |
| `i18n.test.ts` gagal | Ada teks langsung di halaman, atau kunci kurang di salah satu bahasa |
| Login berhasil lalu keluar lagi | Web dan API beda origin, atau `WEB_BASE_URL` `https` padahal diakses lewat `http` |
| Email tidak masuk | Buka Mailpit di http://localhost:8027 |
| Kurs kosong | `FX_API_KEY` belum diisi; masukkan kurs manual |

---

## 22. Istilah

| Istilah | Arti |
|---|---|
| Akun buku besar (`gl_accounts`) | Pos pencatatan seperti Kas atau Piutang; bukan akun login |
| Bagan akun / COA | Daftar semua akun buku besar satu perusahaan |
| Jurnal, posting | Catatan debit = kredit; posting mengesahkan dan menguncinya |
| Akun nominal | Pendapatan dan beban; dinolkan saat tutup tahun |
| Akun kontra | Akun pengurang, misalnya akumulasi penyusutan |
| Buku pembantu | Rincian per pelanggan, pemasok, atau barang di balik satu akun |
| HPP | Harga pokok penjualan |
| Nota kredit / nota debit | Koreksi atau retur penjualan / pembelian |
| Konsinyasi | Barang titipan milik pihak lain |
| Prive | Pengambilan pribadi pemilik |
| NPWP, NITKU | Nomor pokok wajib pajak; nomor identitas tempat usaha |
| PKP | Pengusaha kena pajak, boleh memungut PPN |
| DPP | Dasar pengenaan pajak |
| NSFP | Nomor seri faktur pajak |
| PPh 21 / 23 / 26 / 4(2) | Pajak penghasilan karyawan / jasa / luar negeri / final |
| TER, PTKP | Tarif efektif rata-rata; penghasilan tidak kena pajak |
| Coretax | Sistem administrasi pajak DJP |
| NTPN | Nomor bukti setoran pajak |
| Tenant | Perusahaan, dalam konteks isolasi data |

---

## 23. Dokumen lain

| Dokumen | Isi |
|---|---|
| [AGENTS.md](../AGENTS.md) | Keputusan terkunci dan konvensi, ringkas |
| [DEV-ENV.md](DEV-ENV.md) | Lingkungan dev, data contoh, kurs |
| [PRD Accounting](../workspace/prd/PRD-SIAK-Accounting.md), [PRD Pajak](../workspace/prd/PRD-SIAK-Pajak.md) | Kebutuhan; kode `FR-…` dan `NFR-…` di komentar merujuk ke sini |
| [ROADMAP-SIAK.md](../workspace/prd/ROADMAP-SIAK.md) | Jadwal dan **alasan setiap keputusan**; cari "Keputusan" + nama fitur |
| [ROADMAP-COA-V2.md](../workspace/prd/ROADMAP-COA-V2.md) | Rancangan bagan akun lima kelas |
| [PANDUAN-PENGGUNA.md](PANDUAN-PENGGUNA.md) | Cara memakai aplikasi; berguna untuk memahami alur bisnis |
| [TAURI.md](TAURI.md) | Aplikasi desktop |
| [RILIS-KANDIDAT.md](RILIS-KANDIDAT.md) | Yang sudah dan belum teruji |

Kredensial dev dan produksi disimpan di berkas `docs/AKUN-*.md` yang tidak ikut Git. Minta ke pengelola proyek; jangan pernah di-commit.
