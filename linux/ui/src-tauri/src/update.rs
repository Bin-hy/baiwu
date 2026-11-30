use std::path::{Path, PathBuf};
use std::sync::Mutex;
use std::sync::atomic::{AtomicBool, Ordering};
use std::time::Duration;

use reqwest::Client;
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};
use tauri::{AppHandle, Manager};

use crate::models::ErrorView;
use crate::settings;

const CHECK_INTERVAL_SECS: u64 = 24 * 60 * 60;

#[derive(Debug, Default, Deserialize)]
struct ClientConfig {
    #[serde(default)]
    update_feed: Option<String>,
    #[serde(default)]
    update_assets: Option<std::collections::HashMap<String, String>>,
}

#[derive(Debug, Deserialize)]
struct GitHubRelease {
    tag_name: String,
    html_url: String,
    body: Option<String>,
    #[serde(default)]
    assets: Vec<GitHubAsset>,
}

#[derive(Debug, Deserialize)]
struct GitHubAsset {
    name: String,
    browser_download_url: String,
}

#[derive(Debug, Clone, Serialize)]
pub struct UpdateView {
    pub current_version: String,
    pub latest_version: String,
    pub notes: Option<String>,
    pub release_url: Option<String>,
}

#[derive(Debug, Clone)]
struct UpdateInfo {
    view: UpdateView,
    asset_name: String,
    download_url: String,
    checksum_url: String,
}

#[derive(Debug, Default, Serialize, Deserialize)]
struct PersistedState {
    #[serde(default)]
    last_checked: u64,
    #[serde(default)]
    skipped_version: Option<String>,
}

#[derive(Default)]
pub struct UpdateRuntime {
    latest: Mutex<Option<UpdateInfo>>,
    checking: AtomicBool,
    downloading: AtomicBool,
}

fn now() -> u64 {
    chrono::Utc::now().timestamp().max(0) as u64
}

fn state_path() -> PathBuf {
    dirs::config_dir()
        .unwrap_or_else(|| PathBuf::from("."))
        .join("BAIWU")
        .join("update.json")
}

fn load_state() -> PersistedState {
    std::fs::read(state_path())
        .ok()
        .and_then(|raw| serde_json::from_slice(&raw).ok())
        .unwrap_or_default()
}

fn save_state(state: &PersistedState) -> Result<(), ErrorView> {
    let path = state_path();
    if let Some(parent) = path.parent() {
        std::fs::create_dir_all(parent).map_err(|err| ErrorView::io(err.to_string()))?;
    }
    let raw = serde_json::to_vec_pretty(state).map_err(|err| ErrorView::io(err.to_string()))?;
    std::fs::write(path, raw).map_err(|err| ErrorView::io(err.to_string()))
}

fn latest(runtime: &UpdateRuntime) -> Option<UpdateInfo> {
    runtime
        .latest
        .lock()
        .unwrap_or_else(|err| err.into_inner())
        .clone()
}

fn set_latest(runtime: &UpdateRuntime, value: Option<UpdateInfo>) {
    *runtime.latest.lock().unwrap_or_else(|err| err.into_inner()) = value;
}

fn build_feed() -> Option<String> {
    option_env!("BINERP_UPDATE_FEED")
        .map(str::trim)
        .filter(|value| !value.is_empty())
        .map(str::to_string)
}

fn platform_asset_key() -> &'static str {
    if cfg!(target_arch = "aarch64") {
        "linux-arm64"
    } else {
        "linux-x64"
    }
}

fn default_asset_name(key: &str) -> &'static str {
    match key {
        "linux-arm64" => "BAIWU-Linux-arm64.deb",
        _ => "BAIWU-Linux-x64.deb",
    }
}

fn is_newer(candidate: &str, current: &str) -> bool {
    let left = numeric_parts(candidate);
    let right = numeric_parts(current);
    let count = left.len().max(right.len());
    for index in 0..count {
        let a = left.get(index).copied().unwrap_or(0);
        let b = right.get(index).copied().unwrap_or(0);
        if a != b {
            return a > b;
        }
    }
    false
}

