use reqwest::{header, redirect, Client, Response, StatusCode};
use semver::Version;
use serde::{Deserialize, Serialize};
use std::{cmp::Ordering, future::Future, time::Duration};
use tauri::{async_runtime, ipc::Channel, AppHandle, Manager, State, WebviewWindow};
use tauri_plugin_updater::UpdaterExt;
use tokio::{sync::watch, time};

const REPOSITORY: &str = "gavin2014/mygui";
const INSTALLER: &str = "mygui-windows-x64-setup.exe";
const SIGNATURE: &str = "mygui-windows-x64-setup.exe.sig";
const MAX_INSTALLER_BYTES: usize = 256 * 1024 * 1024;
const MAX_SIGNATURE_BYTES: usize = 8 * 1024;
const MAX_RELEASE_BYTES: usize = 1024 * 1024;
const LATEST_RELEASE_PAGE: &str = "https://github.com/gavin2014/mygui/releases/latest";
const JSON_ACCEPT: &str = "application/vnd.github+json";
const CHECK_TIMEOUT: Duration = Duration::from_secs(15);
const AUTOMATIC_CHECK_INTERVAL: Duration = Duration::from_secs(2 * 60 * 60);
const CAN_INSTALL: bool = cfg!(all(target_os = "windows", target_arch = "x86_64"));

#[derive(Default)]
pub struct UpdateState {
    busy: async_runtime::Mutex<()>,
    automatic: watch::Sender<bool>,
}

impl UpdateState {
    pub fn set_automatic(&self, enabled: bool) {
        self.automatic.send_if_modified(|current| {
            let changed = *current != enabled;
            *current = enabled;
            changed
        });
    }
}

pub fn start_automatic_checks(app: &AppHandle, enabled: bool) {
    if !CAN_INSTALL {
        return;
    }
    let state = app.state::<UpdateState>();
    state.set_automatic(enabled);
    let automatic = state.automatic.subscribe();
    let app = app.clone();
    async_runtime::spawn(async move {
        schedule_automatic_checks(automatic, |automatic| check_automatically(&app, automatic))
            .await;
    });
}

async fn schedule_automatic_checks<F>(
    mut automatic: watch::Receiver<bool>,
    mut check: impl FnMut(watch::Receiver<bool>) -> F,
) where
    F: Future<Output = ()>,
{
    while automatic.wait_for(|enabled| *enabled).await.is_ok() {
        let next_check = time::Instant::now() + AUTOMATIC_CHECK_INTERVAL;
        check(automatic.clone()).await;
        tokio::select! {
            biased;
            change = automatic.changed() => {
                if change.is_err() {
                    break;
                }
            },
            _ = time::sleep_until(next_check) => {},
        }
    }
}

async fn check_automatically(app: &AppHandle, mut automatic: watch::Receiver<bool>) {
    let state = app.state::<UpdateState>();
    let prepare = async {
        let busy = state.busy.lock().await;
        (busy, download_latest_update(app).await)
    };
    let (_busy, result) = tokio::select! {
        biased;
        _ = automatic.changed() => return,
        result = prepare => result,
    };
    if let Ok(Some(downloaded)) = result {
        let _ = async_runtime::spawn_blocking(move || {
            // A settings change still cancels the update until installation starts.
            if *automatic.borrow() && automatic.has_changed().is_ok_and(|changed| !changed) {
                let _ = downloaded.install();
            }
        })
        .await;
    }
}

#[derive(Serialize)]
#[serde(tag = "status", rename_all = "camelCase")]
pub enum UpdateCheck {
    NoRelease,
    UpToDate,
    Available { version: String },
}

#[derive(Clone, Serialize)]
#[serde(tag = "stage", rename_all = "camelCase")]
pub enum UpdateProgress {
    Downloading { percent: u8 },
    Installing,
}

#[derive(Deserialize)]
struct Release {
    tag_name: String,
    draft: bool,
    prerelease: bool,
    assets: Vec<Asset>,
}

