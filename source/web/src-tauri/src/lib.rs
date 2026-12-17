// Cek pembaruan diam-diam saat start: tanpa dialog, cocok untuk pengguna awam (RS).
// Gagal cek (mis. tanpa internet) tidak mengganggu aplikasi — dicoba lagi di start berikutnya.
async fn silent_update(app: tauri::AppHandle) {
  use tauri_plugin_updater::UpdaterExt;
  let Ok(updater) = app.updater() else { return };
  let Ok(Some(update)) = updater.check().await else {
    return;
  };
  if update
    .download_and_install(|_, _| {}, || {})
    .await
    .is_ok()
  {
    app.restart();
  }
}

// Ctrl+Alt+G: kembali ke layar isi alamat (shell/index.html?reset=1). Tanpa menu supaya layar penuh benar-benar penuh.
// Dipasang di semua frame karena jendela modul IASku berupa iframe.
// shortcut: http://tauri.localhost hanya berlaku di Windows, ganti bila dirilis untuk macOS/Linux.
const HOTKEY_JS: &str = r#"window.addEventListener('keydown', (e) => {
  if (!e.ctrlKey || !e.altKey || e.code !== 'KeyG' || e.repeat) return;
  e.preventDefault();
  window.top.location.href = 'http://tauri.localhost/index.html?reset=1';
}, true);"#;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
  tauri::Builder::default()
    .plugin(tauri_plugin_updater::Builder::new().build())
    .plugin(tauri_plugin_process::init())
    .plugin(
      tauri::plugin::Builder::<tauri::Wry>::new("hotkey")
        .js_init_script_on_all_frames(HOTKEY_JS)
        .build(),
    )
    .setup(|app| {
      if cfg!(debug_assertions) {
        app.handle().plugin(
          tauri_plugin_log::Builder::default()
            .level(log::LevelFilter::Info)
            .build(),
        )?;
      }
      tauri::async_runtime::spawn(silent_update(app.handle().clone()));
      Ok(())
    })
    .run(tauri::generate_context!())
    .expect("error while building tauri application");
}