fn numeric_parts(value: &str) -> Vec<u64> {
    value
        .trim_start_matches(['v', 'V'])
        .split('.')
        .map(|part| {
            part.chars()
                .take_while(|ch| ch.is_ascii_digit())
                .collect::<String>()
                .parse()
                .unwrap_or(0)
        })
        .collect()
}

fn parse_checksum(raw: &str) -> Option<String> {
    let token = raw.split_whitespace().next()?;
    if token.len() == 64 && token.chars().all(|ch| ch.is_ascii_hexdigit()) {
        Some(token.to_ascii_lowercase())
    } else {
        None
    }
}

fn sha256_hex(bytes: &[u8]) -> String {
    hex::encode(Sha256::digest(bytes))
}

fn http_client(timeout_secs: u64) -> Result<Client, ErrorView> {
    Client::builder()
        .timeout(Duration::from_secs(timeout_secs))
        .user_agent("BAIWU-Client")
        .build()
        .map_err(|err| ErrorView::io(err.to_string()))
}

async fn fetch_config(base_url: &str) -> Result<ClientConfig, ErrorView> {
    let url = format!("{}/api/client/config", base_url.trim_end_matches('/'));
    let response = http_client(10)?
        .get(url)
        .header("Accept", "application/json")
        .send()
        .await
        .map_err(|err| ErrorView::new("update_unavailable", err.to_string()))?;
    if !response.status().is_success() {
        return Err(ErrorView::new(
            "update_unavailable",
            format!("客户端配置 HTTP {}", response.status().as_u16()),
        ));
    }
    response
        .json()
        .await
        .map_err(|err| ErrorView::new("update_unavailable", err.to_string()))
}

async fn fetch_release(feed: &str) -> Result<GitHubRelease, ErrorView> {
    let response = http_client(15)?
        .get(feed)
        .header("Accept", "application/vnd.github+json")
        .send()
        .await
        .map_err(|err| ErrorView::new("update_unavailable", err.to_string()))?;
    if !response.status().is_success() {
        return Err(ErrorView::new(
            "update_unavailable",
            format!("更新源 HTTP {}", response.status().as_u16()),
        ));
    }
    response
        .json()
        .await
        .map_err(|err| ErrorView::new("update_unavailable", err.to_string()))
}

fn asset_for(config: Option<&ClientConfig>, key: &str) -> String {
    config
        .and_then(|value| value.update_assets.as_ref())
        .and_then(|assets| assets.get(key))
        .map(|value| value.trim())
        .filter(|value| !value.is_empty())
        .map(str::to_string)
        .unwrap_or_else(|| default_asset_name(key).to_string())
}

async fn refresh(
    runtime: &UpdateRuntime,
    force: bool,
    current: &str,
) -> Result<Option<UpdateView>, ErrorView> {
    let key = platform_asset_key();
    let config = fetch_config(&settings::backend()).await.ok();
    let feed = config
        .as_ref()
        .and_then(|value| value.update_feed.as_ref())
        .map(|value| value.trim())
        .filter(|value| !value.is_empty())
        .map(str::to_string)
        .or_else(build_feed);
    let Some(feed) = feed else {
        if force {
            return Err(ErrorView::new("update_unavailable", "未配置更新源"));
        }
        return Ok(None);
    };
    let release = match fetch_release(&feed).await {
        Ok(value) => value,
        Err(err) if force => return Err(err),
        Err(_) => return Ok(None),
    };
    let asset_name = asset_for(config.as_ref(), key);
    let Some(asset) = release.assets.iter().find(|item| item.name == asset_name) else {
        if force {
            return Err(ErrorView::new("update_unavailable", "当前平台暂无更新包"));
        }
        return Ok(None);
    };
    let checksum_name = format!("{asset_name}.sha256");
    let Some(checksum) = release
        .assets
        .iter()
        .find(|item| item.name == checksum_name)
    else {
        if force {
            return Err(ErrorView::new("update_unavailable", "更新源未提供校验值"));
        }
        return Ok(None);
    };
    let current = current.trim_start_matches(['v', 'V']);
    let version = release.tag_name.trim_start_matches(['v', 'V']).to_string();
    if !is_newer(&version, current) {
        set_latest(runtime, None);
        return Ok(None);
    }
    if load_state().skipped_version.as_deref() == Some(version.as_str()) {
        set_latest(runtime, None);
        return Ok(None);
    }
    let info = UpdateInfo {
        view: UpdateView {
            current_version: current.to_string(),
            latest_version: version,
            notes: release
                .body
                .map(|value| value.trim().to_string())
                .filter(|value| !value.is_empty()),
            release_url: Some(release.html_url),
        },
        asset_name,
        download_url: asset.browser_download_url.clone(),
        checksum_url: checksum.browser_download_url.clone(),
    };
    let view = info.view.clone();
    set_latest(runtime, Some(info));
    Ok(Some(view))
}

