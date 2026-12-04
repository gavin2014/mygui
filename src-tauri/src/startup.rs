use std::{iter, os::windows::ffi::OsStrExt, path::Path};
use tauri::AppHandle;
use windows::{
    core::{w, PCWSTR},
    Win32::{
        Foundation::ERROR_FILE_NOT_FOUND,
        System::Registry::{RegDeleteKeyValueW, RegSetKeyValueW, HKEY_CURRENT_USER, REG_SZ},
    },
};

pub const ARGUMENT: &str = "--autostart";
const RUN_KEY: PCWSTR = w!(r"Software\Microsoft\Windows\CurrentVersion\Run");

fn command(executable: &Path) -> Vec<u16> {
    let quote = u16::from(b'"');
    iter::once(quote)
        .chain(executable.as_os_str().encode_wide())
        .chain([quote, u16::from(b' ')])
        .chain(ARGUMENT.encode_utf16())
        .chain(iter::once(0))
        .collect()
}

pub fn set_enabled(app: &AppHandle, enabled: bool) -> Result<(), String> {
    // NSIS removes the Run entry matching the product name on uninstall.
    let name: Vec<u16> = app
        .config()
        .product_name
        .as_deref()
        .unwrap_or(&app.config().identifier)
        .encode_utf16()
        .chain(iter::once(0))
        .collect();
    let name = PCWSTR(name.as_ptr());
    let status = if enabled {
        let executable = std::env::current_exe()
            .map_err(|error| format!("无法获取随手台的安装路径：{error}"))?;
        let command = command(&executable);
        if command.len() > 261 {
            return Err("安装路径过长，无法开启开机启动。".into());
        }
        unsafe {
            RegSetKeyValueW(
                HKEY_CURRENT_USER,
                RUN_KEY,
                name,
                REG_SZ.0,
                Some(command.as_ptr().cast()),
                (command.len() * size_of::<u16>()) as u32,
            )
        }
    } else {
        let status = unsafe { RegDeleteKeyValueW(HKEY_CURRENT_USER, RUN_KEY, name) };
        if status == ERROR_FILE_NOT_FOUND {
            return Ok(());
        }
        status
    };
    status
        .ok()
        .map_err(|error| format!("无法设置开机启动：{error}"))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn startup_command_quotes_paths_with_spaces_and_chinese_characters() {
        let path = r"C:\Program Files\随手台\mygui.exe";
        let encoded = command(Path::new(path));
        let (terminator, text) = encoded.split_last().unwrap();
        assert_eq!(*terminator, 0);
        assert_eq!(
            String::from_utf16(text).unwrap(),
            format!("\"{path}\" {ARGUMENT}")
        );
    }
}
