use crate::models::ErrorView;

const SERVICE: &str = "BAIWU";

fn entry(key: &str) -> Result<keyring::Entry, ErrorView> {
    keyring::Entry::new(SERVICE, key)
        .map_err(|err| ErrorView::new("credential_error", err.to_string()))
}

pub fn get(key: &str) -> Option<String> {
    entry(key).ok()?.get_password().ok()
}

pub fn set(key: &str, value: &str) -> Result<(), ErrorView> {
    entry(key)?
        .set_password(value)
        .map_err(|err| ErrorView::new("credential_error", err.to_string()))
}

pub fn delete(key: &str) {
    if let Ok(entry) = entry(key) {
        let _ = entry.delete_credential();
    }
}

pub fn clear_session() {
    delete("session");
    delete("username");
    delete("email");
}

#[cfg(all(test, target_os = "windows"))]
mod tests {
    use super::*;

    #[test]
    fn credential_manager_round_trip() {
        let key = "credential-round-trip-test";
        delete(key);
        set(key, "baiwu-test-value").expect("write credential");
        assert_eq!(get(key).as_deref(), Some("baiwu-test-value"));
        delete(key);
        assert!(get(key).is_none());
    }
}