#[tauri::command]
pub fn app_version(app: AppHandle) -> String {
    app.package_info().version.to_string()
}

#[tauri::command]
pub async fn check_update(app: AppHandle, force: bool) -> Result<Option<UpdateView>, ErrorView> {
    let runtime = app.state::<UpdateRuntime>();
    if !force {
        let state = load_state();
        if now().saturating_sub(state.last_checked) < CHECK_INTERVAL_SECS {
            return Ok(latest(&runtime).map(|value| value.view));
        }
    }
    if runtime.checking.swap(true, Ordering::SeqCst) {
        return Ok(None);
    }
    let mut state = load_state();
    state.last_checked = now();
    let _ = save_state(&state);
    let current = app.package_info().version.to_string();
    let result = refresh(&runtime, force, &current).await;
    runtime.checking.store(false, Ordering::SeqCst);
    result
}

#[tauri::command]
pub fn skip_update(app: AppHandle, version: String) -> Result<(), ErrorView> {
    let runtime = app.state::<UpdateRuntime>();
    let mut state = load_state();
    state.skipped_version = Some(version);
    save_state(&state)?;
    set_latest(&runtime, None);
    Ok(())
}

fn download_dir() -> PathBuf {
    dirs::download_dir().unwrap_or_else(std::env::temp_dir)
}

async fn download_impl(runtime: &UpdateRuntime) -> Result<String, ErrorView> {
    let Some(info) = latest(runtime) else {
        return Err(ErrorView::new("update_unavailable", "没有可下载的更新"));
    };
    let client = http_client(300)?;
    let checksum_response = client
        .get(&info.checksum_url)
        .send()
        .await
        .map_err(|err| ErrorView::new("download_failed", err.to_string()))?;
    if !checksum_response.status().is_success() {
        return Err(ErrorView::new(
            "download_failed",
            format!(
                "下载校验值失败 HTTP {}",
                checksum_response.status().as_u16()
            ),
        ));
    }
    let checksum_text = checksum_response
        .text()
        .await
        .map_err(|err| ErrorView::new("download_failed", err.to_string()))?;
    let expected = parse_checksum(&checksum_text)
        .ok_or_else(|| ErrorView::new("download_failed", "更新校验值格式无效"))?;

    let response = client
        .get(&info.download_url)
        .send()
        .await
        .map_err(|err| ErrorView::new("download_failed", err.to_string()))?;
    if !response.status().is_success() {
        return Err(ErrorView::new(
            "download_failed",
            format!("下载更新失败 HTTP {}", response.status().as_u16()),
        ));
    }
    let bytes = response
        .bytes()
        .await
        .map_err(|err| ErrorView::new("download_failed", err.to_string()))?;
    if sha256_hex(&bytes) != expected {
        return Err(ErrorView::new(
            "checksum_mismatch",
            "更新包 SHA-256 校验失败，已取消安装",
        ));
    }
    let dir = download_dir();
    std::fs::create_dir_all(&dir).map_err(|err| ErrorView::io(err.to_string()))?;
    let mut path = dir.join(&info.asset_name);
    if path.exists() {
        let stem = path
            .file_stem()
            .and_then(|value| value.to_str())
            .unwrap_or("BAIWU");
        let ext = path
            .extension()
            .and_then(|value| value.to_str())
            .map(|value| format!(".{value}"))
            .unwrap_or_default();
        path = dir.join(format!("{stem}-{}{ext}", now()));
    }
    std::fs::write(&path, &bytes).map_err(|err| ErrorView::io(err.to_string()))?;
    Ok(path.to_string_lossy().to_string())
}

