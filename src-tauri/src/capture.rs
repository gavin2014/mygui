use arboard::{Clipboard, ImageData};
use image::{codecs::png::PngDecoder, DynamicImage, ImageDecoder, RgbaImage};
use serde::{Deserialize, Serialize};
use std::{
    borrow::Cow,
    io::Cursor,
    sync::{Arc, Mutex},
};
use tauri::{
    http::{self, header, Method, StatusCode},
    ipc::{InvokeBody, Request},
    AppHandle, Emitter, Manager, PhysicalPosition, PhysicalSize, State, UriSchemeContext,
    UriSchemeResponder, WebviewWindow, Wry,
};

#[derive(Default)]
pub struct CaptureState(Mutex<Session>);

#[derive(Default)]
struct Session {
    generation: u32,
    active: bool,
    copied: bool,
    frame: Option<Arc<Frame>>,
}

struct Frame {
    info: CaptureInfo,
    x: i32,
    y: i32,
    bmp: Vec<u8>,
}

const BMP_HEADER_SIZE: usize = 54;

#[derive(Clone, Copy, Serialize)]
pub struct CaptureInfo {
    generation: u32,
    width: u32,
    height: u32,
}

#[derive(Deserialize)]
pub struct Selection {
    x: u32,
    y: u32,
    width: u32,
    height: u32,
}

#[derive(Deserialize)]
struct CopyCapture {
    generation: u32,
    selection: Selection,
}

pub fn request_capture(app: &AppHandle) {
    let Some(monitor) = crate::pin::active_monitor(app) else {
        return;
    };
    let state = app.state::<CaptureState>();
    let generation = {
        let Ok(mut session) = state.0.lock() else {
            return;
        };
        if session.active {
            return;
        }
        session.active = true;
        session.copied = false;
        session.generation = session.generation.wrapping_add(1);
        session.generation
    };
    let panel_was_visible = app.get_webview_window("main").is_some_and(|window| {
        if !window.is_visible().unwrap_or(false) {
            return false;
        }
        let _ = window.hide();
        true
    });
    let capture_was_visible = app.get_webview_window("capture").is_some_and(|window| {
        if !window.is_visible().unwrap_or(false) {
            return false;
        }
        let _ = window.hide();
        true
    });
    let position = *monitor.position();
    let size = *monitor.size();
    let info = CaptureInfo {
        generation,
        width: size.width,
        height: size.height,
    };
    let frame_task = tauri::async_runtime::spawn_blocking(move || {
        if panel_was_visible || capture_was_visible {
            // Wait for the compositor to apply the hide before sampling the desktop.
            unsafe {
                let _ = windows::Win32::Graphics::Dwm::DwmFlush();
            }
        }
        capture_frame(info, position.x, position.y)
    });
    let window_app = app.clone();
    let window_task = tauri::async_runtime::spawn_blocking(move || {
        crate::tool_window(&window_app, "capture").map(|_| ())
    });
    let app = app.clone();
    tauri::async_runtime::spawn(async move {
        let frame = frame_task
            .await
            .map_err(|error| error.to_string())
            .and_then(|frame| frame);
        let window = window_task
            .await
            .map_err(|error| error.to_string())
            .and_then(|window| window.map_err(|error| error.to_string()));
        let result = frame.and_then(|frame| window.map(|_| frame));
        let dispatcher = app.clone();
        let _ = app.run_on_main_thread(move || {
            let state = dispatcher.state::<CaptureState>();
            let Ok(mut session) = state.0.lock() else {
                return;
            };
            if !session.active || session.generation != generation {
                if !session.active {
                    drop(session);
                    clear_capture(&dispatcher, None);
                }
                return;
            }
            match result {
                Ok(frame) => {
                    session.frame = Some(Arc::new(frame));
                    drop(session);
                    let _ = dispatcher.emit_to("capture", "capture-ready", info);
                }
                Err(error) => {
                    session.active = false;
                    drop(session);
                    crate::show_panel(&dispatcher);
                    let _ = dispatcher.emit_to("main", "capture-error", error);
                }
            }
        });
    });
}

fn capture_frame(info: CaptureInfo, x: i32, y: i32) -> Result<Frame, String> {
    Ok(Frame {
        info,
        x,
        y,
        bmp: capture_bmp(x, y, info.width, info.height)?,
    })
}

