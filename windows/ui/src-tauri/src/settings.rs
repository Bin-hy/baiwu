use std::fs;
use std::path::PathBuf;

#[derive(Debug, Default, serde::Serialize, serde::Deserialize)]
struct Settings {
    backend_url: Option<String>,
}

pub fn default_backend() -> String {
    option_env!("BINERP_BASE_URL")
        .unwrap_or("https://baiwu.gataccay.com")
        .trim()
        .trim_end_matches('/')
        .to_string()
}

fn settings_path() -> PathBuf {
    dirs::config_dir()
        .unwrap_or_else(|| PathBuf::from("."))
        .join("BAIWU")
        .join("settings.json")
}

fn read() -> Settings {
    let path = settings_path();
    let Ok(raw) = fs::read(path) else {
        return Settings::default();
    };
    serde_json::from_slice(&raw).unwrap_or_default()
}

pub fn backend() -> String {
    read()
        .backend_url
        .filter(|value| valid_backend(value))
        .unwrap_or_else(default_backend)
}

pub fn valid_backend(value: &str) -> bool {
    let trimmed = value.trim().trim_end_matches('/');
    if let Ok(url) = url::Url::parse(trimmed) {
        match url.scheme() {
            "https" => url.host_str().is_some(),
            "http" => matches!(url.host_str(), Some("127.0.0.1" | "localhost" | "::1")),
            _ => false,
        }
    } else {
        false
    }
}

pub fn normalize_backend(value: &str) -> Result<String, crate::models::ErrorView> {
    let trimmed = value.trim().trim_end_matches('/');
    if !valid_backend(trimmed) {
        return Err(crate::models::ErrorView::new(
            "invalid_backend",
            "请输入有效的 https 服务地址（本地调试可使用 http://127.0.0.1）",
        ));
    }
    Ok(trimmed.to_string())
}

pub fn set_backend(value: &str) -> Result<String, crate::models::ErrorView> {
    let normalized = normalize_backend(value)?;
    let current = backend();
    if normalized == current {
        return Ok(current);
    }
    let path = settings_path();
    if let Some(parent) = path.parent() {
        fs::create_dir_all(parent).map_err(|err| crate::models::ErrorView::io(err.to_string()))?;
    }
    let settings = Settings {
        backend_url: if normalized == default_backend() {
            None
        } else {
            Some(normalized.clone())
        },
    };
    let raw = serde_json::to_vec_pretty(&settings)
        .map_err(|err| crate::models::ErrorView::io(err.to_string()))?;
    fs::write(path, raw).map_err(|err| crate::models::ErrorView::io(err.to_string()))?;
    Ok(normalized)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn accepts_https_and_loopback_http() {
        assert!(valid_backend("https://baiwu.gataccay.com"));
        assert!(valid_backend("http://127.0.0.1:8080"));
        assert!(valid_backend("http://localhost:8080"));
        assert!(!valid_backend("http://10.0.0.1:8080"));
        assert!(!valid_backend("ftp://example.com"));
    }

    #[test]
    fn normalizes_trailing_slash() {
        assert_eq!(
            normalize_backend("https://baiwu.gataccay.com/").unwrap(),
            "https://baiwu.gataccay.com"
        );
    }
}
