# Aplikasi desktop (Tauri) — `source/web/src-tauri`

Pembungkus Windows untuk IASku, supaya RS/instansi yang melarang browser tetap bisa pakai. Bukan web baru: jendela native cuma memuat alamat IASku yang sudah ada (web + API tetap jalan seperti biasa, satu origin lewat reverse proxy seperti sekarang) — tidak ada perubahan di `source/web` atau `source/backend`.

## Cara kerja
`src-tauri/shell/index.html` adalah satu-satunya aset lokal: saat pertama dibuka ia minta alamat IASku (mis. `ias.erayadigital.co.id`), menyimpannya (localStorage milik jendela), lalu mengarahkan jendela ke sana. Start berikutnya langsung ke alamat tersimpan. Tombol **Ctrl+Alt+G** mengembalikan ke layar isi alamat (kalau salah ketik atau pindah instansi); alamat lama tetap tersimpan sampai yang baru dikirim. Jendela tidak punya menu, jadi layar penuh benar-benar penuh.

## Menjalankan / build
```powershell
cd source/web
bunx tauri dev      # jendela native, hot-reload shell/index.html
bunx tauri build     # installer NSIS di src-tauri/target/release/bundle/nsis
```
Instalasi benar-benar tanpa klik (GPO/skrip IT): `IASku_x.y.z_x64-setup.exe /S`.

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
   Hasil: `src-tauri/target/release/bundle/nsis/IASku_<versi>_x64-setup.exe` + `.exe.sig`.
3. Buat manifest `latest.json`, isi argumen dengan URL unduh final installer-nya:
   ```powershell
   node scripts/make-update-manifest.mjs "https://<host-anda>/iasku/IASku_<versi>_x64-setup.exe"
   ```
4. Unggah ketiganya (`.exe`, `.exe.sig` tidak perlu diunggah, cukup `.exe` + `latest.json`) ke `<host-anda>/iasku/` — folder statis apa pun (S3, objek storage, atau subfolder di server web yang sudah ada) cukup, tidak perlu server khusus.

## Belum dikerjakan
- Pilih & siapkan hosting untuk `<host-anda>/iasku/` di atas, lalu ganti placeholder di `plugins.updater.endpoints`.