fn preview_bmp(width: u32, height: u32, pixels: &[u8]) -> Vec<u8> {
    // A top-down 32-bit BMP can use the DIB's BGRX rows verbatim.
    let mut header = [0; BMP_HEADER_SIZE];
    let size = BMP_HEADER_SIZE + pixels.len();
    header[..2].copy_from_slice(b"BM");
    header[2..6].copy_from_slice(&(size as u32).to_le_bytes());
    header[10..14].copy_from_slice(&(BMP_HEADER_SIZE as u32).to_le_bytes());
    header[14..18].copy_from_slice(&40u32.to_le_bytes());
    header[18..22].copy_from_slice(&width.to_le_bytes());
    header[22..26].copy_from_slice(&(-(height as i32)).to_le_bytes());
    header[26..28].copy_from_slice(&1u16.to_le_bytes());
    header[28..30].copy_from_slice(&32u16.to_le_bytes());
    let mut bmp = Vec::with_capacity(size);
    bmp.extend_from_slice(&header);
    bmp.extend_from_slice(pixels);
    bmp
}

pub fn preview_protocol(
    ctx: UriSchemeContext<'_, Wry>,
    request: http::Request<Vec<u8>>,
    responder: UriSchemeResponder,
) {
    let frame = request
        .uri()
        .path()
        .strip_prefix('/')
        .and_then(|path| path.strip_suffix(".bmp"))
        .filter(|_| ctx.webview_label() == "capture" && request.method() == Method::GET)
        .and_then(|generation| generation.parse::<u32>().ok())
        .and_then(|generation| {
            ctx.app_handle()
                .state::<CaptureState>()
                .frame(generation)
                .ok()
        });
    tauri::async_runtime::spawn_blocking(move || {
        let (status, body) = frame.map_or_else(
            || (StatusCode::NOT_FOUND, Vec::new()),
            |frame| (StatusCode::OK, frame.bmp.clone()),
        );
        responder.respond(
            http::Response::builder()
                .status(status)
                .header(header::CONTENT_TYPE, "image/bmp")
                .header(header::CACHE_CONTROL, "no-store")
                .body(body)
                .expect("valid local capture response"),
        );
    });
}

fn capture_bmp(x: i32, y: i32, width: u32, height: u32) -> Result<Vec<u8>, String> {
    use windows::Win32::Graphics::Gdi::*;
    let len = (width as usize)
        .checked_mul(height as usize)
        .and_then(|pixels| pixels.checked_mul(4))
        .filter(|size| *size > 0 && *size <= 256 * 1024 * 1024)
        .ok_or("屏幕尺寸超出截图范围。")?;
    unsafe {
        let screen = GetDC(None);
        if screen.is_invalid() {
            return Err("无法读取桌面画面。".into());
        }
        let memory = CreateCompatibleDC(Some(screen));
        if memory.is_invalid() {
            ReleaseDC(None, screen);
            return Err("无法初始化截图缓冲区。".into());
        }
        let mut bits = std::ptr::null_mut();
        let bitmap_info = BITMAPINFO {
            bmiHeader: BITMAPINFOHEADER {
                biSize: size_of::<BITMAPINFOHEADER>() as u32,
                biWidth: width as i32,
                biHeight: -(height as i32),
                biPlanes: 1,
                biBitCount: 32,
                biCompression: BI_RGB.0,
                ..Default::default()
            },
            ..Default::default()
        };
        let result = CreateDIBSection(
            Some(screen),
            &bitmap_info,
            DIB_RGB_COLORS,
            &mut bits,
            None,
            0,
        )
        .map_err(|_| "无法创建截图缓冲区。")
        .and_then(|bitmap| {
            let old = SelectObject(memory, bitmap.into());
            let captured = if old.is_invalid() || bits.is_null() {
                Err("无法准备截图画面。")
            } else {
                BitBlt(
                    memory,
                    0,
                    0,
                    width as i32,
                    height as i32,
                    Some(screen),
                    x,
                    y,
                    ROP_CODE(SRCCOPY.0 | CAPTUREBLT.0),
                )
                .map_err(|_| "无法截取当前屏幕。")
            };
            let bytes = captured.and_then(|_| {
                if !GdiFlush().as_bool() {
                    return Err("无法读取截取的屏幕画面。");
                }
                Ok(preview_bmp(
                    width,
                    height,
                    std::slice::from_raw_parts(bits.cast::<u8>(), len),
                ))
            });
            if !old.is_invalid() {
                SelectObject(memory, old);
            }
            let _ = DeleteObject(bitmap.into());
            bytes
        });
        let _ = DeleteDC(memory);
        ReleaseDC(None, screen);
        result.map_err(str::to_owned)
    }
}

impl CaptureState {
    fn frame(&self, generation: u32) -> Result<Arc<Frame>, String> {
        self.0
            .lock()
            .map_err(|_| "无法读取截图状态。")?
            .frame
            .as_ref()
            .filter(|frame| frame.info.generation == generation)
            .cloned()
            .ok_or_else(|| "截图会话已结束。".into())
    }
}

#[tauri::command]
pub fn begin_capture(app: AppHandle) {
    request_capture(&app);
}

