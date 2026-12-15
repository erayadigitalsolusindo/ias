Kamu melanjutkan proyek **SIAK Accounting**: software akuntansi & pajak online untuk UKM Indonesia (produk mandiri, setara Accurate Online). Folder kerja: `D:\Coding\apps\eraya_accounting`. Domain produksi: `accounting.erayadigital.co.id`. Bahasa komunikasi: Indonesia; identifier kode: Inggris.

## Baca dulu (urut)
1. `workspace/prd/PRD-SIAK-Accounting.md` (PRD induk v0.4, terutama §5, §5a, §6, §7.1–7.2, §8)
2. `workspace/prd/ROADMAP-SIAK.md` (jadwal; tugasmu = **R0, Minggu 1**)
3. `workspace/prd/PRD-SIAK-Pajak.md` hanya bila perlu (pajak baru dikerjakan di R2+)

## Keputusan yang sudah dikunci (jangan diperdebatkan ulang)
- Produk **berdiri sendiri**, tanpa ketergantungan ke produk lain mana pun. Jangan menyalin atau merujuk skema produk lain; Lampiran A PRD hanya petunjuk titik awal inti buku besar untuk R1, bukan untuk W1.
- Stack: **Go** (modular monolith, `chi`, `pgx/v5`, `sqlc`, `goose`, `slog`, validator), **PostgreSQL 16** dengan **RLS per `company_id`**, **Redis**, **SvelteKit SPA** (`adapter-static`) + TanStack Query + **Tailwind v4** + bits-ui + zod, template UI **Dreams Core** (acuan visual, jangan memakai JS bawaan template), i18n **id (sumber) / en**.
- Model: Akun (orang) ─ Keanggotaan ─ **Organisasi** (pemilik langganan) ─ **Perusahaan** (satu set buku, satu COA). Satu organisasi boleh banyak perusahaan. NPWP perusahaan **opsional**. Mata uang fungsional **selalu IDR**.
- Login dua jalur: **Eraya SSO** (OIDC Authorization Code + PKCE S256, token RS256, di `D:\Coding\apps\sso_eraya`) **dan akun SIAK sendiri** (email+password, verifikasi email, MFA TOTP + kode pemulihan). Ditautkan lewat email terverifikasi; identitas SSO disimpan sebagai `(issuer, sub)`.
- Invariant (dari PRD §8): `company_id` dan user diambil dari token di server, bukan dari body; uang `NUMERIC(18,2)`; satu use-case = satu transaksi DB; aturan bisnis di service Go (bukan trigger); posted jurnal immutable; log aktivitas append-only dalam transaksi yang sama; tanpa secret di repo.
- Teks UI tidak boleh ditulis langsung di komponen: pakai kamus i18n.

## Lingkungan dev yang sudah ada
- SSO dev: issuer `http://localhost:5202` (Go di :8082 lewat proxy Vite; PostgreSQL SSO di :5434; Redis :6381; Mailpit UI :8026). Pastikan SSO berjalan (`go run ./cmd/server` di sso_eraya, UI `bun run dev` port 5202) sebelum menguji login Eraya. Akun uji ada di `D:\Coding\apps\sso_eraya\AKUN.md`.
- Klien OIDC SIAK **sudah terdaftar** di SSO lokal. Nilainya ada di `D:\Coding\apps\eraya_accounting\.env` (`SSO_ISSUER`, `SSO_CLIENT_ID`, `SSO_CLIENT_SECRET`, `SSO_REDIRECT_URI=http://localhost:5203/auth/eraya/callback`). **Jangan mencetak secret ke chat/log/commit.** `.env` sudah di `.gitignore`; buat `.env.example` tanpa nilai rahasia.
- Port dev SIAK: web **5203**, API **8083** (usulan; ubah bila bentrok). Port lain yang terpakai di mesin: 5200 (aplikasi lain), 5201, 5202, 5433, 5434, 6379, 6380, 6381, 6969, 8082, 3307 — pilih port PostgreSQL/Redis SIAK yang tidak bentrok (mis. PG 5440, Redis 6390).
- Toolchain: Go 1.27, Bun, Docker tersedia. OS Windows 11; shell PowerShell/Git Bash.

## Tugas sesi ini: R0 · Minggu 1 — Kerangka
Kerjakan checklist W1 di roadmap:
1. Struktur repo `source/{backend,web,deploy}` + `docs/`; `AGENTS.md` aturan proyek (singkat, tiru gaya: peta dokumen, keputusan terkunci, konvensi).
2. Backend Go: modul `siak`, `cmd/api`, config dari env (`.env` via loader; env sungguhan menimpa), `slog`, router `chi`, `pgx` pool, helper transaksi `WithCompany(ctx, pool, companyID, fn)` yang men-set `app.company_id` untuk RLS, `goose` migration tertanam yang berjalan saat start, endpoint `/healthz`.
3. Docker compose dev: PostgreSQL 16 + Redis; **peran DB non-pemilik `siak_app`** untuk aplikasi (agar RLS benar-benar berlaku; migration jalan sebagai pemilik).
4. Web SvelteKit SPA + Tailwind v4 + Dreams Core (salin hasil build CSS template dari `D:\Coding\apps\aciraba_newgen\reference\template` **hanya sebagai aset visual** bila perlu; jangan salin kode aplikasi lain), i18n id/en, TanStack Query, halaman login kosong + layout dasar.
5. CI (GitHub Actions atau skrip lokal): `go build`, `go vet`, `go test`, `svelte-check`, build web.
6. Satu test integrasi RLS kecil sebagai fondasi (dua `company_id`, query lewat `siak_app`, data tidak bocor) — di-SKIP bila env DB tak ada, dan **jangan menyatakan hijau tanpa env itu**.

**Di luar lingkup sesi ini:** login (W2), perusahaan/peran (W3), COA/jurnal (R1), pajak, kurs.

## Cara kerja
- Gunakan daftar tugas; kerjakan berurutan; verifikasi dengan menjalankan build/test sungguhan dan laporkan hasil apa adanya (termasuk yang gagal/di-skip).
- Jangan commit/push kecuali diminta. Repo ini belum git; tanyakan sebelum `git init`.
- Jangan menyentuh folder `D:\Coding\apps\aciraba_newgen` dan `D:\Coding\apps\sso_eraya` selain membaca (kecuali diminta).
- Akhir sesi: perbarui centang di `workspace/prd/ROADMAP-SIAK.md`, tulis ringkasan keputusan baru, dan sebut langkah berikutnya (W2).
