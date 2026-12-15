# Rancangan Modul Manufaktur (SIAK Accounting)

> Status: **USULAN — menunggu konfirmasi pengguna.** Belum ada kode/migration yang ditulis.
> Dasar: PRD §10–11 (manufaktur = add-on R4, FR-IN-07 hanya BOM sederhana). Pengguna meminta manufaktur penuh, dikerjakan bertahap.
> Pakai ulang: `applyMove` (`inventory.go`), pola dokumen stok `assembly` (`inventory_docs.go`), `item_bom` (`inventory_master.go`), `company.Service.Do`, `postAuto`, `activity.Log`.

## 1. Yang sudah ada dan tetap dipakai
- `item_bom(parent_id, component_id, qty)` — kebutuhan per 1 satuan dasar induk (maks 50 komponen, tanpa batch).
- Dokumen stok `assembly`: satu langkah (komponen keluar, barang jadi masuk pada total biaya komponen; jurnal hanya antar akun persediaan). **Tetap ada** untuk perakitan sederhana tanpa WIP; manufaktur penuh = jalur terpisah (work order).
- `stock_moves` append-only; `kind` dibatasi CHECK → butuh kind baru: `wo_issue`, `wo_return`, `wo_output`, `wo_byproduct`, `wo_scrap_in` (hanya bila scrap dipulihkan).
- Metode nilai persediaan average/FIFO dari `inventory_settings` berlaku apa adanya.

## 2. Keputusan desain (usulan)
1. **WIP = akun GL + saldo per work order**, bukan barang/gudang. Alasan: WIP tak punya qty fisik yang dihitung; nilainya = biaya terkumpul per WO. Barang setengah jadi (semi-finished) adalah **barang stok biasa** yang dibuat oleh WO sendiri lalu dipakai WO lain (BOM bertingkat lewat WO terpisah, tanpa ledakan BOM otomatis di tahap awal).
2. **Satu WO = satu barang jadi utama** + nol atau lebih hasil sampingan/scrap.
3. **Biaya**: bahan (aktual dari `applyMove`), tenaga kerja (diinput manual per WO: jam × tarif atau nominal), overhead (dibebankan dengan tarif per jam kerja atau % dari tenaga kerja; tarif di pengaturan). Semua masuk WIP.
4. **Hasil sampingan** dinilai dari nilai tetap per satuan yang diinput saat selesai (nilai realisasi bersih); **scrap** nilainya nol ke persediaan, seluruh biayanya menjadi beban scrap (kecuali dipulihkan sebagai barang dengan nilai).
5. **Biaya standar** opsional per barang jadi: `std_material`, `std_labor`, `std_overhead` per satuan. Bila ada, barang jadi masuk persediaan **pada biaya standar × qty**, sisa WIP dipecah ke akun selisih (bahan/tenaga kerja/overhead). Bila tidak ada, barang jadi masuk pada biaya aktual (WIP dikosongkan penuh).
6. WO selesai → **immutable**; koreksi lewat WO/penyesuaian baru. Pembatalan hanya dari `draft`, atau `released` bila belum ada pemakaian (kalau sudah ada, harus dikembalikan dulu lewat pengembalian bahan).
7. Izin: pakai modul izin `inventory` yang ada (lihat = view, buat/ubah = edit/create, selesai/tutup = approve) — tanpa izin baru di tahap 1.

## 3. Tabel (migration `00035_manufacturing.sql`, semua bertenant + RLS + `NULLIF`)
| Tabel | Isi |
|---|---|
| `mfg_settings` | `company_id` PK; `wip_account_id` (aset), `labor_applied_account_id` (pendapatan/kontra beban, kredit upah dibebankan), `overhead_applied_account_id`, `scrap_loss_account_id` (beban), `var_material/labor/overhead_account_id` (beban), `overhead_rate`, `overhead_basis` (`labor_hour`\|`labor_cost`\|`none`) |
| `production_orders` | id, number (penomoran lewat `numbering`), `status` (`draft`\|`released`\|`completed`\|`cancelled`), `item_id` (barang jadi), `planned_qty`, `produced_qty`, `warehouse_id` (sumber bahan), `output_warehouse_id`, tanggal rencana/mulai/selesai, `costing` (`actual`\|`standard`), `wip_value` (denormalisasi, dijaga service), dims, memo, `release_journal_id`?—tidak dipakai; jurnal per kejadian di tabel kejadian |
| `production_materials` | WO, `component_id`, `planned_qty` (snapshot BOM × qty rencana, bisa diubah saat draf), `issued_qty`, `issued_value` |
| `production_events` | log biaya append-only per WO: `kind` (`issue`\|`return`\|`labor`\|`overhead`\|`complete`), tanggal, jumlah, `journal_id`, rujukan stock_moves via `source_type='production_order'`, `source_id` |
| `production_outputs` | hasil per WO: `kind` (`main`\|`byproduct`\|`scrap`), `item_id` (null untuk scrap tanpa barang), `qty`, `unit_value`, `value` |
| `item_std_costs` | `item_id` PK, `material`, `labor`, `overhead` (NUMERIC(18,2) per satuan dasar) |
| `item_bom_outputs` (opsional T3) | BOM hasil sampingan: induk, barang, qty per 1 induk, nilai standar |

Uang `NUMERIC(18,2)`, qty seperti stok (`NUMERIC(18,4)`, dihitung dalam 1e-4 integer di kode seperti `q4`). `production_events`: hanya INSERT/SELECT untuk `siak_app`.

