use serde::Serialize;
use std::{
    collections::HashMap,
    ffi::OsStr,
    os::windows::ffi::OsStrExt,
    path::Path,
    sync::Mutex,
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
}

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
                applications.push(Application {
                    names: matching::ApplicationNames::new(&name, &target),
                    name,
                    target,
                });
            }
        }
        Ok(applications)
    }
}

impl LauncherState {
    fn has_app(&self, target: &str) -> bool {
        self.applications.lock().is_ok_and(|cache| {
            cache
                .as_ref()
                .is_some_and(|(_, apps)| apps.iter().any(|entry| entry.target == target))
        })
    }

    fn app_icon(&self, target: &str) -> Option<String> {
        if let Some(cached) = self.icons.lock().ok()?.get(target) {
            return cached.clone();
        }
        if !self.has_app(target) {
            return None;
        }
        let icon = icons::read(target);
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
        if cache
            .as_ref()
            .is_none_or(|(time, _)| time.elapsed() > Duration::from_secs(120))
        {
            if let Ok(entries) = read_applications() {
                *cache = Some((Instant::now(), entries));
            }
        }
        let Some((_, apps)) = cache.as_ref() else {
            return Vec::new();
        };
        let query = matching::AppQuery::new(query);
        let mut matching: Vec<_> = apps
            .iter()
            .filter_map(|entry| entry.names.rank(&query).map(|rank| (rank, entry)))
            .collect();
        matching.sort_unstable_by_key(|(rank, entry)| {
            (*rank, entry.name.len(), &entry.name, &entry.target)
        });
        matching.dedup_by(|(_, left), (_, right)| left.target == right.target);
        matching
            .into_iter()
            .take(6)
            .map(|(rank, entry)| AppMatch {
                name: entry.name.clone(),
                target: entry.target.clone(),
                exact: rank <= 1,
            })
            .collect()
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
        if !app.state::<LauncherState>().has_app(&target) {
            return Err("应用列表已变化，请重新搜索。".into());
        }
        let _apartment = Apartment::enter().map_err(|_| "无法初始化 Windows Shell。")?;
        let path = format!("shell:AppsFolder\\{target}");
        open_shell_item(OsStr::new(&path), false).map_err(|_| "无法打开该应用。".into())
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
