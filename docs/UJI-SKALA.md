# Uji skala (W10)

Tujuan: mengukur laporan pada perusahaan dengan **1.000.000 jurnal posted / 2.000.000 baris jurnal** (3 tahun, 20 akun) sebagai role aplikasi `siak_app` (RLS aktif; `count(*)` terlihat 1.000.000 hanya setelah `app.company_id` diisi).

Cara ulang (DB uji `siak_test`, bukan DB dev): `scripts/scale-seed.sql` (pemilik) → `scripts/scale-explain.sql` (siak_app, ID perusahaan disesuaikan) → `scripts/scale-clean.sql`. Pengisian 1 juta jurnal memakan sekitar 2,5 menit.

Lingkungan: PostgreSQL 16 di Docker pada mesin pengembang, `work_mem` bawaan, cache hangat. Satu kali ukur, bukan rata-rata; pakai sebagai orde besaran, bukan janji SLA.

| Query | Waktu eksekusi | Rencana |
|---|---|---|
| Neraca saldo setahun (sebelum perbaikan) | 6,8 dtk | seq scan 2 juta baris + 2 juta index scan ke jurnal + sort ke disk |
| Neraca saldo setahun (sesudah perbaikan) | **3,0 dtk** | hash join baris↔jurnal, sort ke disk 83 MB |
| Neraca per tanggal | 0,85 dtk | parallel seq scan |
| Laba rugi setahun | 1,5 dtk | parallel seq scan |
| Saldo nominal untuk jurnal penutup | 1,5 dtk | parallel seq scan |
| Buku besar satu akun (100 ribu baris), halaman 1 | 0,12 dtk | index scan akun + window |
| Daftar jurnal halaman 1 | 0,5 ms | index scan keyset |

Perbaikan yang diterapkan: neraca saldo menggabungkan baris dan jurnal dengan inner join di subquery (6,8 → 3,0 dtk).

Temuan yang belum diperbaiki (jujur):
- Semua laporan agregat membaca seluruh baris jurnal rentang itu (waktu naik linear terhadap jumlah baris). Pada 2 juta baris masih 1–3 dtk; di atas itu perlu tabel saldo ringkas per akun per bulan, atau denormalisasi `journal_date`/`status` ke `journal_lines`. Belum dikerjakan karena belum ada tenant sebesar itu.
- Buku besar menghitung saldo berjalan lewat window atas seluruh rentang di tiap halaman; biaya naik dengan jumlah baris akun, bukan ukuran halaman. Akun 100 ribu baris masih 0,12 dtk.
- Tidak diukur: ukuran jauh di atas 2 juta baris, dan laporan gabungan organisasi (menjalankan dua kueri per perusahaan).

## Beban bersamaan (W37)

Alat: `source/backend/cmd/loadtest` (hanya membaca, tidak menulis data). Sandi lewat env `LOADTEST_PASSWORD`, bukan argumen.
```powershell
$env:LOADTEST_PASSWORD='...'; cd source/backend; go run ./cmd/loadtest -base http://localhost:8084 -email penguji@example.test -c 20 -d 30s
```
Sembilan endpoint baca digilir (akun, daftar jurnal, neraca saldo, laba rugi, neraca, anggaran, perubahan ekuitas, daftar aset, laporan kustom).

Hasil 2026-12-15 (API lokal + salinan DB dev, **perusahaan kecil** dengan beberapa jurnal, 20 pengguna bersamaan, 20 dtk): ±25.500 permintaan, **0 galat**, p50 11–15 ms, p95 32–37 ms, maks ±1,1 dtk (permintaan pertama tiap pengguna, pembukaan koneksi). Ini membuktikan pool koneksi, RLS per transaksi, dan tidak ada kunci yang saling menahan di jalur baca; **bukan** ukuran kapasitas pada data besar — untuk itu pakai angka di atas (2 juta baris: 1–3 dtk per laporan agregat), dan beban bersamaan pada perusahaan sebesar itu belum diukur.

## Daftar dokumen berkursor (2026-12-16)

200.000 faktur dan 500 pelanggan dalam satu perusahaan (`siak_test`, role `siak_app`, satu kali ukur): halaman tengah berisi 101 faktur **0,6 ms**, lewat `sales_invoices_list_idx`. Bila hampir semua faktur milik satu pelanggan, perencana memilih indeks pelanggan lalu menyortir (±40 ms). Daftar lain memakai pola indeks yang sama tetapi tidak diukur.