impl Release {
    fn newer_version(&self, current: &Version) -> Result<Option<Version>, String> {
        if self.draft || self.prerelease {
            return Ok(None);
        }
        let version = version_from_tag(&self.tag_name)?;
        Ok(
            (version.pre.is_empty() && version.cmp_precedence(current) == Ordering::Greater)
                .then_some(version),
        )
    }

    fn asset(&self, name: &str, max_size: usize) -> Result<&Asset, String> {
        self.assets
            .iter()
            .find(|asset| {
                asset.name == name && asset.size.is_none_or(|size| size > 0 && size <= max_size)
            })
            .ok_or_else(|| format!("GitHub Release 缺少有效的更新文件 {name}。"))
    }

    fn tag(&self) -> &str {
        &self.tag_name
    }
}

#[derive(Deserialize)]
struct Asset {
    name: String,
    size: Option<usize>,
}

fn asset_url(tag: &str, name: &str) -> String {
    format!("https://github.com/{REPOSITORY}/releases/download/{tag}/{name}")
}

fn api_url(path: &str) -> String {
    format!("https://api.github.com/repos/{REPOSITORY}{path}")
}

fn version_from_tag(tag: &str) -> Result<Version, String> {
    Version::parse(tag.strip_prefix('v').unwrap_or(tag))
        .map_err(|_| "GitHub Release 的标签不是有效版本号。".into())
}

fn ensure_main_window(window: &WebviewWindow) -> Result<(), String> {
    (window.label() == "main")
        .then_some(())
        .ok_or_else(|| "请从主面板设置访问更新。".into())
}

struct ReleaseSource(Client);

impl ReleaseSource {
    fn new() -> Result<Self, String> {
        let client = Client::builder()
            .user_agent(concat!("mygui/", env!("CARGO_PKG_VERSION")))
            .connect_timeout(Duration::from_secs(8))
            .read_timeout(Duration::from_secs(20))
            .redirect(redirect::Policy::custom(|attempt| {
                let url = attempt.url();
                if attempt.previous().len() <= 3
                    && url.scheme() == "https"
                    && url.port().is_none()
                    && matches!(
                        url.host_str(),
                        Some(
                            "github.com"
                                | "release-assets.githubusercontent.com"
                                | "objects.githubusercontent.com"
                        )
                    )
                    && attempt.previous().first().is_some_and(|origin| {
                        origin.host_str() == Some("github.com")
                            && origin
                                .path()
                                .starts_with(&format!("/{REPOSITORY}/releases/download/"))
                    })
                {
                    attempt.follow()
                } else {
                    attempt.stop()
                }
            }))
            .build()
            .map_err(|_| "无法初始化 GitHub 更新连接。")?;
        Ok(Self(client))
    }

    async fn get(&self, url: String, accept: &str, timeout: Duration) -> Result<Response, String> {
        self.0
            .get(url)
            .header(header::ACCEPT, accept)
            .timeout(timeout)
            .send()
            .await
            .map_err(network_error)
    }

    async fn latest_release_via_api(&self) -> Result<Option<Release>, String> {
        let response = self
            .get(api_url("/releases/latest"), JSON_ACCEPT, CHECK_TIMEOUT)
            .await?;
        if response.status() == StatusCode::NOT_FOUND {
            // Distinguish a repository with no stable release from an unavailable repository.
            let access = self
                .get(api_url("/releases?per_page=1"), JSON_ACCEPT, CHECK_TIMEOUT)
                .await?;
            require_success(access.status())?;
            return Ok(None);
        }
        require_success(response.status())?;
        let bytes = read_response(response, MAX_RELEASE_BYTES, |_| {}).await?;
        serde_json::from_slice(&bytes)
            .map(Some)
            .map_err(|_| "无法读取 GitHub Release 信息。".into())
    }

