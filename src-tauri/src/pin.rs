use arboard::{Clipboard, Error as ClipboardError};
use base64::{engine::general_purpose::STANDARD, Engine};
use image::{imageops::FilterType, DynamicImage, ImageFormat, RgbaImage};
use serde::Serialize;
use std::{
    io::Cursor,
    sync::{
        atomic::{AtomicU32, Ordering},
        Mutex,
    },
    time::Duration,
};
use tauri::{
    AppHandle, Emitter, Manager, Monitor, PhysicalPosition, PhysicalSize, State, WebviewWindow,
};

const MAX_TEXT_CHARS: usize = 12_000;

#[derive(Default)]
pub struct PinState {
    generation: AtomicU32,
    visible: AtomicU32,
    pending: Mutex<Option<PinPayload>>,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct PinPayload {
    generation: u32,
    max_width: u32,
    max_height: u32,
    #[serde(flatten)]
    content: PinContent,
}

#[derive(Serialize)]
#[serde(tag = "kind", rename_all = "lowercase")]
enum PinContent {
    Image {
        url: String,
        width: u32,
        height: u32,
    },
    Text {
        text: String,
    },
}

pub fn active_monitor(app: &AppHandle) -> Option<Monitor> {
    let under_cursor = app
        .cursor_position()
        .ok()
        .and_then(|p| app.monitor_from_point(p.x, p.y).ok().flatten());
    under_cursor.or_else(|| app.primary_monitor().ok().flatten())
}

fn read_clipboard(width: u32, height: u32) -> Result<Option<PinContent>, String> {
    let mut clipboard = Clipboard::new().map_err(|e| format!("无法打开剪贴板：{e}"))?;
    match clipboard.get_image() {
        Ok(data) => {
            let img = RgbaImage::from_raw(
                data.width as u32,
                data.height as u32,
                data.bytes.into_owned(),
            )
            .ok_or("剪贴板图片格式无效。")?;
            let img = DynamicImage::ImageRgba8(img);
            let img = if img.width() > width || img.height() > height {
                img.resize(width, height, FilterType::Triangle)
            } else {
                img
            };
            let mut png = Cursor::new(Vec::new());
            img.write_to(&mut png, ImageFormat::Png)
                .map_err(|e| e.to_string())?;
            return Ok(Some(PinContent::Image {
                url: format!(
                    "data:image/png;base64,{}",
                    STANDARD.encode(png.into_inner())
                ),
                width: img.width(),
                height: img.height(),
            }));
        }
        Err(ClipboardError::ContentNotAvailable) => {}
        Err(error) => return Err(format!("无法读取剪贴板图片：{error}")),
    }
    match clipboard.get_text() {
        Ok(text) if !text.trim().is_empty() => {
            let mut text_chars = text.chars();
            let mut display: String = text_chars.by_ref().take(MAX_TEXT_CHARS).collect();
            if text_chars.next().is_some() {
                display.push('…');
            }
            Ok(Some(PinContent::Text { text: display }))
        }
        Ok(_) | Err(ClipboardError::ContentNotAvailable) => Ok(None),
        Err(error) => Err(format!("无法读取剪贴板文字：{error}")),
    }
}

pub fn request_pin(app: &AppHandle) {
    let Some(monitor) = active_monitor(app) else {
        return;
    };
    // Use the monitor's logical work area for layout, and its physical origin for placement.
    let scale = monitor.scale_factor();
    let area = monitor.work_area();
    let max_width = ((area.size.width as f64 / scale * 0.75) as u32).max(160);
    let max_height = ((area.size.height as f64 / scale * 0.75) as u32).max(100);
    let position = PhysicalPosition::new(
        area.position.x + (36.0 * scale) as i32,
        area.position.y + (48.0 * scale) as i32,
    );
    let generation = app
        .state::<PinState>()
        .generation
        .fetch_add(1, Ordering::SeqCst)
        .wrapping_add(1);
    let app = app.clone();
    tauri::async_runtime::spawn_blocking(move || {
        let content = read_clipboard(
            (f64::from(max_width) * scale) as u32,
            (f64::from(max_height.saturating_sub(34)) * scale) as u32,
        );
        let content = content.and_then(|content| {
            content
                .map(|content| {
                    crate::tool_window(&app, "pin")
                        .map(|window| (window, content))
                        .map_err(|error| error.to_string())
                })
                .transpose()
        });
        let dispatcher = app.clone();
        let _ = app.run_on_main_thread(move || {
            if dispatcher
                .state::<PinState>()
                .generation
                .load(Ordering::SeqCst)
                != generation
            {
                return;
            }
            match content {
                Ok(Some((window, content))) => {
                    let _ = window.set_position(position);
                    let content = match content {
                        PinContent::Image { url, width, height } => PinContent::Image {
                            url,
                            width: (f64::from(width) / scale).ceil() as u32,
                            height: (f64::from(height) / scale).ceil() as u32,
                        },
                        text => text,
                    };
                    if let Ok(mut pending) = dispatcher.state::<PinState>().pending.lock() {
                        *pending = Some(PinPayload {
                            generation,
                            max_width,
                            max_height,
                            content,
                        });
                    }
                    let _ = dispatcher.emit_to("pin", "pin-content", ());
                }
                Ok(None) => {}
                Err(error) => {
                    let _ = dispatcher.emit_to("main", "pin-error", error);
                }
            }
        });
    });
}

#[tauri::command]
pub fn take_pin_content(window: WebviewWindow, state: State<'_, PinState>) -> Option<PinPayload> {
    if window.label() != "pin" {
        return None;
    }
    state
        .pending
        .lock()
        .ok()?
        .take()
        .filter(|payload| payload.generation == state.generation.load(Ordering::SeqCst))
}

#[tauri::command]
pub fn show_pin(
    window: WebviewWindow,
    state: State<'_, PinState>,
    generation: u32,
    width: u32,
    height: u32,
) -> Result<(), String> {
    if window.label() != "pin" {
        return Err("操作仅对贴图窗口可用。".into());
    }
    if generation != state.generation.load(Ordering::SeqCst) {
        return Ok(());
    }
    let scale = window.scale_factor().map_err(|e| e.to_string())?;
    window
        .set_size(PhysicalSize::new(
            (width.clamp(128, 8192) as f64 * scale).round() as u32,
            (height.clamp(64, 8192) as f64 * scale).round() as u32,
        ))
        .map_err(|e| e.to_string())?;
    window.show().map_err(|e| e.to_string())?;
    state.visible.store(generation, Ordering::SeqCst);
    watch_escape(window.app_handle(), generation);
    Ok(())
}

#[tauri::command]
pub fn dismiss_pin(app: AppHandle) {
    let state = app.state::<PinState>();
    state.generation.fetch_add(1, Ordering::SeqCst);
    state.visible.store(0, Ordering::SeqCst);
    if let Ok(mut pending) = state.pending.lock() {
        *pending = None;
    }
    if let Some(window) = app.get_webview_window("pin") {
        let _ = window.hide();
        let _ = window.destroy();
    }
}

#[cfg(windows)]
fn watch_escape(app: &AppHandle, generation: u32) {
    use windows::Win32::UI::Input::KeyboardAndMouse::{GetAsyncKeyState, VK_ESCAPE};
    // Check only Escape and only while a pin is displayed. The foreground app still receives Escape.
    let app = app.clone();
    std::thread::spawn(move || {
        while app.state::<PinState>().visible.load(Ordering::SeqCst) == generation {
            let pressed = unsafe { GetAsyncKeyState(i32::from(VK_ESCAPE.0)) };
            if pressed != 0 {
                let dispatcher = app.clone();
                let _ = app.run_on_main_thread(move || {
                    if dispatcher
                        .state::<PinState>()
                        .visible
                        .load(Ordering::SeqCst)
                        == generation
                    {
                        dismiss_pin(dispatcher);
                    }
                });
                break;
            }
            std::thread::sleep(Duration::from_millis(15));
        }
    });
}

#[tauri::command]
pub fn copy_text(text: String) -> Result<(), String> {
    Clipboard::new()
        .and_then(|mut clipboard| clipboard.set_text(text))
        .map_err(|e| format!("无法复制：{e}"))
}
