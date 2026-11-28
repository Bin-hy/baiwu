use std::time::Duration;

use base64::{
    Engine as _,
    engine::general_purpose::{STANDARD, URL_SAFE_NO_PAD},
};
use rand::RngCore;
use reqwest::{Client, RequestBuilder, Response};
use serde::de::DeserializeOwned;
use serde_json::json;
use sha2::{Digest, Sha256};

use crate::identity::DeviceIdentity;
use crate::models::{
    AuthSession, AuthStart, DeviceStatus, ErrorView, ProfileEnvelope, RegisterBody,
};

pub struct ApiClient {
    base_url: String,
    http: Client,
}

impl ApiClient {
    pub fn new(base_url: &str) -> Result<Self, ErrorView> {
        let base_url = base_url.trim_end_matches('/').to_string();
        let http = Client::builder()
            .timeout(Duration::from_secs(30))
            .build()
            .map_err(|err| ErrorView::io(err.to_string()))?;
        Ok(Self { base_url, http })
    }

    pub async fn start_auth(&self) -> Result<AuthStart, ErrorView> {
        let response = self
            .http
            .get(self.url("/api/auth/start"))
            .send()
            .await
            .map_err(network)?;
        decode(response).await
    }

    pub async fn exchange(&self, code: &str, state: &str) -> Result<AuthSession, ErrorView> {
        let response = self
            .http
            .post(self.url("/api/auth/callback"))
            .json(&json!({"code": code, "state": state}))
            .send()
            .await
            .map_err(network)?;
        decode(response).await
    }

    pub async fn register(
        &self,
        token: &str,
        identity: &DeviceIdentity,
        name: &str,
    ) -> Result<(), ErrorView> {
        let response = self
            .http
            .post(self.url("/api/devices/register"))
            .bearer_auth(token)
            .json(&RegisterBody {
                device_id: identity.device_id.clone(),
                public_key: identity.public_key_b64.clone(),
                platform: "windows".into(),
                name: name.into(),
            })
            .send()
            .await
            .map_err(network)?;
        let _: serde_json::Value = decode(response).await?;
        Ok(())
    }

    pub async fn public_key(&self) -> Result<String, ErrorView> {
        #[derive(serde::Deserialize)]
        struct Payload {
            public_key: String,
        }
        let response = self
            .http
            .get(self.url("/api/profile/public-key"))
            .send()
            .await
            .map_err(network)?;
        let payload: Payload = decode(response).await?;
        if payload.public_key.is_empty() {
            return Err(ErrorView::new(
                "profile_key_unavailable",
                "服务端未配置 profile 公钥",
            ));
        }
        Ok(payload.public_key)
    }

    pub async fn profile(
        &self,
        token: &str,
        identity: &DeviceIdentity,
    ) -> Result<ProfileEnvelope, ErrorView> {
        let request = self.signed_get("/api/profile", token, identity)?;
        let response = request.send().await.map_err(network)?;
        decode(response).await
    }

    pub async fn status(
        &self,
        token: &str,
        identity: &DeviceIdentity,
    ) -> Result<DeviceStatus, ErrorView> {
        let request = self.signed_get("/api/device/status", token, identity)?;
        let response = request.send().await.map_err(network)?;
        decode(response).await
    }

    pub async fn logout(&self, token: &str) {
        let _ = self
            .http
            .post(self.url("/api/logout"))
            .bearer_auth(token)
            .send()
            .await;
    }

    fn signed_get(
        &self,
        path: &str,
        token: &str,
        identity: &DeviceIdentity,
    ) -> Result<RequestBuilder, ErrorView> {
        let timestamp = chrono::Utc::now().format("%Y-%m-%dT%H:%M:%SZ").to_string();
        let mut nonce_bytes = [0u8; 18];
        rand::rngs::OsRng.fill_bytes(&mut nonce_bytes);
        let nonce = URL_SAFE_NO_PAD.encode(nonce_bytes);
        let body_hash = STANDARD.encode(Sha256::digest([]));
        let message = format!("GET\n{path}\n{body_hash}\n{timestamp}\n{nonce}");
        let signature = identity.sign(&message)?;
        Ok(self
            .http
            .get(self.url(path))
            .bearer_auth(token)
            .header("X-Device-ID", &identity.device_id)
            .header("X-Device-Timestamp", timestamp)
            .header("X-Device-Nonce", nonce)
            .header("X-Device-Signature", signature))
    }

    fn url(&self, path: &str) -> String {
        format!("{}{}", self.base_url, path)
    }
}

fn network(err: reqwest::Error) -> ErrorView {
    ErrorView::new("network_error", format!("无法连接控制面：{err}"))
}

async fn decode<T: DeserializeOwned>(response: Response) -> Result<T, ErrorView> {
    let status = response.status();
    let body = response.bytes().await.map_err(network)?;
    if !status.is_success() {
        #[derive(serde::Deserialize)]
        struct Envelope {
            error: Detail,
        }
        #[derive(serde::Deserialize)]
        struct Detail {
            code: String,
            message: String,
        }
        if let Ok(envelope) = serde_json::from_slice::<Envelope>(&body) {
            return Err(ErrorView::new(&envelope.error.code, envelope.error.message));
        }
        return Err(ErrorView::new(
            "http_error",
            format!("HTTP {}", status.as_u16()),
        ));
    }
    serde_json::from_slice(&body)
        .map_err(|err| ErrorView::new("decode_failed", format!("无法解析服务端响应：{err}")))
}