#[tauri::command]
pub fn capture_info(window: WebviewWindow, state: State<'_, CaptureState>) -> Option<CaptureInfo> {
    if window.label() != "capture" {
        return None;
    }
    state.0.lock().ok()?.frame.as_ref().map(|frame| frame.info)
}

#[tauri::command]
pub fn show_capture(
    window: WebviewWindow,
    state: State<'_, CaptureState>,
    generation: u32,
) -> Result<(), String> {
    if window.label() != "capture" {
        return Err("截图窗口不可用。".into());
    }
    let frame = state.frame(generation)?;
    window.set_focusable(true).map_err(|e| e.to_string())?;
    window
        .set_ignore_cursor_events(false)
        .map_err(|e| e.to_string())?;
    window
        .set_position(PhysicalPosition::new(frame.x, frame.y))
        .map_err(|e| e.to_string())?;
    window
        .set_size(PhysicalSize::new(frame.info.width, frame.info.height))
        .map_err(|e| e.to_string())?;
    window.show().map_err(|e| e.to_string())?;
    window.set_focus().map_err(|e| e.to_string())
}

pub fn clear_capture(app: &AppHandle, generation: Option<u32>) {
    let state = app.state::<CaptureState>();
    let generation = {
        let Ok(mut session) = state.0.lock() else {
            return;
        };
        if generation.is_some_and(|generation| session.generation != generation) {
            return;
        }
        session.active = false;
        session.copied = false;
        session.frame = None;
        session.generation
    };
    if let Some(window) = app.get_webview_window("capture") {
        let _ = window.hide();
        let _ = app.emit_to("capture", "capture-parked", generation);
    }
}

#[tauri::command]
pub fn show_capture_feedback(
    window: WebviewWindow,
    state: State<'_, CaptureState>,
    generation: u32,
) -> Result<(), String> {
    if window.label() != "capture" {
        return Err("截图窗口不可用。".into());
    }
    {
        let mut session = state.0.lock().map_err(|_| "无法读取截图状态。")?;
        if !session.active || !session.copied || session.generation != generation {
            return Err("截图会话已结束。".into());
        }
        session.active = false;
        session.copied = false;
        session.frame = None;
    }
    let place = || {
        let monitor = window
            .current_monitor()
            .map_err(|e| e.to_string())?
            .ok_or("找不到截图屏幕。")?;
        let work = monitor.work_area();
        let scale = monitor.scale_factor();
        let size = PhysicalSize::new(
            (212.0 * scale).round() as u32,
            (42.0 * scale).round() as u32,
        );
        window.hide().map_err(|e| e.to_string())?;
        window.set_focusable(false).map_err(|e| e.to_string())?;
        window
            .set_ignore_cursor_events(true)
            .map_err(|e| e.to_string())?;
        window.set_size(size).map_err(|e| e.to_string())?;
        window
            .set_position(PhysicalPosition::new(
                work.position.x + (work.size.width.saturating_sub(size.width) / 2) as i32,
                work.position.y + (24.0 * scale).round() as i32,
            ))
            .map_err(|e| e.to_string())?;
        window.show().map_err(|e| e.to_string())
    };
    if place().is_err() {
        clear_capture(window.app_handle(), Some(generation));
    }
    Ok(())
}

#[tauri::command]
pub fn hide_capture_feedback(
    window: WebviewWindow,
    state: State<'_, CaptureState>,
    generation: u32,
) {
    if window.label() != "capture" {
        return;
    }
    if state
        .0
        .lock()
        .is_ok_and(|session| !session.active && session.generation == generation)
    {
        clear_capture(window.app_handle(), Some(generation));
    }
}

#[tauri::command]
pub fn retire_capture(window: WebviewWindow, state: State<'_, CaptureState>, generation: u32) {
    if window.label() != "capture" {
        return;
    }
    if state
        .0
        .lock()
        .is_ok_and(|session| !session.active && session.generation == generation)
        && !window.is_visible().unwrap_or(true)
    {
        let _ = window.destroy();
    }
}

#[tauri::command]
pub fn cancel_capture(app: AppHandle, generation: u32, error: Option<String>) {
    if app.state::<CaptureState>().frame(generation).is_err() {
        return;
    }
    clear_capture(&app, Some(generation));
    if let Some(message) = error {
        crate::show_panel(&app);
        let _ = app.emit_to("main", "capture-error", message);
    }
}

