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
use tauri::{async_runtime::spawn_blocking, AppHandle, Manager};
use windows::{
    core::{w, PCWSTR, PWSTR},
    Win32::{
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
    refresh: AtomicBool,
    history: Mutex<HashMap<String, u64>>,
    history_path: Option<PathBuf>,
}

pub(crate) fn refresh_on_show(app: &AppHandle) {
    if let Some(state) = app.try_state::<LauncherState>() {
        state.refresh.store(true, Ordering::Relaxed);
    }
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
                let identity = target.to_lowercase();
                applications.push(Application::new(&name, target, None, identity));
            }
        }
        Ok(applications)
    }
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
        let Ok(mut cache) = self.applications.lock() else {
            return Vec::new();
        };
        let refresh = self.refresh.swap(false, Ordering::Relaxed);
        if refresh
            || cache
                .as_ref()
                .is_none_or(|(time, _)| time.elapsed() > Duration::from_secs(10))
        {
            let mut apps = read_applications().unwrap_or_default();
            let mut by_label: HashMap<_, _> = apps
                .iter()
                .enumerate()
                .map(|(i, app)| (app.name.to_lowercase(), i))
                .collect();
            for shortcut in catalog::shortcut_apps() {
                let name = shortcut.name.to_lowercase();
                if let Some(&index) = by_label.get(&name) {
                    let app = &mut apps[index];
                    if app.executable.is_none() && shortcut.executable.is_some() {
                        *app = Application::new(
                            &app.name,
                            app.target.clone(),
                            shortcut.executable.clone(),
                            shortcut.identity.clone(),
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
            let running = catalog::running_apps();
            let known: HashSet<_> = apps.iter().map(|app| app.identity.clone()).collect();
            apps.extend(
                running
                    .into_iter()
                    .filter(|app| !known.contains(&app.identity)),
            );
            *cache = Some((Instant::now(), apps));
        }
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
    spawn_blocking(move || {
        let query = text.trim();
        if query.is_empty()
            || query.len() > 256
            || query
                .chars()
                .any(|ch| ch.is_control() || "<>:\"\\|?*/".contains(ch))
        {
            return Vec::new();
        }
        app.state::<LauncherState>().find_apps(query)
    })
    .await
    .map_err(|_| "无法查找应用。".into())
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

fn reveal_path(path: &Path) -> Result<(), String> {
    let metadata = path
        .metadata()
        .map_err(|_| "找不到该路径，或当前无法访问。")?;
    open_shell_item(path.as_os_str(), !metadata.is_dir())
        .map_err(|_| "资源管理器无法打开该位置。".into())
}

fn search_in_explorer(parts: &[&str], scope: Option<&Path>) -> Result<(), String> {
    let Some((name, folders)) = parts.split_last() else {
        return Err("请输入文件名或路径。".into());
    };
    let mut query = format!("System.FileName:~=\"{name}\"");
    for folder in folders {
        query.push_str(&format!(" AND System.ItemFolderPathDisplay:~=\"{folder}\""));
    }
    let mut url = reqwest::Url::parse("search-ms:").expect("valid Windows Search protocol");
    {
        let mut params = url.query_pairs_mut();
        params.append_pair("query", &query);
        if let Some(scope) = scope {
            params.append_pair("crumb", &format!("location:{}", scope.display()));
        }
    }
    let encoded = url.query().unwrap_or_default().replace('+', "%20");
    let target = format!("search-ms:{encoded}");
    let target = wide(OsStr::new(&target));
    let result = unsafe {
        ShellExecuteW(
            None,
            w!("open"),
            PCWSTR(target.as_ptr()),
            None,
            None,
            SW_SHOWNORMAL,
        )
    };
    if result.0 as isize <= 32 {
        return Err("资源管理器无法启动文件搜索。".into());
    }
    Ok(())
}

#[tauri::command]
pub async fn reveal_location(text: String) -> Result<(), String> {
    spawn_blocking(move || {
        let text = text.trim();
        let text = text
            .strip_prefix('"')
            .and_then(|text| text.strip_suffix('"'))
            .unwrap_or(text);
        let _apartment = Apartment::enter().map_err(|_| "无法初始化 Windows Shell。")?;
        if text.is_empty() {
            return open_shell_item(OsStr::new("shell:MyComputerFolder"), false)
                .map_err(|_| "无法打开资源管理器。".into());
        }
        location::reveal(text)
    })
    .await
    .map_err(|_| "无法打开文件所在位置。".to_owned())?
}
