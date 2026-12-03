use std::{
    collections::{HashMap, HashSet},
    path::{Path, PathBuf},
    sync::Mutex,
    time::{SystemTime, UNIX_EPOCH},
};
use windows::{
    core::{Interface, PCWSTR, PWSTR},
    Win32::{
        Foundation::{CloseHandle, HWND, LPARAM},
        System::{
            Com::{CoCreateInstance, IPersistFile, CLSCTX_INPROC_SERVER, STGM_READ},
            Threading::{
                OpenProcess, QueryFullProcessImageNameW, PROCESS_NAME_WIN32,
                PROCESS_QUERY_LIMITED_INFORMATION,
            },
        },
        UI::{
            Accessibility::{SetWinEventHook, HWINEVENTHOOK},
            Shell::{
                FOLDERID_CommonPrograms, FOLDERID_Desktop, FOLDERID_Programs,
                FOLDERID_PublicDesktop, IShellLinkW, ShellLink,
            },
            WindowsAndMessaging::{
                EnumWindows, GetWindow, GetWindowLongW, GetWindowThreadProcessId, IsWindowVisible,
                EVENT_SYSTEM_FOREGROUND, GWL_EXSTYLE, GW_OWNER, WINEVENT_OUTOFCONTEXT,
                WINEVENT_SKIPOWNPROCESS, WS_EX_APPWINDOW, WS_EX_TOOLWINDOW,
            },
        },
    },
};

use super::{location::known_folder, wide, Apartment, Application};

const HISTORY_LIMIT: usize = 128;
static FOREGROUND: Mutex<Vec<(String, u64)>> = Mutex::new(Vec::new());

pub(super) fn now() -> u64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap_or_default()
        .as_millis() as u64
}

pub(crate) fn track_foreground() {
    // Out-of-context events are delivered on this thread's Windows message loop.
    unsafe {
        SetWinEventHook(
            EVENT_SYSTEM_FOREGROUND,
            EVENT_SYSTEM_FOREGROUND,
            None,
            Some(on_foreground),
            0,
            0,
            WINEVENT_OUTOFCONTEXT | WINEVENT_SKIPOWNPROCESS,
        );
    }
}

unsafe extern "system" fn on_foreground(
    _: HWINEVENTHOOK,
    _: u32,
    hwnd: HWND,
    _: i32,
    _: i32,
    _: u32,
    _: u32,
) {
    let mut pid = 0;
    unsafe {
        GetWindowThreadProcessId(hwnd, Some(&mut pid));
    }
    if pid == 0 {
        return;
    }
    let Some(path) = executable(pid) else { return };
    let path = path.to_lowercase();
    if let Ok(mut history) = FOREGROUND.try_lock() {
        history.retain(|(existing, _)| *existing != path);
        if history.len() == HISTORY_LIMIT {
            history.remove(0);
        }
        history.push((path, now()));
    }
}

fn executable(pid: u32) -> Option<String> {
    let mut path = [0u16; 4096];
    let mut length = path.len() as u32;
    unsafe {
        let handle = OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, false, pid).ok()?;
        let result = QueryFullProcessImageNameW(
            handle,
            PROCESS_NAME_WIN32,
            PWSTR(path.as_mut_ptr()),
            &mut length,
        );
        let _ = CloseHandle(handle);
        result.ok()?;
    }
    String::from_utf16(&path[..length as usize]).ok()
}

pub(super) fn foreground_times() -> HashMap<String, u64> {
    FOREGROUND
        .lock()
        .map(|items| items.iter().cloned().collect())
        .unwrap_or_default()
}

pub(super) fn running_apps() -> Vec<Application> {
    unsafe extern "system" fn collect(hwnd: HWND, arg: LPARAM) -> windows::core::BOOL {
        let style = unsafe { GetWindowLongW(hwnd, GWL_EXSTYLE) } as u32;
        let taskbar = style & WS_EX_APPWINDOW.0 != 0
            || (style & WS_EX_TOOLWINDOW.0 == 0 && unsafe { GetWindow(hwnd, GW_OWNER).is_err() });
        if taskbar && unsafe { IsWindowVisible(hwnd).as_bool() } {
            let mut pid = 0;
            unsafe {
                GetWindowThreadProcessId(hwnd, Some(&mut pid));
            }
            if pid != 0 && pid != std::process::id() {
                unsafe { &mut *(arg.0 as *mut HashSet<u32>) }.insert(pid);
            }
        }
        true.into()
    }
    let mut apps = Vec::new();
    let mut pids: HashSet<u32> = HashSet::new();
    let _ = unsafe {
        EnumWindows(
            Some(collect),
            LPARAM((&mut pids as *mut HashSet<u32>) as isize),
        )
    };
    for pid in pids {
        let Some(path) = executable(pid) else {
            continue;
        };
        let Some(name) = Path::new(&path).file_stem().and_then(|name| name.to_str()) else {
            continue;
        };
        if matches!(
            name.to_ascii_lowercase().as_str(),
            "explorer"
                | "applicationframehost"
                | "searchapp"
                | "searchhost"
                | "startmenuexperiencehost"
                | "shellexperiencehost"
                | "textinputhost"
        ) {
            continue;
        }

        apps.push(Application::new(
            name,
            path.clone(),
            Some(path.clone()),
            path.to_lowercase(),
        ));
    }
    apps
}

