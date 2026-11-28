use serde::{Deserialize, Serialize};

use crate::models::ErrorView;

const PIPE_NAME: &str = r"\\.\pipe\baiwu-service";
const SERVICE_PROTOCOL: u32 = 2;

#[derive(Debug, Serialize)]
struct ServiceRequest<'a> {
    protocol: u32,
    cmd: &'a str,
    #[serde(skip_serializing_if = "Option::is_none")]
    backend_origin: Option<&'a str>,
    #[serde(skip_serializing_if = "Option::is_none")]
    profile_public_key: Option<&'a str>,
    #[serde(skip_serializing_if = "Option::is_none")]
    profile: Option<&'a str>,
    #[serde(skip_serializing_if = "Option::is_none")]
    signature: Option<&'a str>,
}

#[derive(Debug, Clone, Deserialize)]
pub struct ServiceResponse {
    pub ok: bool,
    pub running: bool,
    pub ready: bool,
    pub pid: Option<u32>,
    pub protocol: u32,
    pub version: String,
    pub code: Option<String>,
    pub error: Option<String>,
}

pub async fn connect(
    backend_origin: &str,
    profile_public_key: &str,
    profile: &str,
    signature: &str,
) -> Result<ServiceResponse, ErrorView> {
    call(ServiceRequest {
        protocol: 2,
        cmd: "connect",
        backend_origin: Some(backend_origin),
        profile_public_key: Some(profile_public_key),
        profile: Some(profile),
        signature: Some(signature),
    })
    .await
}

pub async fn stop() -> Result<ServiceResponse, ErrorView> {
    call(ServiceRequest {
        protocol: 2,
        cmd: "stop",
        backend_origin: None,
        profile_public_key: None,
        profile: None,
        signature: None,
    })
    .await
}

pub async fn status() -> Result<ServiceResponse, ErrorView> {
    call(ServiceRequest {
        protocol: 2,
        cmd: "status",
        backend_origin: None,
        profile_public_key: None,
        profile: None,
        signature: None,
    })
    .await
}

pub async fn reset_trust(backend_origin: &str) -> Result<ServiceResponse, ErrorView> {
    call(ServiceRequest {
        protocol: 2,
        cmd: "reset-trust",
        backend_origin: Some(backend_origin),
        profile_public_key: None,
        profile: None,
        signature: None,
    })
    .await
}

#[cfg(windows)]
async fn call(request: ServiceRequest<'_>) -> Result<ServiceResponse, ErrorView> {
    use tokio::io::{AsyncBufReadExt, AsyncWriteExt, BufReader};
    use tokio::net::windows::named_pipe::ClientOptions;

    let mut client = ClientOptions::new().open(PIPE_NAME).map_err(|err| {
        ErrorView::new(
            "service_unavailable",
            format!("无法连接 Windows Service：{err}"),
        )
    })?;
    let mut payload = serde_json::to_vec(&request).map_err(|err| ErrorView::io(err.to_string()))?;
    payload.push(b'\n');
    client
        .write_all(&payload)
        .await
        .map_err(|err| ErrorView::io(err.to_string()))?;
    client
        .flush()
        .await
        .map_err(|err| ErrorView::io(err.to_string()))?;
    let mut reader = BufReader::new(client);
    let mut line = String::new();
    reader
        .read_line(&mut line)
        .await
        .map_err(|err| ErrorView::io(err.to_string()))?;
    if line.trim().is_empty() {
        return Err(ErrorView::new(
            "service_unavailable",
            "Windows Service 没有返回结果",
        ));
    }
    let response: ServiceResponse = serde_json::from_str(&line)
        .map_err(|err| ErrorView::new("service_protocol_error", err.to_string()))?;
    if response.protocol != SERVICE_PROTOCOL {
        return Err(ErrorView::new(
            "service_protocol_mismatch",
            "Windows Service 协议版本不兼容",
        ));
    }
    Ok(response)
}

#[cfg(not(windows))]
async fn call(_request: ServiceRequest<'_>) -> Result<ServiceResponse, ErrorView> {
    Err(ErrorView::new(
        "unsupported_platform",
        "Windows Service 只能在 Windows 上使用",
    ))
}
