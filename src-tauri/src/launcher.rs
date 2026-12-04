use serde::Serialize;
use std::{
    collections::{HashMap, HashSet},
    ffi::OsStr,
    os::windows::ffi::OsStrExt,
    path::{Path, PathBuf},
    sync::{
        atomic::{AtomicBool, Ordering},
        Mutex,
    },
    time::{Duration, Instant},
};
use tauri::{async_runtime::spawn_blocking, AppHandle, Emitter, Manager};
use windows::{
    core::{w, PCWSTR, PWSTR},
    Win32::{
        Foundation::ERROR_INSUFFICIENT_BUFFER,
        Storage::Packaging::Appx::{GetPackagePathByFullName, GetPackagesByPackageFamily},
        System::Com::{CoInitializeEx, CoTaskMemFree, CoUninitialize, COINIT_APARTMENTTHREADED},
        UI::{Shell::*, WindowsAndMessaging::SW_SHOWNORMAL},
    },
};

mod catalog;
mod icons;
mod location;
mod matching;
mod search;

struct Apartment;

impl Apartment {
    fn enter() -> windows::core::Result<Self> {
        unsafe { CoInitializeEx(None, COINIT_APARTMENTTHREADED).ok()? };
        Ok(Self)
    }
}

impl Drop for Apartment {
    fn drop(&mut self) {
        unsafe { CoUninitialize() };
    }
}

fn wide(text: &OsStr) -> Vec<u16> {
    text.encode_wide().chain(Some(0)).collect()
}

fn shell_string(value: PWSTR) -> String {
    let text = unsafe { value.to_string().unwrap_or_default() };
    unsafe { CoTaskMemFree(Some(value.0.cast())) };
    text
}

fn open_shell_item(target: &OsStr, select: bool) -> windows::core::Result<()> {
    let target = wide(target);
    let mut pidl = std::ptr::null_mut();
    unsafe {
        SHParseDisplayName(PCWSTR(target.as_ptr()), None, &mut pidl, 0, None)?;
        let result = if select {
            SHOpenFolderAndSelectItems(pidl, None, 0)
        } else {
            ShellExecuteExW(&mut SHELLEXECUTEINFOW {
                cbSize: std::mem::size_of::<SHELLEXECUTEINFOW>() as u32,
                fMask: SEE_MASK_INVOKEIDLIST | SEE_MASK_NOASYNC | SEE_MASK_FLAG_NO_UI,
                lpVerb: w!("open"),
                lpIDList: pidl.cast(),
                nShow: SW_SHOWNORMAL.0,
                ..Default::default()
            })
        };
        CoTaskMemFree(Some(pidl.cast()));
        result
    }
}

struct Application {
    name: String,
    names: matching::ApplicationNames,
    target: String,
    executable: Option<String>,
    identity: String,
}

impl Application {
    fn new(name: &str, target: String, executable: Option<String>, identity: String) -> Self {
        let aliases = executable
            .as_deref()
            .and_then(|path| Path::new(path).file_stem())
            .and_then(OsStr::to_str);
        let mut names = matching::ApplicationNames::new(name, &target);
        if let Some(alias) = aliases {
            names.add_alias(alias);
        }
        Self {
            name: name.to_owned(),
            names,
            target,
            executable,
            identity,
        }
    }

    fn shell_path(&self) -> String {
        if Path::new(&self.target).is_absolute() {
            self.target.clone()
        } else {
            format!("shell:AppsFolder\\{}", self.target)
        }
    }
}

#[derive(Serialize)]
pub struct AppMatch {
    name: String,
    target: String,
    exact: bool,
}

#[derive(Default)]
pub struct LauncherState {
    applications: Mutex<Option<(Instant, Vec<Application>)>>,
    icons: Mutex<HashMap<String, Option<String>>>,
    refreshing: AtomicBool,
    history: Mutex<HashMap<String, u64>>,
    history_path: Option<PathBuf>,
}

pub(crate) fn refresh_catalog(app: &AppHandle) {
    let Some(state) = app.try_state::<LauncherState>() else {
        return;
    };
    let is_fresh = state.applications.lock().is_ok_and(|cache| {
        cache
            .as_ref()
            .is_some_and(|(time, _)| time.elapsed() < Duration::from_secs(5))
    });
    if is_fresh || state.refreshing.swap(true, Ordering::AcqRel) {
        return;
    }
    let app = app.clone();
    spawn_blocking(move || {
        let state = app.state::<LauncherState>();
        let applications = build_catalog();
        if let Ok(mut cache) = state.applications.lock() {
            *cache = Some((Instant::now(), applications));
        }
        state.refreshing.store(false, Ordering::Release);
        let _ = app.emit_to("main", "application-catalog-updated", ());
    });
}