    async fn latest_release_via_page(&self) -> Result<Option<Release>, String> {
        let response = self
            .get(LATEST_RELEASE_PAGE.to_owned(), "text/html", CHECK_TIMEOUT)
            .await?;
        if response.status() == StatusCode::NOT_FOUND {
            return Ok(None);
        }
        let location = response
            .headers()
            .get(header::LOCATION)
            .and_then(|value| value.to_str().ok());
        if !response.status().is_redirection() {
            require_success(response.status())?;
        }
        let tag = location
            .unwrap_or_else(|| response.url().as_str())
            .split(['/', '?', '#'])
            .filter(|segment| !segment.is_empty() && *segment != "latest")
            .next_back()
            .ok_or("无法读取 GitHub Release 版本号。")?;
        let version = version_from_tag(tag)?;
        if !version.pre.is_empty() {
            return Err("GitHub 最新 Release 不是正式版本。".into());
        }
        Ok(Some(Release {
            tag_name: tag.to_owned(),
            draft: false,
            prerelease: false,
            assets: vec![
                Asset {
                    name: INSTALLER.to_owned(),
                    size: None,
                },
                Asset {
                    name: SIGNATURE.to_owned(),
                    size: None,
                },
            ],
        }))
    }

    async fn latest_release(&self) -> Result<Option<Release>, String> {
        match self.latest_release_via_page().await {
            Ok(release) => Ok(release),
            Err(page_error) => self.latest_release_via_api().await.map_err(|api_error| {
                let _ = (&page_error, &api_error);
                api_error
            }),
        }
    }

    async fn download(
        &self,
        tag: &str,
        asset: &Asset,
        max_size: usize,
        progress: impl FnMut(usize),
    ) -> Result<Vec<u8>, String> {
        let response = self
            .get(
                asset_url(tag, &asset.name),
                "application/octet-stream",
                Duration::from_secs(600),
            )
            .await?;
        require_success(response.status())?;
        let limit = asset.size.unwrap_or(max_size);
        let bytes = read_response(response, limit, progress).await?;
        if asset.size.is_some_and(|size| bytes.len() != size) {
            return Err("下载文件不完整，请重试。".into());
        }
        Ok(bytes)
    }
}

fn network_error(error: reqwest::Error) -> String {
    if error.is_timeout() {
        "连接 GitHub 超时，请稍后重试。".into()
    } else {
        "无法连接 GitHub，请检查网络后重试。".into()
    }
}

fn require_success(status: StatusCode) -> Result<(), String> {
    if status.is_success() {
        return Ok(());
    }
    Err(match status {
        StatusCode::UNAUTHORIZED | StatusCode::NOT_FOUND => {
            "找不到公开的 GitHub Release 或更新文件。".into()
        }
        StatusCode::FORBIDDEN | StatusCode::TOO_MANY_REQUESTS => {
            "GitHub 拒绝访问或请求已达频率上限，请稍后重试。".into()
        }
        _ => format!("GitHub 更新请求失败（HTTP {}）。", status.as_u16()),
    })
}

async fn read_response(
    mut response: Response,
    limit: usize,
    mut progress: impl FnMut(usize),
) -> Result<Vec<u8>, String> {
    if response
        .content_length()
        .is_some_and(|len| len > limit as u64)
    {
        return Err("GitHub 返回的更新文件超过大小限制。".into());
    }
    let mut bytes = Vec::with_capacity(response.content_length().unwrap_or_default() as usize);
    while let Some(chunk) = response.chunk().await.map_err(network_error)? {
        if chunk.len() > limit - bytes.len() {
            return Err("GitHub 返回的更新文件超过大小限制。".into());
        }
        bytes.extend_from_slice(&chunk);
        progress(bytes.len());
    }
    Ok(bytes)
}

#[tauri::command]
pub fn current_version(window: WebviewWindow, app: AppHandle) -> Result<String, String> {
    ensure_main_window(&window)?;
    Ok(app.package_info().version.to_string())
}

