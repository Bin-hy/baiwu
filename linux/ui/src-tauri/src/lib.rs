mod api;
mod commands;
mod credentials;
mod identity;
mod models;
mod oidc;
mod settings;
mod tray;
mod unix;
mod update;

use tauri::{Manager, WindowEvent};

#[derive(Clone, Copy)]
pub struct TrayStatus(pub bool);

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            if let Some(window) = app.get_webview_window("main") {
                let _ = window.show();
                let _ = window.set_focus();
            }
        }))
        .setup(|app| {
            let tray_ok = tray::install(app.handle()).is_ok();
            if !tray_ok {
                eprintln!("tray unavailable; continuing without AppIndicator");
            }
            app.manage(TrayStatus(tray_ok));
            app.manage(update::UpdateRuntime::default());
            Ok(())
        })
        .on_window_event(|window, event| {
            if let WindowEvent::CloseRequested { api, .. } = event {
                if window.label() == "main" {
                    api.prevent_close();
                    let _ = window.hide();
                }
            }
        })
        .invoke_handler(tauri::generate_handler![
            commands::bootstrap,
            commands::login,
            commands::logout,
            commands::connect,
            commands::disconnect,
            commands::status,
            commands::save_backend,
            commands::trust_backend,
            commands::open_logs,
            commands::storage_mode,
            commands::tray_available,
            update::app_version,
            update::check_update,
            update::skip_update,
            update::download_update,
            update::install_update,
            update::installed_update_version,
            update::restart_app
        ])
        .run(tauri::generate_context!())
        .expect("error while running BAIWU Linux client");
}
