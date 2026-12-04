use std::sync::atomic::{AtomicBool, Ordering::Relaxed};
use tauri::WebviewWindow;
use windows::Win32::{
    Foundation::{HWND, LPARAM, LRESULT, WPARAM},
    UI::{
        Shell::{DefSubclassProc, RemoveWindowSubclass, SetWindowSubclass},
        WindowsAndMessaging::{WM_MOVING, WM_NCDESTROY, WM_SIZING},
    },
};

static MANUAL_POSITION: AtomicBool = AtomicBool::new(false);
static MANUAL_SIZE: AtomicBool = AtomicBool::new(false);

pub fn track_manual_layout(window: &WebviewWindow) -> Result<(), Box<dyn std::error::Error>> {
    let hwnd = HWND(window.hwnd()?.0);
    unsafe { SetWindowSubclass(hwnd, Some(track_layout), 0, 0) }.ok()?;
    Ok(())
}

unsafe extern "system" fn track_layout(
    hwnd: HWND,
    message: u32,
    wparam: WPARAM,
    lparam: LPARAM,
    id: usize,
    _: usize,
) -> LRESULT {
    // Windows sends these messages during an interactive move/resize, not SetWindowPos.
    match message {
        WM_MOVING => MANUAL_POSITION.store(true, Relaxed),
        WM_SIZING => {
            MANUAL_POSITION.store(true, Relaxed);
            MANUAL_SIZE.store(true, Relaxed);
        }
        WM_NCDESTROY => {
            let _ = RemoveWindowSubclass(hwnd, Some(track_layout), id);
        }
        _ => {}
    }
    DefSubclassProc(hwnd, message, wparam, lparam)
}

pub fn keeps_position(window: &WebviewWindow) -> bool {
    if !MANUAL_POSITION.load(Relaxed) {
        return false;
    }
    // Check the top drag strip against current work areas in case a monitor was removed.
    let (Ok(position), Ok(size), Ok(monitors)) = (
        window.outer_position(),
        window.outer_size(),
        window.available_monitors(),
    ) else {
        return false;
    };
    let x = i64::from(position.x) + i64::from(size.width) / 2;
    let y = i64::from(position.y) + 14;
    monitors.iter().any(|monitor| {
        let work = monitor.work_area();
        let left = i64::from(work.position.x);
        let top = i64::from(work.position.y);
        (left..left + i64::from(work.size.width)).contains(&x)
            && (top..top + i64::from(work.size.height)).contains(&y)
    })
}

#[tauri::command]
pub fn drag_panel(window: WebviewWindow, resize: bool) -> Result<(), String> {
    if window.label() != "main" {
        return Err("操作仅对主面板可用。".into());
    }
    crate::window_drag::start(window, resize)
}

#[tauri::command]
pub fn resize_panel(window: WebviewWindow, height: u32) -> Result<(), String> {
    if window.label() != "main" || MANUAL_SIZE.load(Relaxed) {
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