#[tauri::command]
pub async fn check_for_update(
    window: WebviewWindow,
    app: AppHandle,
    state: State<'_, UpdateState>,
) -> Result<UpdateCheck, String> {
    ensure_main_window(&window)?;
    let _busy = state
        .busy
        .try_lock()
        .map_err(|_| "更新正在进行，请稍后重试。")?;
    let source = ReleaseSource::new()?;
    let Some(release) = source.latest_release().await? else {
        return Ok(UpdateCheck::NoRelease);
    };
    let Some(version) = release.newer_version(&app.package_info().version)? else {
        return Ok(UpdateCheck::UpToDate);
    };
    release.asset(INSTALLER, MAX_INSTALLER_BYTES)?;
    release.asset(SIGNATURE, MAX_SIGNATURE_BYTES)?;
    Ok(UpdateCheck::Available {
        version: version.to_string(),
    })
}

#[tauri::command]
pub async fn install_update(
    window: WebviewWindow,
    app: AppHandle,
    state: State<'_, UpdateState>,
    version: String,
    progress: Channel<UpdateProgress>,
) -> Result<(), String> {
    ensure_main_window(&window)?;
    let _busy = state
        .busy
        .try_lock()
        .map_err(|_| "更新正在进行，请稍后重试。")?;
    if !CAN_INSTALL {
        return Err("应用内更新仅支持 Windows x64。".into());
    }
    let source = ReleaseSource::new()?;
    let changed = || "GitHub 上的最新版本已变更，请重新检查更新。".to_owned();
    let release = source.latest_release().await?.ok_or_else(changed)?;
    let next = release
        .newer_version(&app.package_info().version)?
        .ok_or_else(changed)?;
    if next.to_string() != version {
        return Err(changed());
    }
    let downloaded = download_update(&app, &source, &release, &next, |event| {
        let _ = progress.send(event);
    })
    .await?;
    let _ = progress.send(UpdateProgress::Installing);
    async_runtime::spawn_blocking(move || downloaded.install())
        .await
        .map_err(|_| "安装更新时发生错误。")?
}

struct DownloadedUpdate {
    update: tauri_plugin_updater::Update,
    bytes: Vec<u8>,
}

impl DownloadedUpdate {
    fn install(self) -> Result<(), String> {
        self.update
            .install(self.bytes)
            .map_err(|error| format!("无法安装更新：{error}"))
    }
}

async fn download_latest_update(app: &AppHandle) -> Result<Option<DownloadedUpdate>, String> {
    let source = ReleaseSource::new()?;
    let Some(release) = source.latest_release().await? else {
        return Ok(None);
    };
    let Some(version) = release.newer_version(&app.package_info().version)? else {
        return Ok(None);
    };
    download_update(app, &source, &release, &version, |_| {})
        .await
        .map(Some)
}

async fn download_update(
    app: &AppHandle,
    source: &ReleaseSource,
    release: &Release,
    version: &Version,
    mut progress: impl FnMut(UpdateProgress),
) -> Result<DownloadedUpdate, String> {
    let installer = release.asset(INSTALLER, MAX_INSTALLER_BYTES)?;
    let signature = source
        .download(
            &release.tag_name,
            release.asset(SIGNATURE, MAX_SIGNATURE_BYTES)?,
            MAX_SIGNATURE_BYTES,
            |_| {},
        )
        .await?;
    let signature = std::str::from_utf8(&signature).map_err(|_| "更新签名格式无效。")?;
    let update = signed_update(
        app,
        &version.to_string(),
        &asset_url(release.tag(), &installer.name),
        signature,
    )?;

    let mut last_percent = 0;
    progress(UpdateProgress::Downloading { percent: 0 });
    let bytes = source
        .download(&release.tag_name, installer, MAX_INSTALLER_BYTES, |bytes| {
            let total = installer.size.unwrap_or(MAX_INSTALLER_BYTES);
            let percent = (bytes * 100 / total) as u8;
            if percent != last_percent {
                last_percent = percent;
                progress(UpdateProgress::Downloading { percent });
            }
        })
        .await?;
    Ok(DownloadedUpdate { update, bytes })
}

