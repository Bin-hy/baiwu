use std::time::Duration;

use serde::{Deserialize, Serialize};
use tokio::io::{AsyncBufReadExt, AsyncWriteExt, BufReader};
use tokio::net::UnixStream;

use crate::models::ErrorView;

const SOCKET_PATH: &str = "/run/baiwu/helper.sock";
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
        protocol: SERVICE_PROTOCOL,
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
        protocol: SERVICE_PROTOCOL,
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
        protocol: SERVICE_PROTOCOL,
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
        protocol: SERVICE_PROTOCOL,
        cmd: "reset-trust",
        backend_origin: Some(backend_origin),
        profile_public_key: None,
        profile: None,
        signature: None,
    })
    .await
}

async fn call(request: ServiceRequest<'_>) -> Result<ServiceResponse, ErrorView> {
    call_at(SOCKET_PATH, request).await
}

async fn call_at(path: &str, request: ServiceRequest<'_>) -> Result<ServiceResponse, ErrorView> {
    let mut stream = tokio::time::timeout(Duration::from_secs(5), UnixStream::connect(path))
        .await
        .map_err(|_| ErrorView::new("service_unavailable", "连接系统服务超时"))?
        .map_err(|err| ErrorView::new("service_unavailable", format!("无法连接系统服务：{err}")))?;
    let mut payload = serde_json::to_vec(&request).map_err(|err| ErrorView::io(err.to_string()))?;
    payload.push(b'\n');
    let exchange = async {
        stream
            .write_all(&payload)
            .await
            .map_err(|err| ErrorView::io(err.to_string()))?;
        stream
            .flush()
            .await
            .map_err(|err| ErrorView::io(err.to_string()))?;
        let mut reader = BufReader::new(stream);
        let mut line = String::new();
        reader
            .read_line(&mut line)
            .await
            .map_err(|err| ErrorView::io(err.to_string()))?;
        Ok::<String, ErrorView>(line)
    };
    let line = tokio::time::timeout(Duration::from_secs(45), exchange)
        .await
        .map_err(|_| ErrorView::new("service_timeout", "系统服务响应超时"))??;
    if line.trim().is_empty() {
        return Err(ErrorView::new(
            "service_unavailable",
            "系统服务没有返回结果",
        ));
    }
    let response: ServiceResponse = serde_json::from_str(&line)
        .map_err(|err| ErrorView::new("service_protocol_error", err.to_string()))?;
    if response.protocol != SERVICE_PROTOCOL {
        return Err(ErrorView::new(
            "service_protocol_mismatch",
            "系统服务协议版本不兼容",
        ));
    }
    Ok(response)
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::io::{BufRead, BufReader as StdReader, Write};
    use std::os::unix::net::UnixListener;

    #[test]
    fn call_reads_protocol_response() {
        let dir = std::env::temp_dir().join(format!("baiwu-unix-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&dir);
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("helper.sock");
        let listener = UnixListener::bind(&path).unwrap();
        let handle = std::thread::spawn(move || {
            let (mut stream, _) = listener.accept().unwrap();
            let mut reader = StdReader::new(stream.try_clone().unwrap());
            let mut line = String::new();
            reader.read_line(&mut line).unwrap();
            assert!(line.contains("\"cmd\":\"status\""));
            stream
                .write_all(b"{\"ok\":true,\"running\":false,\"ready\":false,\"protocol\":2,\"version\":\"test\"}\n")
                .unwrap();
        });
        let response = tauri::async_runtime::block_on(call_at(
            path.to_str().unwrap(),
            ServiceRequest {
                protocol: SERVICE_PROTOCOL,
                cmd: "status",
                backend_origin: None,
                profile_public_key: None,
                profile: None,
                signature: None,
            },
        ))
        .unwrap();
        assert!(response.ok);
        assert_eq!(response.version, "test");
        handle.join().unwrap();
        let _ = std::fs::remove_dir_all(&dir);
    }
}
