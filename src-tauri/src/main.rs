#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod capture;
mod launcher;
mod ocr;
mod pin;
#[cfg(windows)]
mod power;
mod settings;
mod startup;
mod translation;
mod updates;

use tauri::{
    menu::MenuBuilder, tray::TrayIconBuilder, AppHandle, Emitter, Manager, PhysicalPosition,
    WebviewWindow, WindowEvent,
};
use tauri_plugin_global_shortcut::ShortcutState;

fn tool_window(app: &AppHandle, label: &str) -> tauri::Result<WebviewWindow> {
    // Auxiliary WebViews are built on blocking workers, never inside an IPC handler.
    static CREATION: std::sync::Mutex<()> = std::sync::Mutex::new(());
    let _guard = CREATION.lock().unwrap();
    if let Some(window) = app.get_webview_window(label) {
        return Ok(window);
    }
    let config = app
        .config()
        .app
        .windows
        .iter()
        .find(|window| window.label == label)
        .ok_or_else(|| std::io::Error::other("缺少工具窗口配置"))?;
    tauri::WebviewWindowBuilder::from_config(app, config)?.build()
}

fn show_panel(app: &AppHandle) {
    capture::clear_capture(app, None);
    launcher::refresh_on_show(app);
    let Some(window) = app.get_webview_window("main") else {
        return;
    };
    if !window.is_visible().unwrap_or(false) {
        if let (Some(monitor), Ok(size)) = (pin::active_monitor(app), window.outer_size()) {
            let area = monitor.work_area();
            let x = area.position.x + area.size.width.saturating_sub(size.width) as i32 / 2;
            let y = area.position.y + area.size.height.saturating_sub(size.height) as i32 / 3;
            let _ = window.set_position(PhysicalPosition::new(x, y));
        }
        let _ = window.show();
    }
    let _ = window.set_focus();
    let _ = app.emit_to("main", "panel-shown", ());
}

#[tauri::command]
fn hide_panel(window: WebviewWindow) -> Result<(), String> {
    window.hide().map_err(|e| e.to_string())
}

#[tauri::command]
fn resize_panel(window: WebviewWindow, height: u32) -> Result<(), String> {
    if window.label() != "main" {
        return Ok(());
    }
    let scale = window.scale_factor().map_err(|e| e.to_string())?;
    let max = window
        .current_monitor()
        .ok()
        .flatten()
        .map(|monitor| {
            let work = monitor.work_area();
            let top = window
                .outer_position()
                .map_or(work.position.y, |pos| pos.y.max(work.position.y));
            let space =
                (i64::from(work.position.y) + i64::from(work.size.height) - i64::from(top)).max(0);
            ((space as f64 / scale) as u32)
                .saturating_sub(12)
                .clamp(75, 640)
        })
        .unwrap_or(600);
    let size = window.inner_size().map_err(|e| e.to_string())?;
    let height = (f64::from(height.clamp(75, max)) * scale).ceil() as u32;
    if size.height != height {
        window
            .set_size(tauri::PhysicalSize::new(size.width, height))
            .map_err(|e| e.to_string())?;
    }
    Ok(())
}

fn main() {
    tauri::Builder::default()
        .register_asynchronous_uri_scheme_protocol("capture-preview", capture::preview_protocol)
        .plugin(tauri_plugin_single_instance::init(|app, arguments, _| {
            if !arguments.iter().skip(1).any(|arg| arg == startup::ARGUMENT) {
                show_panel(app);
            }
        }))
        .plugin(tauri_plugin_updater::Builder::new().build())
        .plugin(
            tauri_plugin_global_shortcut::Builder::new()
                .with_handler(|app, shortcut, event| {
                    if event.state != ShortcutState::Pressed {
                        return;
                    }
                    match app
                        .try_state::<settings::SettingsState>()
                        .and_then(|prefs| prefs.action(shortcut.id()))
                    {
                        Some(0) => show_panel(app),
                        Some(1) => pin::request_pin(app),
                        Some(2) => capture::request_capture(app),
                        _ => {}
                    }
                })
                .build(),
        )
        .manage(pin::PinState::default())
        .manage(capture::CaptureState::default())
        .manage(ocr::OcrState::default())
        .manage(updates::UpdateState::default())
        .setup(|app| {
            let state =
                settings::SettingsState::load(app.handle()).map_err(std::io::Error::other)?;
            app.manage(state);
            app.manage(launcher::LauncherState::load(app.handle()));
            launcher::track_foreground();
            // The panel reads settings when its WebView loads.
            tool_window(app.handle(), "main")?;
            let menu = MenuBuilder::new(app)
                .text("open", "打开面板")
                .text("pin", "贴住剪贴板")
                .text("capture", "区域截图")
                .separator()
                .text("quit", "退出随手台")
                .build()?;
            let mut tray = TrayIconBuilder::new()
                .tooltip("随手台")
                .menu(&menu)
                .show_menu_on_left_click(false)
                .on_menu_event(|app, event| match event.id().as_ref() {
                    "open" => show_panel(app),
                    "pin" => pin::request_pin(app),
                    "capture" => capture::request_capture(app),
                    "quit" => app.exit(0),
                    _ => {}
                })
                .on_tray_icon_event(|tray, event| {
                    if let tauri::tray::TrayIconEvent::Click {
                        button: tauri::tray::MouseButton::Left,
                        button_state: tauri::tray::MouseButtonState::Up,
                        ..
                    } = event
                    {
                        show_panel(tray.app_handle());
                    }
                });
            if let Some(icon) = app.default_window_icon() {
                tray = tray.icon(icon.clone());
            }
            tray.build(app)?;
            if !std::env::args_os()
                .skip(1)
                .any(|arg| arg == startup::ARGUMENT)
            {
                show_panel(app.handle());
            }
            Ok(())
        })
        .on_window_event(|window, event| {
            if pin::is_pin_window(window.label()) {
                match event {
                    WindowEvent::CloseRequested { api, .. } => {
                        api.prevent_close();
                        let _ = window.destroy();
                    }
                    WindowEvent::Destroyed => pin::forget_pin(window.app_handle(), window.label()),
                    _ => {}
                }
                return;
            }
            if let WindowEvent::CloseRequested { api, .. } = event {
                api.prevent_close();
                if window.label() == "capture" {
                    capture::clear_capture(window.app_handle(), None);
                } else {
                    let _ = window.hide();
                }
            }
        })
        .invoke_handler(tauri::generate_handler![
            hide_panel,
            resize_panel,
            launcher::find_applications,
            launcher::application_icons,
            launcher::open_application,
            launcher::reveal_location,
            capture::begin_capture,
            capture::capture_info,
            capture::show_capture,
            capture::show_capture_feedback,
            capture::hide_capture_feedback,
            capture::retire_capture,
            capture::cancel_capture,
            capture::copy_capture,
            settings::get_settings,
            settings::save_settings,
            translation::translate,
            pin::show_pin,
            pin::take_pin_content,
            pin::dismiss_pin,
            pin::drag_pin,
            pin::copy_text,
            power::run_power_action,
            ocr::run_ocr,
            updates::current_version,
            updates::check_for_update,
            updates::install_update,
        ])
        .run(tauri::generate_context!())
        .expect("无法启动随手台");
}
