use std::fs;

use crate::api::ApiClient;
use crate::credentials;
use crate::identity::DeviceIdentity;
use crate::models::{BootstrapView, ErrorView, ServiceView, SessionView, StatusView};
use crate::oidc;
use crate::pipe;
use crate::settings;

fn service_view(response: Result<pipe::ServiceResponse, ErrorView>) -> ServiceView {
    match response {
        Ok(value) => ServiceView {
            running: value.running,
            ready: value.ready,
            pid: value.pid,
            version: Some(value.version),
            error: value.error,
        },
        Err(err) => ServiceView {
            running: false,
            ready: false,
            pid: None,
            version: None,
            error: Some(err.message),
        },
    }
}

fn status_view(device: crate::models::DeviceStatus, service: ServiceView) -> StatusView {
    StatusView {
        device_id: device.device_id,
        status: device.status,
        network_id: device.network_id,
        ipv4: device.ipv4,
        credential_expires_at: device.credential_expires_at,
        last_seen_at: device.last_seen_at,
        service,
    }
}

fn session_user(backend: String) -> SessionView {
    SessionView {
        username: credentials::get("username").unwrap_or_else(|| "Windows 用户".into()),
        email: credentials::get("email").unwrap_or_default(),
        backend,
    }
}

fn device_name() -> String {
    std::env::var("COMPUTERNAME").unwrap_or_else(|_| "Windows PC".into())
}

#[tauri::command]
pub async fn bootstrap() -> Result<BootstrapView, ErrorView> {
    let backend = settings::backend();
    let current_service = service_view(pipe::status().await);
    let Some(token) = credentials::get("session") else {
        return Ok(BootstrapView {
            backend,
            session: None,
            status: None,
            service: current_service,
        });
    };
    let identity = DeviceIdentity::load_or_create()?;
    let api = ApiClient::new(&backend)?;
    match api.status(&token, &identity).await {
        Ok(device) => {
            let status = status_view(device, current_service.clone());
            Ok(BootstrapView {
                backend: backend.clone(),
                session: Some(session_user(backend)),
                status: Some(status),
                service: current_service,
            })
        }
        Err(err) if err.code == "unauthorized" => {
            credentials::clear_session();
            Ok(BootstrapView {
                backend,
                session: None,
                status: None,
                service: current_service,
            })
        }
        Err(err) => Err(err),
    }
}

#[tauri::command]
pub async fn login() -> Result<SessionView, ErrorView> {
    let backend = settings::backend();
    let identity = DeviceIdentity::load_or_create()?;
    let session = oidc::login(&backend).await?;
    credentials::set("session", &session.token)?;
    credentials::set("username", &session.user.username)?;
    credentials::set("email", &session.user.email)?;
    ApiClient::new(&backend)?
        .register(&session.token, &identity, &device_name())
        .await?;
    Ok(session_user(backend))
}

#[tauri::command]
pub async fn logout() -> Result<(), ErrorView> {
    let token = credentials::get("session");
    let _ = pipe::stop().await;
    if let Some(token) = token {
        if let Ok(api) = ApiClient::new(&settings::backend()) {
            api.logout(&token).await;
        }
    }
    credentials::clear_session();
    Ok(())
}

#[tauri::command]
pub async fn connect() -> Result<StatusView, ErrorView> {
    let backend = settings::backend();
    let token =
        credentials::get("session").ok_or_else(|| ErrorView::new("unauthorized", "请先登录"))?;
    let identity = DeviceIdentity::load_or_create()?;
    let api = ApiClient::new(&backend)?;
    let profile = api.profile(&token, &identity).await?;
    let public_key = api.public_key().await?;
    let response =
        pipe::connect(&backend, &public_key, &profile.profile, &profile.signature).await?;
    if !response.ok {
        return Err(ErrorView::new(
            response.code.as_deref().unwrap_or("service_error"),
            response.error.unwrap_or_else(|| "无法建立隧道".into()),
        ));
    }
    let device = api.status(&token, &identity).await?;
    Ok(status_view(device, service_view(pipe::status().await)))
}

#[tauri::command]
pub async fn disconnect() -> Result<ServiceView, ErrorView> {
    let response = pipe::stop().await?;
    if !response.ok {
        return Err(ErrorView::new(
            response.code.as_deref().unwrap_or("stop_failed"),
            response.error.unwrap_or_default(),
        ));
    }
    Ok(service_view(pipe::status().await))
}

#[tauri::command]
pub async fn status() -> Result<StatusView, ErrorView> {
    let token =
        credentials::get("session").ok_or_else(|| ErrorView::new("unauthorized", "请先登录"))?;
    let identity = DeviceIdentity::load_or_create()?;
    let api = ApiClient::new(&settings::backend())?;
    let device = api.status(&token, &identity).await?;
    Ok(status_view(device, service_view(pipe::status().await)))
}

#[tauri::command]
pub async fn save_backend(backend: String) -> Result<String, ErrorView> {
    let normalized = settings::normalize_backend(&backend)?;
    let current = settings::backend();
    if normalized == current {
        return Ok(current);
    }
    let _ = pipe::stop().await;
    credentials::clear_session();
    settings::set_backend(&normalized)
}

#[tauri::command]
pub async fn trust_backend() -> Result<ServiceView, ErrorView> {
    let backend = settings::backend();
    let response = pipe::reset_trust(&backend).await?;
    if !response.ok {
        return Err(ErrorView::new(
            response.code.as_deref().unwrap_or("trust_failed"),
            response.error.unwrap_or_default(),
        ));
    }
    Ok(service_view(pipe::status().await))
}

#[tauri::command]
pub fn open_logs() -> Result<(), ErrorView> {
    let program_data = std::env::var("ProgramData").unwrap_or_else(|_| ".".into());
    let path = std::path::PathBuf::from(program_data)
        .join("BAIWU")
        .join("logs");
    fs::create_dir_all(&path).map_err(|err| ErrorView::io(err.to_string()))?;
    open::that(path).map_err(|err| ErrorView::io(err.to_string()))
}

pub async fn quit_app(app: tauri::AppHandle) {
    let _ = pipe::stop().await;
    app.exit(0);
}
