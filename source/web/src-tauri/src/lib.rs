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
// Dipasang di semua frame karena jendela modul IAS berupa iframe.
// shortcut: http://tauri.localhost hanya berlaku di Windows, ganti bila dirilis untuk macOS/Linux.
const HOTKEY_JS: &str = r#"window.addEventListener('keydown', (e) => {
  if (!e.ctrlKey || !e.altKey || e.code !== 'KeyG' || e.repeat) return;
  e.preventDefault();
  window.top.location.href = 'http://tauri.localhost/index.html?reset=1';
}, true);"#;

// Angka zoom (mis. 125%) tampil sebentar di atas layar; WebView2 tidak menampilkannya sendiri. Popover supaya tidak tertutup dialog.
#[cfg(windows)]
const ZOOM_BADGE_JS: &str = r#"(() => {
  document.getElementById('ias-zoom')?.remove();
  const b = document.createElement('div');
  b.id = 'ias-zoom';
  b.popover = 'manual';
  b.role = 'status';
  b.textContent = '__PCT__%';
  b.style.cssText = 'position:fixed;inset:12px auto auto 50%;transform:translateX(-50%);margin:0;border:0;padding:6px 14px;border-radius:8px;background:#0b1b33;color:#fff;font:600 14px system-ui;pointer-events:none';
  document.documentElement.append(b);
  b.showPopover();
  setTimeout(() => b.remove(), 1500);
})()"#;

#[cfg(windows)]
#[link(name = "user32")]
unsafe extern "system" {
  fn GetKeyState(key: i32) -> i16;
}

// Tombol zoom (Ctrl +/-/0, Ctrl+roda) bawaan WebView2, tapi nilainya hilang tiap halaman dimuat ulang:
// pasang ulang sebagai zoom milik aplikasi dan simpan ke berkas supaya tetap sama di start berikutnya.
// Ctrl+0 ditangani sendiri: bawaannya kembali ke zoom milik aplikasi, yaitu nilai yang tersimpan, bukan 100%.
#[cfg(windows)]
fn remember_zoom(app: &tauri::App) -> tauri::Result<()> {
  use tauri::Manager;
  let Some(win) = app.get_webview_window("main") else { return Ok(()) };
  let file = app.path().app_local_data_dir()?.join("zoom");
  let saved = std::fs::read_to_string(&file)
    .ok()
    .and_then(|s| s.parse::<f64>().ok())
    .filter(|z| (0.25..=5.0).contains(z));
  let view = win.clone();
  // Dipanggil dari kedua jalur: SetZoomFactor dari aplikasi tidak memicu ZoomFactorChanged.
  let keep = move |zoom: f64| {
    let _ = std::fs::write(&file, zoom.to_string());
    let _ = view.eval(ZOOM_BADGE_JS.replace("__PCT__", &format!("{:.0}", zoom * 100.0)));
  };
  let keep_reset = keep.clone();
  win.with_webview(move |w| {
    let controller = w.controller();
    let changed = webview2_com::ZoomFactorChangedEventHandler::create(Box::new(move |sender, _| {
      let Some(c) = sender else { return Ok(()) };
      let mut zoom = 1.0;
      unsafe {
        c.ZoomFactor(&mut zoom)?;
        c.SetZoomFactor(zoom)?;
      }
      keep(zoom);
      Ok(())
    }));
    let zoomed = controller.clone();
    let reset = webview2_com::AcceleratorKeyPressedEventHandler::create(Box::new(move |_, args| {
      const CTRL: i32 = 0x11;
      const ALT: i32 = 0x12; // AltGr = Ctrl+Alt, dipakai mengetik di sebagian papan tombol
      let Some(args) = args else { return Ok(()) };
      let mut key = 0;
      unsafe {
        args.VirtualKey(&mut key)?;
        // 0x30 = angka 0, 0x60 = angka 0 di numpad
        if matches!(key, 0x30 | 0x60) && GetKeyState(CTRL) < 0 && GetKeyState(ALT) >= 0 {
          args.SetHandled(true)?;
          zoomed.SetZoomFactor(1.0)?;
          keep_reset(1.0);
        }
      }
      Ok(())
    }));
    unsafe {
      if let Some(z) = saved {
        let _ = controller.SetZoomFactor(z);
      }
      let _ = controller.add_ZoomFactorChanged(&changed, &mut 0);
      let _ = controller.add_AcceleratorKeyPressed(&reset, &mut 0);
    }
  })
}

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
      #[cfg(windows)]
      remember_zoom(app)?;
      tauri::async_runtime::spawn(silent_update(app.handle().clone()));
      Ok(())
    })
    .run(tauri::generate_context!())
    .expect("error while building tauri application");
}
