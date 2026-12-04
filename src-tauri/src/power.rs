use serde::Deserialize;
use std::mem::size_of;
use tauri::{async_runtime::spawn_blocking, WebviewWindow};
use windows::{
    core::{Error, Result, PCWSTR},
    Win32::{
        Foundation::{CloseHandle, GetLastError, ERROR_NOT_ALL_ASSIGNED, HANDLE, LUID},
        Security::{
            AdjustTokenPrivileges, LookupPrivilegeValueW, LUID_AND_ATTRIBUTES,
            SE_PRIVILEGE_ENABLED, SE_SHUTDOWN_NAME, TOKEN_ADJUST_PRIVILEGES, TOKEN_PRIVILEGES,
            TOKEN_QUERY,
        },
        System::{
            Power::SetSuspendState,
            Shutdown::{ExitWindowsEx, LockWorkStation, EWX_POWEROFF, SHTDN_REASON_FLAG_PLANNED},
            Threading::{GetCurrentProcess, OpenProcessToken},
        },
    },
};

#[derive(Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum PowerAction {
    Shutdown,
    Sleep,
    Lock,
}

struct ShutdownPrivilege {
    token: HANDLE,
    previous: TOKEN_PRIVILEGES,
}

impl ShutdownPrivilege {
    fn enable() -> Result<Self> {
        let mut token = HANDLE::default();
        unsafe {
            OpenProcessToken(
                GetCurrentProcess(),
                TOKEN_ADJUST_PRIVILEGES | TOKEN_QUERY,
                &mut token,
            )?
        };
        let mut privilege = Self {
            token,
            previous: TOKEN_PRIVILEGES::default(),
        };
        let mut luid = LUID::default();
        unsafe {
            LookupPrivilegeValueW(PCWSTR::null(), SE_SHUTDOWN_NAME, &mut luid)?;
            let desired = TOKEN_PRIVILEGES {
                PrivilegeCount: 1,
                Privileges: [LUID_AND_ATTRIBUTES {
                    Luid: luid,
                    Attributes: SE_PRIVILEGE_ENABLED,
                }],
            };
            let mut previous_size = 0;
            AdjustTokenPrivileges(
                token,
                false,
                Some(&desired),
                size_of::<TOKEN_PRIVILEGES>() as u32,
                Some(&mut privilege.previous),
                Some(&mut previous_size),
            )?;
            if GetLastError() == ERROR_NOT_ALL_ASSIGNED {
                return Err(Error::from_win32());
            }
        }
        Ok(privilege)
    }
}

impl Drop for ShutdownPrivilege {
    fn drop(&mut self) {
        unsafe {
            if self.previous.PrivilegeCount != 0 {
                let _ =
                    AdjustTokenPrivileges(self.token, false, Some(&self.previous), 0, None, None);
            }
            let _ = CloseHandle(self.token);
        }
    }
}

impl PowerAction {
    fn perform(self) -> Result<()> {
        if matches!(self, Self::Lock) {
            return unsafe { LockWorkStation() };
        }
        let _privilege = ShutdownPrivilege::enable()?;
        unsafe {
            match self {
                Self::Shutdown => ExitWindowsEx(EWX_POWEROFF, SHTDN_REASON_FLAG_PLANNED),
                Self::Sleep => SetSuspendState(false, false, false)
                    .then_some(())
                    .ok_or_else(Error::from_win32),
                Self::Lock => unreachable!(),
            }
        }
    }
}

#[tauri::command]
pub async fn run_power_action(
    window: WebviewWindow,
    action: PowerAction,
) -> std::result::Result<(), String> {
    if window.label() != "main" {
        return Err("请从主面板执行系统操作。".into());
    }
    // Windows holds the suspend call until the machine wakes. Keep it off the UI thread
    // and serialize requests while the process token has the shutdown privilege enabled.
    static POWER_ACTION: tauri::async_runtime::Mutex<()> =
        tauri::async_runtime::Mutex::const_new(());
    let _busy = POWER_ACTION.try_lock().map_err(|_| "系统操作正在进行。")?;
    window.hide().map_err(|e| e.to_string())?;
    let result = spawn_blocking(move || action.perform())
        .await
        .map_err(|e| e.to_string())
        .and_then(|result| result.map_err(|e| e.to_string()));
    if let Err(error) = result {
        let _ = window.show();
        let _ = window.set_focus();
        return Err(format!("系统操作失败：{error}"));
    }
    Ok(())
}