fn shortcut(path: &Path) -> Option<(String, String)> {
    let path = wide(path.as_os_str());
    let mut file = [0u16; 4096];
    let mut args = [0u16; 4096];
    unsafe {
        let link: IShellLinkW = CoCreateInstance(&ShellLink, None, CLSCTX_INPROC_SERVER).ok()?;
        let persist: IPersistFile = link.cast().ok()?;
        persist.Load(PCWSTR(path.as_ptr()), STGM_READ).ok()?;
        link.GetPath(&mut file, std::ptr::null_mut(), 0).ok()?;
        // Only distinguish shortcuts with arguments from a plain executable for deduplication.
        link.GetArguments(&mut args).ok()?;
    }
    let end = file.iter().position(|&unit| unit == 0)?;
    let exe = String::from_utf16(&file[..end]).ok()?;
    let is_executable = Path::new(&exe)
        .extension()
        .is_some_and(|ext| ext.eq_ignore_ascii_case("exe"));
    is_executable.then(|| {
        let identity = if args[0] == 0 {
            exe.to_lowercase()
        } else {
            String::new()
        };
        (exe, identity)
    })
}

pub(super) fn shortcut_apps() -> Vec<Application> {
    let Some(_apartment) = Apartment::enter().ok() else {
        return Vec::new();
    };
    let roots = [
        FOLDERID_Desktop,
        FOLDERID_PublicDesktop,
        FOLDERID_Programs,
        FOLDERID_CommonPrograms,
    ];
    let mut apps = Vec::new();
    let mut budget = 4096;
    for (index, root) in roots.iter().enumerate() {
        if let Some(path) = known_folder(root) {
            scan(&path, if index < 2 { 0 } else { 5 }, &mut budget, &mut apps);
        }
    }
    if let Some(roaming) = std::env::var_os("APPDATA") {
        let taskbar = PathBuf::from(roaming)
            .join(r"Microsoft\Internet Explorer\Quick Launch\User Pinned\TaskBar");
        scan(&taskbar, 0, &mut budget, &mut apps);
    }
    apps
}

fn scan(folder: &Path, depth: u8, budget: &mut usize, apps: &mut Vec<Application>) {
    let Ok(entries) = folder.read_dir() else {
        return;
    };
    for entry in entries {
        if *budget == 0 {
            break;
        }
        *budget -= 1;
        let Ok(entry) = entry else { continue };
        let path = entry.path();
        if depth > 0 && entry.file_type().is_ok_and(|ty| ty.is_dir()) {
            scan(&path, depth - 1, budget, apps);
        }
        let Some((target, name, ext)) = path
            .to_str()
            .zip(path.file_stem().and_then(|name| name.to_str()))
            .zip(path.extension())
            .map(|((target, name), ext)| (target, name, ext))
        else {
            continue;
        };
        if !entry.file_type().is_ok_and(|ty| ty.is_file()) {
            continue;
        }
        let (exe, identity) = if ext.eq_ignore_ascii_case("exe") {
            (Some(target.to_owned()), target.to_lowercase())
        } else if ext.eq_ignore_ascii_case("lnk") {
            let resolved = shortcut(&path);
            let identity = resolved
                .as_ref()
                .map(|(_, id)| id)
                .filter(|id| !id.is_empty())
                .cloned()
                .unwrap_or_else(|| target.to_lowercase());
            (resolved.map(|(exe, _)| exe), identity)
        } else {
            continue;
        };
        apps.push(Application::new(name, target.to_owned(), exe, identity));
    }
}

pub(super) fn read_history(path: &Path) -> HashMap<String, u64> {
    let Ok(data) = std::fs::read(path) else {
        return HashMap::new();
    };
    serde_json::from_slice(&data).unwrap_or_default()
}

pub(super) fn write_history(
    path: &Path,
    history: &mut HashMap<String, u64>,
) -> std::io::Result<()> {
    use std::io::Write;
    if history.len() > HISTORY_LIMIT {
        let mut entries: Vec<_> = history.drain().collect();
        entries.sort_unstable_by_key(|(_, time)| std::cmp::Reverse(*time));
        history.extend(entries.into_iter().take(HISTORY_LIMIT));
    }
    let dir = path
        .parent()
        .ok_or_else(|| std::io::Error::other("missing app config directory"))?;
    std::fs::create_dir_all(dir)?;
    let mut file = tempfile::NamedTempFile::new_in(dir)?;
    serde_json::to_writer(&mut file, history)?;
    file.flush()?;
    file.persist(path)?;
    Ok(())
}
