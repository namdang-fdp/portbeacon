#[cfg(feature = "legacy")]
mod ai;
#[cfg(feature = "legacy")]
mod avd;
#[cfg(feature = "legacy")]
mod docker;
#[cfg(feature = "legacy")]
mod export;
#[cfg(feature = "legacy")]
mod gpu;
#[cfg(feature = "legacy")]
mod i18n;
#[cfg(feature = "legacy")]
mod logs;
#[cfg(all(feature = "legacy", target_os = "macos"))]
mod menu;
#[cfg(feature = "legacy")]
mod ports;
#[cfg(feature = "legacy")]
mod procinfo;
#[cfg(feature = "legacy")]
mod runtimes;
#[cfg(feature = "legacy")]
mod sim;
#[cfg(feature = "legacy")]
mod tray;
#[cfg(feature = "legacy")]
mod watch;

#[cfg(feature = "legacy")]
use tauri::{Emitter, Manager};

#[cfg(feature = "legacy")]
#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_opener::init())
        // Login item. `LaunchAgent` is the only macOS option that survives a
        // sandboxed / notarised build; Windows and Linux ignore the argument.
        .plugin(tauri_plugin_autostart::init(
            tauri_plugin_autostart::MacosLauncher::LaunchAgent,
            None,
        ))
        .manage(watch::Watch::new())
        .manage(logs::Logs::new())
        .manage(docker::Streams::default())
        .invoke_handler(tauri::generate_handler![
            watch::get_listening_ports,
            watch::get_port_history,
            watch::clear_port_history,
            watch::get_system_stats,
            watch::get_system_overview,
            procinfo::process_detail,
            logs::start_logs,
            logs::stop_logs,
            ports::local_ip,
            ports::kill_processes,
            ports::kill_processes_elevated,
            avd::list_avds,
            avd::launch_avd,
            avd::stop_avd,
            avd::wipe_avd,
            avd::restart_avd,
            sim::list_simulators,
            sim::boot_simulator,
            sim::shutdown_simulator,
            sim::erase_simulator,
            sim::restart_simulator,
            export::export_snapshot,
            export::export_logs,
            ai::list_ai_tools,
            runtimes::list_runtimes,
            runtimes::runtime_action,
            docker::list_docker_containers,
            docker::docker_container_action,
            docker::docker_container_stats,
            docker::watch_docker_events,
            docker::stream_docker_logs,
            docker::stop_docker_stream,
            i18n::set_locale,
            gpu::set_gpu_enabled,
            tray::set_tray_options,
            watch::set_disk_enabled,
        ])
        .setup(|app| {
            #[cfg(target_os = "macos")]
            menu::init(app.handle())?;
            tray::init(app.handle())?;
            watch::start(app.handle());
            Ok(())
        })
        .on_page_load(|webview, payload| {
            if matches!(payload.event(), tauri::webview::PageLoadEvent::Started) {
                webview.state::<docker::Streams>().stop_all();
            }
        })
        // Closing the window keeps the tray running instead of quitting — but
        // only while there is a tray to come back through. With the icon hidden
        // the same behaviour would leave a running app with no way to reach it.
        .on_window_event(|window, event| match event {
            tauri::WindowEvent::CloseRequested { api, .. } if tray::tray_visible() => {
                api.prevent_close();
                let _ = window.hide();
                let _ = window.emit("docker-window-visibility", false);
                window.state::<docker::Streams>().stop_all();
            }
            tauri::WindowEvent::Focused(true) => {
                let _ = window.emit("docker-window-visibility", true);
            }
            tauri::WindowEvent::Focused(false) if window.is_minimized().unwrap_or(false) => {
                let _ = window.emit("docker-window-visibility", false);
                window.state::<docker::Streams>().stop_all();
            }
            _ => {}
        })
        .build(tauri::generate_context!())
        .expect("error while building tauri application")
        .run(|app, event| {
            if matches!(event, tauri::RunEvent::Exit) {
                app.state::<docker::Streams>().stop_all();
            }
        });
}

#[cfg(not(feature = "legacy"))]
mod bridge;
#[cfg(not(feature = "legacy"))]
mod workbench_tray;

#[cfg(not(feature = "legacy"))]
#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_shell::init())
        .plugin(tauri_plugin_autostart::init(
            tauri_plugin_autostart::MacosLauncher::LaunchAgent,
            None,
        ))
        .manage(bridge::Bridge::default())
        .invoke_handler(tauri::generate_handler![bridge::go_request])
        .setup(|app| {
            if let Err(err) = workbench_tray::init(app.handle()) {
                eprintln!("PortBeacon tray unavailable: {err}");
            }
            Ok(())
        })
        .run(tauri::generate_context!())
        .expect("error while running PortBeacon");
}