#[tauri::command]
pub async fn download_update(app: AppHandle) -> Result<String, ErrorView> {
    let runtime = app.state::<UpdateRuntime>();
    if runtime.downloading.swap(true, Ordering::SeqCst) {
        return Err(ErrorView::new("download_in_progress", "更新正在下载"));
    }
    let result = download_impl(&runtime).await;
    runtime.downloading.store(false, Ordering::SeqCst);
    result
}

fn installable_path(raw: &str) -> Result<PathBuf, ErrorView> {
    let path = Path::new(raw)
        .canonicalize()
        .map_err(|err| ErrorView::io(err.to_string()))?;
    let downloads = download_dir()
        .canonicalize()
        .unwrap_or_else(|_| download_dir());
    if !path.starts_with(&downloads) {
        return Err(ErrorView::new("invalid_installer", "安装包不在下载目录"));
    }
    if path
        .extension()
        .and_then(|value| value.to_str())
        .map(|value| value.eq_ignore_ascii_case("deb"))
        != Some(true)
    {
        return Err(ErrorView::new("invalid_installer", "安装包类型不正确"));
    }
    Ok(path)
}

#[tauri::command]
pub fn install_update(_app: AppHandle, path: String) -> Result<(), ErrorView> {
    let path = installable_path(&path)?;
    if std::process::Command::new("xdg-open")
        .arg(&path)
        .spawn()
        .is_err()
    {
        let _ = std::process::Command::new("xdg-open")
            .arg(download_dir())
            .spawn();
        return Err(ErrorView::new(
            "installer_unavailable",
            "无法启动软件中心，安装包已保存到下载目录",
        ));
    }
    Ok(())
}

#[tauri::command]
pub fn installed_update_version(app: AppHandle) -> Option<String> {
    let output = std::process::Command::new("dpkg-query")
        .args(["-W", "-f=${Version}", "baiwu"])
        .output()
        .ok()?;
    if !output.status.success() {
        return None;
    }
    let installed = String::from_utf8(output.stdout).ok()?.trim().to_string();
    if installed.is_empty() {
        return None;
    }
    let current = app.package_info().version.to_string();
    if is_newer(&installed, &current) {
        Some(installed)
    } else {
        None
    }
}

#[tauri::command]
pub fn restart_app(app: AppHandle) {
    app.restart();
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn compares_versions() {
        assert!(is_newer("0.6.0", "0.5.9"));
        assert!(is_newer("1.0", "0.9.9"));
        assert!(!is_newer("0.5.0", "0.5.0"));
        assert!(!is_newer("0.5.0", "0.5.1"));
        assert!(is_newer("v0.6.0", "0.5.0"));
    }

    #[test]
    fn parses_checksums() {
        let hash = "a".repeat(64);
        assert_eq!(
            parse_checksum(&format!("{hash}  BAIWU-Windows-x64.msi")),
            Some(hash.clone())
        );
        assert_eq!(parse_checksum("not-a-hash file"), None);
    }

    #[test]
    fn selects_platform_asset() {
        assert!(platform_asset_key().starts_with("linux-"));
        assert!(default_asset_name(platform_asset_key()).ends_with(".deb"));
    }
}