pub(crate) use catalog::track_foreground;

fn read_applications() -> windows::core::Result<Vec<Application>> {
    let _apartment = Apartment::enter()?;
    unsafe {
        let folder: IShellItem = SHGetKnownFolderItem(&FOLDERID_AppsFolder, KF_FLAG_DEFAULT, None)?;
        let items: IEnumShellItems = folder.BindToHandler(None, &BHID_EnumItems)?;
        let mut applications = Vec::new();
        loop {
            let mut entry = [None];
            items.Next(&mut entry, None)?;
            let [Some(item)] = entry else { break };
            let (Ok(name), Ok(target)) = (
                item.GetDisplayName(SIGDN_NORMALDISPLAY).map(shell_string),
                item.GetDisplayName(SIGDN_PARENTRELATIVEPARSING)
                    .map(shell_string),
            ) else {
                continue;
            };
            if !name.is_empty() && !target.is_empty() {
                // Windows exposes a localized AppsFolder entry and a separate mstsc shortcut.
                let executable = if target.eq_ignore_ascii_case("Microsoft.Windows.RemoteDesktop") {
                    std::env::var_os("SystemRoot").and_then(|root| {
                        PathBuf::from(root)
                            .join(r"System32\mstsc.exe")
                            .into_os_string()
                            .into_string()
                            .ok()
                    })
                } else {
                    None
                };
                let identity = executable.as_deref().unwrap_or(&target).to_lowercase();
                applications.push(Application::new(&name, target, executable, identity));
            }
        }
        Ok(applications)
    }
}

fn build_catalog() -> Vec<Application> {
    let mut apps = read_applications().unwrap_or_default();
    let mut by_label: HashMap<_, _> = apps
        .iter()
        .enumerate()
        .map(|(index, app)| (app.name.to_lowercase(), index))
        .collect();
    for shortcut in catalog::shortcut_apps() {
        let name = shortcut.name.to_lowercase();
        if let Some(&index) = by_label.get(&name) {
            let app = &mut apps[index];
            if app.executable.is_none() && shortcut.executable.is_some() {
                *app = Application::new(
                    &app.name,
                    app.target.clone(),
                    shortcut.executable,
                    shortcut.identity,
                );
                continue;
            }
            if app.identity == shortcut.identity {
                continue;
            }
        } else {
            by_label.insert(name, apps.len());
        }
        apps.push(shortcut);
    }
    let known: HashSet<_> = apps.iter().map(|app| app.identity.clone()).collect();
    apps.extend(
        catalog::running_apps()
            .into_iter()
            .filter(|app| !known.contains(&app.identity)),
    );
    apps
}

impl LauncherState {
    pub fn load(app: &AppHandle) -> Self {
        let history_path = app
            .path()
            .app_config_dir()
            .ok()
            .map(|dir| dir.join("application-history.json"));
        let history = history_path
            .as_deref()
            .map(catalog::read_history)
            .unwrap_or_default();
        Self {
            history: Mutex::new(history),
            history_path,
            ..Default::default()
        }
    }

    fn app_target(&self, target: &str) -> Option<(String, String)> {
        let cache = self.applications.lock().ok()?;
        let app = cache
            .as_ref()?
            .1
            .iter()
            .find(|entry| entry.target == target)?;
        Some((app.shell_path(), app.identity.clone()))
    }

    fn app_location(&self, target: &str) -> Option<(Option<String>, String)> {
        let cache = self.applications.lock().ok()?;
        let app = cache
            .as_ref()?
            .1
            .iter()
            .find(|entry| entry.target == target)?;
        Some((app.executable.clone(), app.shell_path()))
    }

    fn record_launch(&self, identity: String) {
        if let Ok(mut history) = self.history.lock() {
            history.insert(identity, catalog::now());
            if let Some(path) = &self.history_path {
                let _ = catalog::write_history(path, &mut history);
            }
        }
    }
    fn app_icon(&self, target: &str) -> Option<String> {
        if let Some(cached) = self.icons.lock().ok()?.get(target) {
            return cached.clone();
        }
        let (path, _) = self.app_target(target)?;
        let icon = icons::read(&path);
        let mut cache = self.icons.lock().ok()?;
        if cache.len() >= 128 {
            cache.clear();
        }
        cache.insert(target.to_owned(), icon.clone());
        icon
    }

