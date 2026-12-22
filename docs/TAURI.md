# Aplikasi desktop (Tauri) — `source/web/src-tauri`

Pembungkus Windows untuk IAS, supaya RS/instansi yang melarang browser tetap bisa pakai. Bukan web baru: jendela native cuma memuat alamat IAS yang sudah ada (web + API tetap jalan seperti biasa, satu origin lewat reverse proxy seperti sekarang) — tidak ada perubahan di `source/web` atau `source/backend`.

## Cara kerja
`src-tauri/shell/index.html` adalah satu-satunya aset lokal: saat pertama dibuka ia minta alamat IAS (mis. `ias.erayadigital.co.id`), menyimpannya (localStorage milik jendela), lalu mengarahkan jendela ke sana. Start berikutnya langsung ke alamat tersimpan. Tombol **Ctrl+Alt+G** mengembalikan ke layar isi alamat (kalau salah ketik atau pindah instansi); alamat lama tetap tersimpan sampai yang baru dikirim. Jendela tidak punya menu, jadi layar penuh benar-benar penuh.

Zoom seperti di browser: **Ctrl +**, **Ctrl −**, **Ctrl + roda mouse**, dan **Ctrl+0** untuk kembali ke 100%. Persentasenya tampil sebentar di atas layar dan tingkat zoom diingat di komputer itu (berkas `zoom` di `%LOCALAPPDATA%\co.id.erayadigital.iasku`). Kodenya `remember_zoom` di `src/lib.rs`.

Server mengenali aplikasi ini dari kata `IASkuDesktop` di `userAgent` (`tauri.conf.json`); dipakai hak akses perangkat per anggota (`rbac.WithPlatform`). Jangan dihapus. Versi 0.1.0 belum mengirimnya, jadi dianggap website.

## Menjalankan / build
```powershell
cd source/web
bunx tauri dev      # jendela native, hot-reload shell/index.html
bunx tauri build     # installer NSIS di src-tauri/target/release/bundle/nsis
```
Instalasi benar-benar tanpa klik (GPO/skrip IT): `IAS_x.y.z_x64-setup.exe /S`.

## Versi bermerek klien (whitelabel)
```powershell
cd source/web
node scripts/build-desktop-brand.mjs --name "Klien Finance" --url https://keuangan.klien.co.id --icon logo-persegi.png --id id.co.klien.finance
```
Menghasilkan installer dengan nama, ikon, penerbit, dan alamat klien; berkas di repo tidak berubah. `--id` harus unik per klien dan tidak boleh diganti setelah dirilis. `--icon` PNG persegi, sebaiknya 1024×1024. Pembaruan otomatis mati kecuali diberi `--update-url` (lalu setel `TAURI_SIGNING_PRIVATE_KEY` seperti di bawah), supaya aplikasi klien tidak terganti menjadi IAS. Installer belum ditandatangani sertifikat kode, jadi Windows SmartScreen bisa memberi peringatan.

## Pembaruan otomatis diam-diam
`src-tauri/src/lib.rs` mengecek pembaruan tiap start lewat `tauri-plugin-updater`, unduh + pasang tanpa dialog (`installMode: "quiet"` di `tauri.conf.json`), lalu restart sendiri. Gagal cek (offline) dibiarkan, dicoba lagi start berikutnya.

Butuh server statis yang menyajikan `latest.json` + installer `.exe`-nya (lihat "Rilis pembaruan" di bawah). Isi `plugins.updater.endpoints` di `tauri.conf.json` dengan alamat `latest.json` itu — **masih placeholder** `REPLACE-WITH-UPDATE-SERVER-URL`, ganti sebelum merilis ke pengguna.

## Kunci penanda tangan updater
`src-tauri/iasku-updater.key` (privat, **git-ignored**, jangan pernah dibagikan) + `iasku-updater.key.pub` (sudah ditempel sebagai `pubkey` di `tauri.conf.json`). Dibuat tanpa kata sandi — simpan berkas `.key` di tempat aman di luar repo (mis. password manager tim); tanpa berkas ini build baru tidak bisa ditandatangani dan updater menolaknya.

## Rilis pembaruan (versi baru)
1. Naikkan `version` di `src-tauri/tauri.conf.json`.
2. Build dengan tanda tangan (`createUpdaterArtifacts: true` di config menghasilkan `.sig` otomatis):
   ```powershell
   $env:TAURI_SIGNING_PRIVATE_KEY = (Get-Content src-tauri/iasku-updater.key -Raw)
   bunx tauri build
   ```
   Hasil: `src-tauri/target/release/bundle/nsis/IAS_<versi>_x64-setup.exe` + `.exe.sig`.
3. Buat manifest `latest.json`, isi argumen dengan URL unduh final installer-nya:
   ```powershell
   node scripts/make-update-manifest.mjs "https://<host-anda>/iasku/IAS_<versi>_x64-setup.exe"
   ```
4. Unggah ketiganya (`.exe`, `.exe.sig` tidak perlu diunggah, cukup `.exe` + `latest.json`) ke `<host-anda>/iasku/` — folder statis apa pun (S3, objek storage, atau subfolder di server web yang sudah ada) cukup, tidak perlu server khusus.

## Belum dikerjakan
- Pilih & siapkan hosting untuk `<host-anda>/iasku/` di atas, lalu ganti placeholder di `plugins.updater.endpoints`.
