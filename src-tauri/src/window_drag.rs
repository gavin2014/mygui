use tauri::WebviewWindow;
use windows::Win32::{
    Foundation::{HWND, LPARAM, POINT, WPARAM},
    UI::{
        Input::KeyboardAndMouse::{GetAsyncKeyState, ReleaseCapture, VK_LBUTTON},
        WindowsAndMessaging::{
            GetCursorPos, PostMessageW, HTBOTTOMRIGHT, HTCAPTION, WM_NCLBUTTONDOWN,
        },
    },
};

pub fn start(window: WebviewWindow, resize: bool) -> Result<(), String> {
    let target = window.clone();
    window
        .run_on_main_thread(move || {
            let Ok(hwnd) = target.hwnd() else { return };
            let mut point = POINT::default();
            unsafe {
                if GetAsyncKeyState(i32::from(VK_LBUTTON.0)) >= 0
                    || GetCursorPos(&mut point).is_err()
                {
                    return;
                }
                let _ = ReleaseCapture();
                let hit = if resize { HTBOTTOMRIGHT } else { HTCAPTION };
                // WM_NCLBUTTONDOWN packs signed screen coordinates into LPARAM.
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
