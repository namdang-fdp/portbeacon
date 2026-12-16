use tauri::menu::{Menu, MenuItem};
use tauri::tray::TrayIconBuilder;
use tauri::{AppHandle, Manager};

pub const ID: &str = "portbeacon-workbench";

pub fn init(app: &AppHandle) -> tauri::Result<()> {
    let show = MenuItem::with_id(app, "workbench-show", "Show PortBeacon", true, None::<&str>)?;
    let hide = MenuItem::with_id(app, "workbench-hide", "Hide PortBeacon", true, None::<&str>)?;
    let quit = MenuItem::with_id(app, "workbench-quit", "Quit PortBeacon", true, None::<&str>)?;
    let menu = Menu::with_items(app, &[&show, &hide, &quit])?;

    TrayIconBuilder::with_id(ID)
        .icon(tauri::image::Image::from_bytes(include_bytes!(
            "../icons/tray.png"
        ))?)
        .icon_as_template(true)
        .menu(&menu)
        .on_menu_event(|app, event| match event.id.as_ref() {
            "workbench-show" => {
                if let Some(window) = app.get_webview_window("main") {
                    let _ = window.show();
                    let _ = window.unminimize();
                    let _ = window.set_focus();
                }
            }
            "workbench-hide" => {
                if let Some(window) = app.get_webview_window("main") {
                    let _ = window.hide();
                }
            }
            "workbench-quit" => app.exit(0),
            _ => {}
        })
        .build(app)?;
    Ok(())
}
