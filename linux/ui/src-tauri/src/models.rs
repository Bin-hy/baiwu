use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct SessionView {
    pub username: String,
    pub email: String,
    pub backend: String,
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ServiceView {
    pub running: bool,
    pub ready: bool,
    pub pid: Option<u32>,
    pub version: Option<String>,
    pub error: Option<String>,
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct StatusView {
    pub device_id: String,
    pub status: String,
    pub network_id: Option<String>,
    pub ipv4: Option<String>,
    pub credential_expires_at: Option<i64>,
    pub last_seen_at: Option<i64>,
    pub service: ServiceView,
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct BootstrapView {
    pub backend: String,
    pub session: Option<SessionView>,
    pub status: Option<StatusView>,
    pub service: ServiceView,
}

#[derive(Debug, Clone, Serialize)]
pub struct ErrorView {
    pub code: String,
    pub message: String,
}

impl ErrorView {
    pub fn new(code: &str, message: impl Into<String>) -> Self {
        Self {
            code: code.to_string(),
            message: message.into(),
        }
    }

    pub fn io(message: impl Into<String>) -> Self {
        Self::new("io_error", message)
    }
}

#[derive(Debug, Deserialize)]
pub struct AuthStart {
    pub authorize_url: String,
    pub state: String,
}

#[derive(Debug, Deserialize)]
pub struct AuthSession {
    pub token: String,
    pub user: AuthUser,
}

#[derive(Debug, Deserialize)]
pub struct AuthUser {
    pub username: String,
    pub email: String,
}

#[derive(Debug, Deserialize)]
pub struct ProfileEnvelope {
    pub profile: String,
    pub signature: String,
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "snake_case")]
pub struct DeviceStatus {
    pub device_id: String,
    pub status: String,
    pub network_id: Option<String>,
    pub ipv4: Option<String>,
    pub credential_expires_at: Option<i64>,
    pub last_seen_at: Option<i64>,
}

#[derive(Debug, Serialize)]
pub struct RegisterBody {
    pub device_id: String,
    pub public_key: String,
    pub platform: String,
    pub name: String,
}
