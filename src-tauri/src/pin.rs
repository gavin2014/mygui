use arboard::{Clipboard, Error as ClipboardError};
use base64::{engine::general_purpose::STANDARD, Engine};
use image::{imageops::FilterType, DynamicImage, ImageFormat, RgbaImage};
use serde::Serialize;
use std::{
    collections::{HashMap, HashSet},
    io::Cursor,
    sync::{
        atomic::{AtomicU32, Ordering},
        Mutex,
    },
    time::Duration,
};
use tauri::{
    AppHandle, Emitter, Manager, Monitor, PhysicalPosition, PhysicalRect, PhysicalSize, State,
    WebviewWindow, WebviewWindowBuilder,
};

const MAX_TEXT_CHARS: usize = 12_000;

#[derive(Default)]
pub struct PinState {
    next_id: AtomicU32,
    windows: Mutex<PinWindows>,
}

#[derive(Default)]
struct PinWindows {
    pending: HashMap<String, PendingPin>,
    visible: HashSet<String>,
    watching_escape: bool,
}

struct PendingPin {
    placement: PinPlacement,
    payload: Option<PinPayload>,
}

struct PinPlacement {
    cursor: PhysicalPosition<i32>,
    area: PhysicalRect<i32, u32>,
    scale: f64,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct PinPayload {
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
    let Ok(cursor) = app.cursor_position() else {
        return;
    };
    let Some(monitor) = app
        .monitor_from_point(cursor.x, cursor.y)
        .ok()
        .flatten()
        .or_else(|| app.primary_monitor().ok().flatten())
    else {
        return;
    };
    let placement = PinPlacement {
        cursor: PhysicalPosition::new(cursor.x.round() as i32, cursor.y.round() as i32),
        area: *monitor.work_area(),
        scale: monitor.scale_factor(),
    };
    let app = app.clone();
    tauri::async_runtime::spawn_blocking(move || {
        if let Err(error) = create_pin(&app, placement) {
            let _ = app.emit_to("main", "pin-error", error);
        }
    });
}

fn create_pin(app: &AppHandle, placement: PinPlacement) -> Result<(), String> {
    let scale = placement.scale;
    let max_width = ((f64::from(placement.area.size.width) / scale * 0.75) as u32).max(160);
    let max_height = ((f64::from(placement.area.size.height) / scale * 0.75) as u32).max(100);
    let Some(content) = read_clipboard(
        (f64::from(max_width) * scale) as u32,
        (f64::from(max_height) * scale) as u32,
    )?
    else {
        return Ok(());
    };
    let content = match content {
        PinContent::Image { url, width, height } => PinContent::Image {
            url,
            width: (f64::from(width) / scale).ceil() as u32,
            height: (f64::from(height) / scale).ceil() as u32,
        },
        text => text,
    };
    let state = app.state::<PinState>();
    let mut config = app
        .config()
        .app
        .windows
        .iter()
        .find(|window| window.label == "pin")
        .ok_or("缺少贴图窗口配置。")?
        .clone();
    let id = state.next_id.fetch_add(1, Ordering::Relaxed);
    config.label = format!("pin-{id}");
    let label = config.label.clone();
    state
        .windows
        .lock()
        .map_err(|_| "无法创建贴图。")?
        .pending
        .insert(
            label.clone(),
            PendingPin {
                placement,
                payload: Some(PinPayload {
                    max_width,
                    max_height,
                    content,
                }),
            },
        );
    if let Err(error) =
        WebviewWindowBuilder::from_config(app, &config).and_then(|builder| builder.build())
    {
        forget_pin(app, &label);
        return Err(error.to_string());
    }
    Ok(())
}

pub fn is_pin_window(label: &str) -> bool {
    label.starts_with("pin-")
}

#[tauri::command]
pub fn take_pin_content(window: WebviewWindow, state: State<'_, PinState>) -> Option<PinPayload> {
    state
        .windows
        .lock()
        .ok()?
        .pending
        .get_mut(window.label())?
        .payload
        .take()
}

fn anchored_axis(cursor: i32, start: i32, available: u32, extent: u32) -> i32 {
    let last_start = start + available.saturating_sub(extent) as i32;
    let anchored = if cursor > last_start {
        cursor - extent as i32
    } else {
        cursor
    };
    anchored.clamp(start, last_start)
}

#[tauri::command]
pub fn show_pin(
    window: WebviewWindow,
    state: State<'_, PinState>,
    width: u32,
    height: u32,
) -> Result<(), String> {
    let label = window.label();
    let pin = state
        .windows
        .lock()
        .map_err(|_| "无法显示贴图。")?
        .pending
        .remove(label)
        .ok_or("找不到待显示的贴图。")?;
    let PinPlacement {
        cursor,
        area,
        scale,
    } = pin.placement;
    let size = PhysicalSize::new(
        (f64::from(width.clamp(128, 8192)) * scale).round() as u32,
        (f64::from(height.clamp(88, 8192)) * scale).round() as u32,
    );
    let position = PhysicalPosition::new(
        anchored_axis(cursor.x, area.position.x, area.size.width, size.width),
        anchored_axis(cursor.y, area.position.y, area.size.height, size.height),
    );
    window.set_position(position).map_err(|e| e.to_string())?;
    window.set_size(size).map_err(|e| e.to_string())?;
    window.show().map_err(|e| e.to_string())?;
    let mut windows = state.windows.lock().map_err(|_| "无法登记贴图。")?;
    windows.visible.insert(label.to_owned());
    if !windows.watching_escape {
        windows.watching_escape = true;
        watch_escape(window.app_handle().clone());
    }
    Ok(())
}

#[tauri::command]
pub fn dismiss_pin(window: WebviewWindow) -> Result<(), String> {
    if !is_pin_window(window.label()) {
        return Err("操作仅对贴图窗口可用。".into());
    }
    window.destroy().map_err(|e| e.to_string())
}

#[cfg(windows)]
#[tauri::command]
pub fn drag_pin(window: WebviewWindow, resize: bool) -> Result<(), String> {
    use windows::Win32::{
        Foundation::{HWND, LPARAM, POINT, WPARAM},
        UI::{
            Input::KeyboardAndMouse::{GetAsyncKeyState, ReleaseCapture, VK_LBUTTON},
            WindowsAndMessaging::{
                GetCursorPos, PostMessageW, HTBOTTOMRIGHT, HTCAPTION, WM_NCLBUTTONDOWN,
            },
        },
    };
    if !is_pin_window(window.label()) {
        return Err("操作仅对贴图窗口可用。".into());
    }
    let pin = window.clone();
    window
        .run_on_main_thread(move || {
            let Ok(hwnd) = pin.hwnd() else { return };
            let mut point = POINT::default();
            unsafe {
                if GetAsyncKeyState(i32::from(VK_LBUTTON.0)) >= 0
                    || GetCursorPos(&mut point).is_err()
                {
                    return;
                }
                let _ = ReleaseCapture();
                let hit = if resize { HTBOTTOMRIGHT } else { HTCAPTION };
                // WM_NCLBUTTONDOWN takes signed screen coordinates packed into LPARAM.
                let packed = u32::from(point.x as u16) | (u32::from(point.y as u16) << 16);
                let _ = PostMessageW(
                    Some(HWND(hwnd.0)),
                    WM_NCLBUTTONDOWN,
                    WPARAM(hit as usize),
                    LPARAM(packed as isize),
                );
            }
        })
        .map_err(|e| e.to_string())
}

pub fn forget_pin(app: &AppHandle, label: &str) {
    if let Ok(mut windows) = app.state::<PinState>().windows.lock() {
        windows.pending.remove(label);
        windows.visible.remove(label);
    }
}

#[cfg(windows)]
fn dismiss_pin_under_cursor(app: &AppHandle) {
    use windows::Win32::{
        Foundation::POINT,
        UI::WindowsAndMessaging::{GetAncestor, GetCursorPos, WindowFromPoint, GA_ROOT},
    };
    let mut point = POINT::default();
    let root = unsafe {
        if GetCursorPos(&mut point).is_err() {
            return;
        }
        GetAncestor(WindowFromPoint(point), GA_ROOT)
    };
    if let Some(window) = app.webview_windows().into_values().find(|window| {
        is_pin_window(window.label()) && window.hwnd().is_ok_and(|hwnd| hwnd.0 == root.0)
    }) {
        let _ = dismiss_pin(window);
    }
}

#[cfg(windows)]
fn watch_escape(app: AppHandle) {
    use windows::Win32::UI::Input::KeyboardAndMouse::{GetAsyncKeyState, VK_ESCAPE};
    let escape_down = || unsafe { GetAsyncKeyState(i32::from(VK_ESCAPE.0)) < 0 };
    std::thread::spawn(move || {
        let state = app.state::<PinState>();
        let mut was_down = escape_down();
        loop {
            {
                let Ok(mut windows) = state.windows.lock() else {
                    break;
                };
                if windows.visible.is_empty() {
                    windows.watching_escape = false;
                    break;
                }
            }
            let down = escape_down();
            if down && !was_down {
                let dispatcher = app.clone();
                let _ = app.run_on_main_thread(move || dismiss_pin_under_cursor(&dispatcher));
            }
            was_down = down;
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

#[cfg(test)]
mod tests {
    use super::anchored_axis;

    #[test]
    fn pins_at_the_cursor_and_flips_at_the_workspace_edge() {
        assert_eq!(anchored_axis(300, 0, 1000, 160), 300);
        assert_eq!(anchored_axis(950, 0, 1000, 160), 790);
        assert_eq!(anchored_axis(-30, -1920, 1920, 160), -190);
        assert_eq!(anchored_axis(50, 0, 1000, 960), 0);
    }
}
