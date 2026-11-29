use std::fs;
use std::path::{Path, PathBuf};
use std::sync::OnceLock;

use crate::models::ErrorView;

const SERVICE: &str = "BAIWU";

#[derive(Clone, Copy, Debug, PartialEq, Eq, serde::Serialize)]
#[serde(rename_all = "snake_case")]
pub enum StorageMode {
    SecretService,
    File,
}

static MODE: OnceLock<StorageMode> = OnceLock::new();

pub fn mode() -> StorageMode {
    *MODE.get_or_init(detect_mode)
}

fn detect_mode() -> StorageMode {
    if probe_keyring() {
        StorageMode::SecretService
    } else {
        StorageMode::File
    }
}

fn probe_keyring() -> bool {
    match keyring::Entry::new(SERVICE, "storage-probe") {
        Ok(entry) => match entry.get_password() {
            Ok(_) | Err(keyring::Error::NoEntry) => true,
            Err(_) => false,
        },
        Err(_) => false,
    }
}

fn entry(key: &str) -> Result<keyring::Entry, ErrorView> {
    keyring::Entry::new(SERVICE, key)
        .map_err(|err| ErrorView::new("credential_error", err.to_string()))
}

pub fn get(key: &str) -> Option<String> {
    match mode() {
        StorageMode::SecretService => entry(key).ok()?.get_password().ok(),
        StorageMode::File => read_file(key).ok(),
    }
}

pub fn set(key: &str, value: &str) -> Result<(), ErrorView> {
    match mode() {
        StorageMode::SecretService => entry(key)?
            .set_password(value)
            .map_err(|err| ErrorView::new("credential_error", err.to_string())),
        StorageMode::File => write_file(key, value),
    }
}

pub fn delete(key: &str) {
    match mode() {
        StorageMode::SecretService => {
            if let Ok(entry) = entry(key) {
                let _ = entry.delete_credential();
            }
        }
        StorageMode::File => {
            if let Some(path) = file_path(key) {
                let _ = fs::remove_file(path);
            }
        }
    }
}

pub fn clear_session() {
    delete("session");
    delete("username");
    delete("email");
}

fn credentials_dir() -> Option<PathBuf> {
    dirs::data_dir().map(|dir| dir.join("baiwu").join("credentials"))
}

fn file_path(key: &str) -> Option<PathBuf> {
    credentials_dir().map(|dir| dir.join(key))
}

fn read_file(key: &str) -> Result<String, ErrorView> {
    let path =
        file_path(key).ok_or_else(|| ErrorView::new("credential_error", "no data directory"))?;
    fs::read_to_string(path).map_err(|err| ErrorView::new("credential_error", err.to_string()))
}

fn write_file(key: &str, value: &str) -> Result<(), ErrorView> {
    let dir =
        credentials_dir().ok_or_else(|| ErrorView::new("credential_error", "no data directory"))?;
    write_file_at(&dir, key, value)
}

fn write_file_at(dir: &Path, key: &str, value: &str) -> Result<(), ErrorView> {
    fs::create_dir_all(dir).map_err(|err| ErrorView::new("credential_error", err.to_string()))?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        let _ = fs::set_permissions(dir, fs::Permissions::from_mode(0o700));
    }
    let path = dir.join(key);
    let tmp = dir.join(format!(".{key}.tmp"));
    fs::write(&tmp, value).map_err(|err| ErrorView::new("credential_error", err.to_string()))?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        fs::set_permissions(&tmp, fs::Permissions::from_mode(0o600))
            .map_err(|err| ErrorView::new("credential_error", err.to_string()))?;
    }
    fs::rename(&tmp, &path).map_err(|err| ErrorView::new("credential_error", err.to_string()))?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        fs::set_permissions(&path, fs::Permissions::from_mode(0o600))
            .map_err(|err| ErrorView::new("credential_error", err.to_string()))?;
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::os::unix::fs::PermissionsExt;

    #[test]
    fn file_storage_round_trip() {
        let dir = std::env::temp_dir().join(format!("baiwu-credentials-{}", std::process::id()));
        let _ = fs::remove_dir_all(&dir);
        write_file_at(&dir, "session", "token-value").expect("write session");
        assert_eq!(
            fs::read_to_string(dir.join("session")).unwrap(),
            "token-value"
        );
        let mode = fs::metadata(dir.join("session"))
            .unwrap()
            .permissions()
            .mode()
            & 0o777;
        assert_eq!(mode, 0o600);
        let dir_mode = fs::metadata(&dir).unwrap().permissions().mode() & 0o777;
        assert_eq!(dir_mode, 0o700);
        write_file_at(&dir, "session", "updated").expect("update session");
        assert_eq!(fs::read_to_string(dir.join("session")).unwrap(), "updated");
        let _ = fs::remove_dir_all(&dir);
    }
}
