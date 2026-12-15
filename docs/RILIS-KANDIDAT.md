# Rilis kandidat R3b (W37)

Status per 2026-12-15. Dokumen ini jujur tentang apa yang sudah teruji dan apa yang belum; bukan pernyataan siap produksi.

## Isi
Buku besar + jurnal immutable, penjualan/pembelian/persediaan/konsinyasi, multi-mata uang + kurs + revaluasi, pajak (faktur keluaran/masukan, bukti potong, setoran, rekap SPT, ekspor/impor XML Coretax, kalender, UMKM), PPh 21 (TER, Desember, DTP, honorarium), PPh 26, bukti potong 1721-A1, aset tetap (komersial + laporan fiskal), anggaran, pusat biaya/laba, laporan kustom, pinjaman pembiayaan, ekuitas + laporan perubahan ekuitas. Rincian per minggu: `workspace/prd/ROADMAP-SIAK.md`.

## Cara memeriksa
```powershell
docker compose -f source/deploy/docker-compose.dev.yml up -d
# muat .env ke environment (TEST_DATABASE_URL dan TEST_DATABASE_OWNER_URL wajib, bila tidak test DB di-SKIP)
powershell -File scripts/ci.ps1
```
Hasil terakhir: `go build`, `go vet`, `go test ./...` (termasuk `internal/ledger` ±90 dtk), `bun run check` (0 galat/0 peringatan), `bun run build` hijau. Beban bersamaan: lihat `docs/UJI-SKALA.md`.

## Gerbang R3b — belum terpenuhi seluruhnya
| Butir | Status |
|---|---|
| Setara Accurate dasar untuk UKM dagang/jasa PKP | Fitur ada; belum dibandingkan dengan pengguna nyata (beta tertutup belum mulai) |
| Aturan PPh 21 `verified` | TER (125 baris) dicek ke lampiran PP 58/2023 dan PDF DJP; konfirmasi konsultan pajak belum |
| Aturan PPh 26 `verified` | Tarif 20% dan P3B ≤ 20% dari ketentuan umum; belum dikonfirmasi konsultan |
| Aturan penyusutan `verified` | **Belum.** Tarif tidak ditanam; perusahaan mengimpor dari lampiran PMK 72/2023 dengan sumbernya. Hitungan bulanan adalah perkiraan dari ketentuan tahunan |

## Belum dikerjakan / belum diuji
- **Unggah nyata ke Coretax** (W28): butuh akun Coretax perusahaan uji; ekspor masih templat SIAK, bukan skema resmi DJP; belum ada Excel.
- **Staging** belum dideploy ke host nyata; WAL dan base backup belum keluar host (RPO masih 24 jam); klien OIDC produksi belum ada.
- **Skala:** laporan agregat diukur sampai 2 juta baris (1–3 dtk). Beban bersamaan hanya diukur pada perusahaan kecil.
- **Aset:** aset lama dengan akumulasi awal, pemindahan antar cabang, perolehan dari tagihan valas/nota debit.
- **Pusat biaya:** label hanya di jurnal manual; jurnal otomatis dokumen tidak berlabel. Tanpa alokasi antar pusat.
- **Pinjaman:** tanpa pelunasan dipercepat, denda, atau koreksi (hanya jurnal balik).
- **Pajak:** kalender jatuh tempo masih perlu verifikasi P5; faktur masukan impor, ekspor, pemungut, dan pembetulan *replace* belum dijadwalkan; slip 1721-A1 pengganti belum ada.
- **Penagihan langganan** masih mode sandbox; email faktur belum memuat lampiran PDF.
- Uji layar W35–W37 dilakukan lewat skrip JavaScript di browser pada DB salinan, bukan klik tangan; tampilan di perangkat seluler belum dicek.