    fn find_apps(&self, query: &str) -> Vec<AppMatch> {
        let Ok(cache) = self.applications.lock() else {
            return Vec::new();
        };
        let Some((_, apps)) = cache.as_ref() else {
            return Vec::new();
        };
        let recent = catalog::foreground_times();
        let history = self.history.lock().ok();
        let query = matching::AppQuery::new(query);
        let mut matching: Vec<_> = apps
            .iter()
            .filter_map(|app| {
                let rank = app.names.rank(&query)?;
                let used = history
                    .as_ref()
                    .and_then(|items| items.get(&app.identity))
                    .copied()
                    .unwrap_or(0);
                let focused = app
                    .executable
                    .as_ref()
                    .and_then(|exe| recent.get(&exe.to_lowercase()))
                    .copied()
                    .unwrap_or(0);
                Some((rank, used.max(focused), app))
            })
            .collect();
        matching.sort_unstable_by_key(|(rank, recent, app)| {
            (
                std::cmp::Reverse(*recent),
                *rank,
                app.name.len(),
                &app.name,
                &app.target,
            )
        });
        let mut seen = HashSet::new();
        matching
            .into_iter()
            .filter(|(_, _, app)| seen.insert(&app.identity))
            .take(6)
            .map(|(rank, _, app)| AppMatch {
                name: app.name.clone(),
                target: app.target.clone(),
                exact: rank <= 1,
            })
            .collect()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn ranks_recent_applications_first_and_deduplicates_shortcuts() {
        let apps = [
            ("Example", "Example.App", "example"),
            ("Example Editor", "Example.Editor", "editor"),
            ("Example Editor", "Example.Editor.Duplicate", "editor"),
            ("Other", "Example.Other", "other"),
        ]
        .into_iter()
        .map(|(name, target, identity)| {
            Application::new(name, target.to_owned(), None, identity.to_owned())
        })
        .collect();
        let state = LauncherState {
            applications: Mutex::new(Some((Instant::now(), apps))),
            refreshing: AtomicBool::new(true),
            history: Mutex::new(HashMap::from([("editor".into(), 10), ("other".into(), 20)])),
            ..Default::default()
        };
        let results = state.find_apps("Example");
        let names: Vec<_> = results.iter().map(|app| app.name.as_str()).collect();
        assert_eq!(names, ["Example Editor", "Example"]);
    }
}

#[tauri::command]
pub async fn application_icons(
    app: AppHandle,
    targets: Vec<String>,
) -> Result<Vec<(String, String)>, String> {
    spawn_blocking(move || {
        let _apartment = Apartment::enter().map_err(|_| "无法读取应用图标。")?;
        let state = app.state::<LauncherState>();
        Ok(targets
            .into_iter()
            .take(6)
            .filter_map(|target| state.app_icon(&target).map(|icon| (target, icon)))
            .collect())
    })
    .await
    .map_err(|_| "无法读取应用图标。".to_owned())?
}

#[tauri::command]
pub async fn find_applications(app: AppHandle, text: String) -> Result<Vec<AppMatch>, String> {
    let query = text.trim();
    if query.is_empty()
        || query.len() > 256
        || query
            .chars()
            .any(|ch| ch.is_control() || "<>:\"\\|?*/".contains(ch))
    {
        return Ok(Vec::new());
    }
    refresh_catalog(&app);
    Ok(app.state::<LauncherState>().find_apps(query))
}

#[tauri::command]
pub async fn open_application(app: AppHandle, target: String) -> Result<(), String> {
    spawn_blocking(move || {
        let state = app.state::<LauncherState>();
        let (path, identity) = state
            .app_target(&target)
            .ok_or("应用列表已变化，请重新搜索。")?;
        let _apartment = Apartment::enter().map_err(|_| "无法初始化 Windows Shell。")?;
        open_shell_item(OsStr::new(&path), false).map_err(|_| "无法打开该应用。")?;
        state.record_launch(identity);
        Ok(())
    })
    .await
    .map_err(|_| "无法打开该应用。".to_owned())?
}

fn package_directory(target: &str) -> Option<PathBuf> {
    let (family, _) = target.split_once('!')?;
    let family = wide(OsStr::new(family));
    let family = PCWSTR(family.as_ptr());
    let (mut count, mut length) = (0, 0);
    if unsafe { GetPackagesByPackageFamily(family, &mut count, None, &mut length, None) }
        != ERROR_INSUFFICIENT_BUFFER
    {
        return None;
    }
    let mut names = vec![PWSTR::null(); count as usize];
    let mut buffer = vec![0; length as usize];
    unsafe {
        GetPackagesByPackageFamily(
            family,
            &mut count,
            Some(names.as_mut_ptr()),
            &mut length,
            Some(PWSTR(buffer.as_mut_ptr())),
        )
        .ok()
        .ok()?;
    }
    names.into_iter().take(count as usize).find_map(|name| {
        let mut length = 0;
        let name = PCWSTR(name.0);
        if unsafe { GetPackagePathByFullName(name, &mut length, None) } != ERROR_INSUFFICIENT_BUFFER
        {
            return None;
        }
        let mut path = vec![0; length as usize];
        unsafe { GetPackagePathByFullName(name, &mut length, Some(PWSTR(path.as_mut_ptr()))) }
            .ok()
            .ok()?;
        String::from_utf16(&path[..length.saturating_sub(1) as usize])
            .ok()
            .map(PathBuf::from)
    })
}

#[tauri::command]
pub async fn reveal_application(app: AppHandle, target: String) -> Result<(), String> {
    spawn_blocking(move || {
        let (executable, shell_path) = app
            .state::<LauncherState>()
            .app_location(&target)
            .ok_or("应用列表已变化，请重新搜索。")?;
        let _apartment = Apartment::enter().map_err(|_| "无法初始化 Windows Shell。")?;
        let shell_path_wide = wide(OsStr::new(&shell_path));
        let path = executable.map(PathBuf::from).or_else(|| {
            let item: IShellItem =
                unsafe { SHCreateItemFromParsingName(PCWSTR(shell_path_wide.as_ptr()), None) }
                    .ok()?;
            unsafe { item.GetDisplayName(SIGDN_FILESYSPATH) }
                .ok()
                .map(shell_string)
                .map(PathBuf::from)
        });
        if let Some(path) = path.filter(|path| path.is_absolute()) {
            if open_shell_item(path.as_os_str(), path.parent().is_some()).is_ok() {
                return Ok(());
            }
        }
        if let Some(directory) = package_directory(&target) {
            return open_shell_item(directory.as_os_str(), false)
                .map_err(|_| "无法打开该应用的安装目录。".into());
        }
        Err("Windows 没有提供该应用的可访问目录。".into())
    })
    .await
    .map_err(|_| "无法打开应用所在目录。".to_owned())?
}

#[derive(Serialize)]
pub struct LocationMatch {
    name: String,
    path: String,
    directory: bool,
}

#[tauri::command]
pub async fn find_locations(text: String) -> Result<Vec<LocationMatch>, String> {
    spawn_blocking(move || {
        let _apartment = Apartment::enter().map_err(|_| "无法初始化 Windows Shell。")?;
        Ok(location::find(text.trim())
            .into_iter()
            .filter_map(|path| {
                Some(LocationMatch {
                    name: path
                        .file_name()
                        .unwrap_or(path.as_os_str())
                        .to_str()?
                        .to_owned(),
                    path: path.to_str()?.to_owned(),
                    directory: path.is_dir(),
                })
            })
            .collect())
    })
    .await
    .map_err(|_| "无法搜索文件位置。".to_owned())?
}

#[tauri::command]
pub async fn open_location(path: String, reveal: bool) -> Result<(), String> {
    spawn_blocking(move || {
        let _apartment = Apartment::enter().map_err(|_| "无法初始化 Windows Shell。")?;
        if path.is_empty() && !reveal {
            return open_shell_item(OsStr::new("shell:MyComputerFolder"), false)
                .map_err(|_| "无法打开资源管理器。".into());
        }
        let path = Path::new(&path);
        if !path.is_absolute() || !path.exists() {
            return Err("找不到该路径，或当前无法访问。".into());
        }
        open_shell_item(path.as_os_str(), reveal && path.parent().is_some())
            .map_err(|_| "资源管理器无法打开该位置。".into())
    })
    .await
    .map_err(|_| "无法打开文件所在位置。".to_owned())?
}