fn render_selection(
    frame: &Frame,
    selection: Selection,
    marks: &[u8],
) -> Result<RgbaImage, String> {
    let width = selection
        .width
        .min(frame.info.width.saturating_sub(selection.x));
    let height = selection
        .height
        .min(frame.info.height.saturating_sub(selection.y));
    if width == 0 || height == 0 {
        return Err("请拖动选择有效的截图区域。".into());
    }
    let mut selected = RgbaImage::new(width, height);
    let stride = frame.info.width as usize * 4;
    let crop_stride = width as usize * 4;
    let start = BMP_HEADER_SIZE + selection.y as usize * stride + selection.x as usize * 4;
    for (row, target) in selected
        .as_flat_samples_mut()
        .samples
        .chunks_exact_mut(crop_stride)
        .enumerate()
    {
        let offset = start + row * stride;
        let source = &frame.bmp[offset..offset + crop_stride];
        for (pixel, &[b, g, r, _]) in target
            .as_chunks_mut::<4>()
            .0
            .iter_mut()
            .zip(source.as_chunks::<4>().0)
        {
            *pixel = [r, g, b, 255];
        }
    }
    if !marks.is_empty() {
        let mut limits = image::Limits::default();
        limits.max_image_width = Some(width);
        limits.max_image_height = Some(height);
        let decoder = PngDecoder::with_limits(Cursor::new(marks), limits)
            .map_err(|_| "无法读取截图标注。")?;
        if decoder.dimensions() != (width, height) {
            return Err("截图标注与选区不匹配。".into());
        }
        let overlay = DynamicImage::from_decoder(decoder)
            .map_err(|_| "无法读取截图标注。")?
            .into_rgba8();
        image::imageops::overlay(&mut selected, &overlay, 0, 0);
    }
    Ok(selected)
}

#[tauri::command]
pub async fn copy_capture(
    window: WebviewWindow,
    state: State<'_, CaptureState>,
    request: Request<'_>,
) -> Result<(), String> {
    if window.label() != "capture" {
        return Err("截图窗口不可用。".into());
    }
    let (metadata, marks) = match request.body() {
        InvokeBody::Json(metadata) => (CopyCapture::deserialize(metadata), Vec::new()),
        InvokeBody::Raw(marks) => {
            if marks.len() > 32 * 1024 * 1024 {
                return Err("截图标注文件过大。".into());
            }
            let metadata = request
                .headers()
                .get("x-mygui-capture")
                .and_then(|value| value.to_str().ok())
                .ok_or("缺少截图选区。")?;
            (serde_json::from_str(metadata), marks.clone())
        }
    };
    let CopyCapture {
        generation,
        selection,
    } = metadata.map_err(|_| "截图选区无效。")?;
    let frame = state.frame(generation)?;
    tauri::async_runtime::spawn_blocking(move || {
        let selected = render_selection(&frame, selection, &marks)?;
        let state = window.app_handle().state::<CaptureState>();
        let mut session = state.0.lock().map_err(|_| "无法读取截图状态。")?;
        if !session.active || session.copied || session.generation != generation {
            return Err("截图会话已结束。".into());
        }
        Clipboard::new()
            .and_then(|mut clipboard| {
                clipboard.set_image(ImageData {
                    width: selected.width() as usize,
                    height: selected.height() as usize,
                    bytes: Cow::Owned(selected.into_raw()),
                })
            })
            .map_err(|e| format!("无法将截图复制到剪贴板：{e}"))?;
        session.copied = true;
        Ok(())
    })
    .await
    .map_err(|error| error.to_string())?
}

#[cfg(test)]
mod tests {
    use super::*;
    use image::{codecs::png::PngEncoder, ColorType, ImageEncoder, Rgba};

    #[test]
    fn composites_annotations_at_the_original_crop_size() {
        let dib = RgbaImage::from_fn(4, 4, |x, y| Rgba([80, y as u8, x as u8, 0]));
        let frame = Frame {
            info: CaptureInfo {
                generation: 1,
                width: 4,
                height: 4,
            },
            x: 0,
            y: 0,
            bmp: preview_bmp(4, 4, dib.as_raw()),
        };
        let mut marks = RgbaImage::new(2, 2);
        let red = Rgba([255, 69, 58, 255]);
        marks.put_pixel(1, 0, red);
        let mut png = Vec::new();
        PngEncoder::new(&mut png)
            .write_image(marks.as_raw(), 2, 2, ColorType::Rgba8.into())
            .unwrap();

        let crop = render_selection(
            &frame,
            Selection {
                x: 1,
                y: 1,
                width: 2,
                height: 2,
            },
            &png,
        )
        .unwrap();
        assert_eq!(crop.dimensions(), (2, 2));
        assert_eq!(crop.get_pixel(0, 0), &Rgba([1, 1, 80, 255]));
        assert_eq!(crop.get_pixel(1, 0), &red);
        assert_eq!(crop.get_pixel(1, 1), &Rgba([2, 2, 80, 255]));
        assert!(render_selection(
            &frame,
            Selection {
                x: 1,
                y: 1,
                width: 3,
                height: 3
            },
            &png
        )
        .is_err());
    }
}
