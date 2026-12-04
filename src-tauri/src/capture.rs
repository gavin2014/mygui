use arboard::{Clipboard, ImageData};
use image::{
    codecs::png::{PngDecoder, PngEncoder},
    ColorType, DynamicImage, ImageDecoder, ImageEncoder, RgbaImage,
};
use serde::{Deserialize, Serialize};
use std::{
    borrow::Cow,
    io::Cursor,
    sync::{Arc, Mutex},
};
use tauri::{
    ipc::{InvokeBody, Request, Response},
    AppHandle, Emitter, Manager, PhysicalPosition, PhysicalSize, State, WebviewWindow,
};

#[derive(Default)]
pub struct CaptureState(Mutex<Session>);

#[derive(Default)]
struct Session {
    generation: u32,
    active: bool,
    frame: Option<Arc<Frame>>,
}

struct Frame {
    info: CaptureInfo,
    x: i32,
    y: i32,
    image: RgbaImage,
    preview: Vec<u8>,
}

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
    let position = *monitor.position();
    let size = *monitor.size();
    let info = CaptureInfo {
        generation,
        width: size.width,
        height: size.height,
    };
    let app = app.clone();
    tauri::async_runtime::spawn_blocking(move || {
        if panel_was_visible {
            // Wait for the compositor to apply the panel hide before sampling the desktop.
            unsafe {
                let _ = windows::Win32::Graphics::Dwm::DwmFlush();
            }
        }
        let result = capture_frame(info, position.x, position.y).and_then(|frame| {
            crate::tool_window(&app, "capture").map_err(|error| error.to_string())?;
            Ok(frame)
        });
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
    let image = capture_pixels(x, y, info.width, info.height)?;
    // Keep the original pixels for the clipboard. Only the selection preview is scaled.
    let resized;
    let preview_image = if info.width > 2560 || info.height > 2560 {
        let ratio = 2560.0 / f64::from(info.width.max(info.height));
        resized = image::imageops::resize(
            &image,
            (f64::from(info.width) * ratio).round() as u32,
            (f64::from(info.height) * ratio).round() as u32,
            image::imageops::FilterType::Triangle,
        );
        &resized
    } else {
        &image
    };
    let mut preview = Vec::new();
    PngEncoder::new(&mut preview)
        .write_image(
            preview_image.as_raw(),
            preview_image.width(),
            preview_image.height(),
            ColorType::Rgba8.into(),
        )
        .map_err(|_| "无法生成截图预览。")?;
    Ok(Frame {
        info,
        x,
        y,
        image,
        preview,
    })
}

fn capture_pixels(x: i32, y: i32, width: u32, height: u32) -> Result<RgbaImage, String> {
    use windows::Win32::Graphics::Gdi::*;
    let len = (width as usize)
        .checked_mul(height as usize)
        .and_then(|pixels| pixels.checked_mul(4))
        .filter(|size| *size > 0 && *size <= 256 * 1024 * 1024)
        .ok_or("屏幕尺寸超出截图范围。")?;
    // Capture to a top-down 32-bit Windows DIB and convert BGRA bytes to opaque RGBA.
    let mut pixels = unsafe {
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
                Ok(std::slice::from_raw_parts(bits.cast::<u8>(), len).to_vec())
            });
            if !old.is_invalid() {
                SelectObject(memory, old);
            }
            let _ = DeleteObject(bitmap.into());
            bytes
        });
        let _ = DeleteDC(memory);
        ReleaseDC(None, screen);
        result?
    };
    for pixel in pixels.as_chunks_mut::<4>().0 {
        pixel.swap(0, 2);
        pixel[3] = 255;
    }
    RgbaImage::from_raw(width, height, pixels).ok_or_else(|| "截图像素数据无效。".into())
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
pub fn capture_preview(
    window: WebviewWindow,
    state: State<'_, CaptureState>,
    generation: u32,
) -> Result<Response, String> {
    if window.label() != "capture" {
        return Err("截图窗口不可用。".into());
    }
    Ok(Response::new(state.frame(generation)?.preview.clone()))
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
    if let Ok(mut session) = state.0.lock() {
        if generation.is_some_and(|generation| session.generation != generation) {
            return;
        }
        session.active = false;
        session.frame = None;
    }
    if let Some(window) = app.get_webview_window("capture") {
        let _ = window.hide();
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
    frame: &RgbaImage,
    selection: Selection,
    marks: &[u8],
) -> Result<RgbaImage, String> {
    let width = selection
        .width
        .min(frame.width().saturating_sub(selection.x));
    let height = selection
        .height
        .min(frame.height().saturating_sub(selection.y));
    if width == 0 || height == 0 {
        return Err("请拖动选择有效的截图区域。".into());
    }
    let mut selected =
        image::imageops::crop_imm(frame, selection.x, selection.y, width, height).to_image();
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
        InvokeBody::Json(metadata) => (serde_json::from_value(metadata.clone()), Vec::new()),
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
        let selected = render_selection(&frame.image, selection, &marks)?;
        let app = window.app_handle();
        let state = app.state::<CaptureState>();
        let session = state.0.lock().map_err(|_| "无法读取截图状态。")?;
        if !session.active || session.generation != generation {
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
        drop(session);
        clear_capture(app, Some(generation));
        Ok(())
    })
    .await
    .map_err(|error| error.to_string())?
}

#[cfg(test)]
mod tests {
    use super::*;
    use image::Rgba;

    #[test]
    fn composites_annotations_at_the_original_crop_size() {
        let frame = RgbaImage::from_fn(4, 4, |x, y| Rgba([x as u8, y as u8, 80, 255]));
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
        assert_eq!(crop.get_pixel(0, 0), frame.get_pixel(1, 1));
        assert_eq!(crop.get_pixel(1, 0), &red);
        assert_eq!(crop.get_pixel(1, 1), frame.get_pixel(2, 2));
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