fn signed_update<R: tauri::Runtime>(
    app: &AppHandle<R>,
    version: &str,
    installer_url: &str,
    signature: &str,
) -> Result<tauri_plugin_updater::Update, String> {
    app.updater_builder()
        .endpoints(vec![api_url("/releases/latest")
            .parse()
            .expect("GitHub API URL")])
        .and_then(|builder| builder.build())
        .and_then(|updater| {
            updater.restore_update(serde_json::json!({
                "version": version,
                "url": installer_url,
                "signature": signature.trim(),
            }))
        })
        .map_err(|_| "无法初始化安装程序，请重新检查更新。")?
        .ok_or_else(|| "更新版本已变更，请重新检查更新。".into())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test(start_paused = true)]
    async fn automatic_checks_run_on_enable_and_repeat_every_two_hours() {
        let state = UpdateState::default();
        let (checked, mut checks) = tokio::sync::mpsc::unbounded_channel();
        let scheduler = tokio::spawn(schedule_automatic_checks(
            state.automatic.subscribe(),
            move |_| {
                checked.send(time::Instant::now()).unwrap();
                std::future::ready(())
            },
        ));
        time::advance(AUTOMATIC_CHECK_INTERVAL).await;
        assert!(checks.try_recv().is_err());

        let enabled_at = time::Instant::now();
        state.set_automatic(true);
        assert_eq!(checks.recv().await.unwrap(), enabled_at);

        time::advance(AUTOMATIC_CHECK_INTERVAL / 2).await;
        state.set_automatic(true);
        tokio::task::yield_now().await;
        assert!(checks.try_recv().is_err());
        assert_eq!(
            checks.recv().await.unwrap() - enabled_at,
            AUTOMATIC_CHECK_INTERVAL
        );

        state.set_automatic(false);
        time::advance(AUTOMATIC_CHECK_INTERVAL * 2).await;
        assert!(checks.try_recv().is_err());

        let enabled_at = time::Instant::now();
        state.set_automatic(true);
        assert_eq!(checks.recv().await.unwrap(), enabled_at);
        drop(state);
        scheduler.await.unwrap();
    }

    #[test]
    fn only_offers_newer_stable_releases() {
        let current = Version::new(0, 2, 9);
        let mut release = Release {
            tag_name: "v0.2.10".into(),
            draft: false,
            prerelease: false,
            assets: vec![],
        };
        assert_eq!(
            release.newer_version(&current).unwrap(),
            Some(Version::new(0, 2, 10))
        );
        release.prerelease = true;
        assert_eq!(release.newer_version(&current).unwrap(), None);
        release.prerelease = false;
        release.draft = true;
        assert_eq!(release.newer_version(&current).unwrap(), None);
        release.draft = false;
        for tag in ["v0.2.8", "v0.2.9+build.1", "v0.2.10-beta.1"] {
            release.tag_name = tag.into();
            assert_eq!(release.newer_version(&current).unwrap(), None);
        }
    }

    #[test]
    fn selects_only_named_assets_within_size_limit() {
        let mut release = Release {
            tag_name: "v0.2.10".into(),
            draft: false,
            prerelease: false,
            assets: vec![Asset {
                name: INSTALLER.into(),
                size: Some(100),
            }],
        };
        let installer = release.asset(INSTALLER, MAX_INSTALLER_BYTES).unwrap();
        assert_eq!(
            asset_url(&release.tag_name, &installer.name),
            format!("https://github.com/{REPOSITORY}/releases/download/v0.2.10/{INSTALLER}")
        );
        assert!(release.asset(SIGNATURE, MAX_SIGNATURE_BYTES).is_err());
        release.assets[0].size = Some(MAX_INSTALLER_BYTES + 1);
        assert!(release.asset(INSTALLER, MAX_INSTALLER_BYTES).is_err());
    }

    #[test]
    fn accepts_size_unknown_assets_from_the_release_page() {
        let release = Release {
            tag_name: "v0.2.10".into(),
            draft: false,
            prerelease: false,
            assets: vec![
                Asset {
                    name: INSTALLER.into(),
                    size: None,
                },
                Asset {
                    name: SIGNATURE.into(),
                    size: None,
                },
            ],
        };
        assert!(release.asset(INSTALLER, MAX_INSTALLER_BYTES).is_ok());
        assert!(release.asset(SIGNATURE, MAX_SIGNATURE_BYTES).is_ok());
    }
}
