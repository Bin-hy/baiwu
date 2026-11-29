use tauri::menu::{Menu, MenuItem};
use tauri::tray::TrayIconBuilder;
use tauri::{AppHandle, Emitter, Manager};

pub fn install(app: &AppHandle) -> tauri::Result<()> {
    let show = MenuItem::with_id(app, "show", "打开主窗口", true, None::<&str>)?;
    let connect = MenuItem::with_id(app, "connect", "连接公司网络", true, None::<&str>)?;
    let disconnect = MenuItem::with_id(app, "disconnect", "断开公司网络", true, None::<&str>)?;
    let refresh = MenuItem::with_id(app, "refresh", "刷新状态", true, None::<&str>)?;
    let quit = MenuItem::with_id(app, "quit", "退出百务", true, None::<&str>)?;
    let menu = Menu::with_items(app, &[&show, &connect, &disconnect, &refresh, &quit])?;
    let mut builder = TrayIconBuilder::new()
        .menu(&menu)
        .on_menu_event(|app, event| match event.id.as_ref() {
            "show" => {
                if let Some(window) = app.get_webview_window("main") {
                    let _ = window.show();
                    let _ = window.set_focus();
                }
            }
            "connect" => {
                let _ = app.emit("tray-action", "connect");
            }
            "disconnect" => {
                let _ = app.emit("tray-action", "disconnect");
            }
            "refresh" => {
                let _ = app.emit("tray-action", "refresh");
            }
            "quit" => {
                let handle = app.clone();
                tauri::async_runtime::spawn(async move {
                    crate::commands::quit_app(handle).await;
                });
            }
            _ => {}
        });
    if let Some(icon) = app.default_window_icon() {
        builder = builder.icon(icon.clone());
    }
    builder.build(app)?;
    Ok(())
}