## 4. Jurnal otomatis (semua lewat `postAuto`, satu transaksi dengan pergerakan stok dan `activity.Log`)
| Kejadian | Debit | Kredit |
|---|---|---|
| Pemakaian bahan (issue) | WIP | Persediaan komponen (akun per barang) — nilai dari `applyMove` |
| Pengembalian bahan | Persediaan komponen | WIP |
| Tenaga kerja | WIP | Akun lawan pilihan pengguna (utang gaji/kas) **atau** `labor_applied` |
| Overhead dibebankan | WIP | `overhead_applied_account` |
| Selesai (aktual) | Persediaan barang jadi (biaya aktual setelah dikurangi nilai hasil sampingan) ; Persediaan hasil sampingan (nilai tetap) ; Beban scrap | WIP (seluruh saldo WO) |
| Selesai (standar) | Persediaan barang jadi (std × qty) ; hasil sampingan ; Beban scrap ; selisih bahan/TK/overhead (D atau K) | WIP (seluruh saldo WO) |

Invarian yang diuji: (a) tiap jurnal seimbang; (b) setelah WO selesai saldo WIP WO = 0; (c) Σ saldo akun WIP di buku besar = Σ `wip_value` WO berstatus `released`; (d) nilai `stock_balances` per akun persediaan = saldo GL (invarian yang sudah ada untuk stok tetap berlaku); (e) Σ debit persediaan hasil + scrap + selisih = Σ kredit WIP; (f) WO selesai tak bisa diubah.

## 5. API (`/api/manufacturing/…`, handler di `ledger`, pola `http.go`)
- `GET/PUT /settings`
- `GET /orders?status=` · `POST /orders` (draf; bahan diambil dari BOM) · `GET /orders/{id}` (detail + bahan + biaya + hasil) · `PUT /orders/{id}` (draf saja) · `POST /orders/{id}/release` · `POST /orders/{id}/cancel`
- `POST /orders/{id}/issue` (bahan, boleh parsial/lebih dari BOM) · `POST /orders/{id}/return`
- `POST /orders/{id}/labor` · `POST /orders/{id}/overhead`
- `POST /orders/{id}/complete` (qty jadi, hasil sampingan, scrap)
- `PUT /items/{id}/std-cost` · `GET /items/{id}/std-cost`
- Laporan: `GET /reports/mfg-cost?from=&to=` (biaya per WO: bahan/TK/overhead/total, qty, biaya per satuan), `GET /reports/mfg-variance` (standar vs aktual per WO/barang), `GET /reports/wip` (saldo WIP per WO, cocok dengan GL)

## 6. Layar (SvelteKit, teks via `i18n` id/en)
`/manufacturing` (daftar WO + filter status) · `/manufacturing/new` · `/manufacturing/[id]` (tab: Ringkasan, Bahan, Biaya, Hasil; tombol Rilis/Pakai bahan/Selesai) · `/manufacturing/settings` · `/reports/mfg-cost`, `/reports/mfg-variance`, `/reports/wip` · kolom biaya standar di form barang. Menu baru "Manufaktur" di sidebar.

## 7. Tahap kerja (tiap tahap: migration bila perlu, service, API, layar, test di `internal/ledger`, `go test ./...`, `npm run check`, `npm run build`, ROADMAP)
| Tahap | Cakupan | Test inti |
|---|---|---|
| **M1** | Pengaturan + WO (draf/jalan/selesai/batal), pemakaian & pengembalian bahan, selesai dengan biaya **aktual**, akun WIP | jurnal seimbang; WIP=0 saat selesai; stok & GL cocok; isolasi RLS; batal/immutable |
| **M2** | Tenaga kerja + overhead dibebankan | WIP = bahan+TK+OH; biaya per satuan barang jadi |
| **M3** | Hasil sampingan + scrap | alokasi biaya; selisih pembulatan masuk barang utama |
| **M4** | Biaya standar + selisih (bahan/TK/OH) | Σ selisih = aktual − standar; WIP tetap 0 |
| **M5** | Laporan biaya produksi, selisih, WIP + ekspor CSV | angka laporan = GL |

Tiap tahap dikerjakan dan dilaporkan terpisah.

## 8. Di luar cakupan (dicatat, bukan dibangun)
Routing/stasiun kerja dan kapasitas, MRP/perencanaan kebutuhan, ledakan BOM bertingkat otomatis, versi/revisi BOM, WO berbatch/seri untuk **komponen** (BOM sekarang menolak komponen berbatch; hasil boleh berbatch pada tahap lanjut), mata uang asing pada WO, subkontrak.

## 9. Pertanyaan terbuka (butuh keputusan pengguna)
1. **Biaya standar (M4)**: input manual `std_material/labor/overhead` per barang (usulan), atau dihitung dari BOM × biaya komponen terakhir?
2. **Tenaga kerja**: input manual per WO (usulan, tanpa integrasi payroll) — atau ditarik dari modul payroll/karyawan?
3. **Scrap**: seluruhnya jadi beban (usulan) — setuju, atau scrap yang bisa dijual masuk sebagai hasil sampingan bernilai?
4. **Pemakaian bahan**: manual saat WO jalan (usulan), plus opsi "backflush" (bahan otomatis menurut BOM saat selesai)?
5. **Add-on/paywall**: modul langsung terbuka untuk semua perusahaan (usulan; flag add-on ditunda ke penagihan), atau diberi saklar per perusahaan sekarang?
