use std::time::Duration;

use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::TcpListener;

use crate::api::ApiClient;
use crate::models::{AuthSession, ErrorView};

const CALLBACK_PORT: u16 = 53682;

pub async fn login(base_url: &str) -> Result<AuthSession, ErrorView> {
    let api = ApiClient::new(base_url)?;
    let start = api.start_auth().await?;
    let listener = TcpListener::bind(("127.0.0.1", CALLBACK_PORT))
        .await
        .map_err(|err| {
            ErrorView::new(
                "callback_port_unavailable",
                format!("无法监听 OIDC 回调端口：{err}"),
            )
        })?;
    open::that(&start.authorize_url).map_err(|err| {
        ErrorView::new("browser_open_failed", format!("无法打开系统浏览器：{err}"))
    })?;

    let accept = tokio::time::timeout(Duration::from_secs(300), listener.accept())
        .await
        .map_err(|_| ErrorView::new("login_timeout", "登录等待超时，请重试"))?;
    let (mut stream, _) =
        accept.map_err(|err| ErrorView::new("callback_failed", err.to_string()))?;
    let mut buffer = [0u8; 8192];
    let read = tokio::time::timeout(Duration::from_secs(10), stream.read(&mut buffer))
        .await
        .map_err(|_| ErrorView::new("callback_failed", "OIDC 回调读取超时"))?
        .map_err(|err| ErrorView::new("callback_failed", err.to_string()))?;
    let request = String::from_utf8_lossy(&buffer[..read]);
    let path = request
        .lines()
        .next()
        .and_then(|line| line.split_whitespace().nth(1))
        .ok_or_else(|| ErrorView::new("callback_failed", "OIDC 回调格式无效"))?;
    let callback = url::Url::parse(&format!("http://127.0.0.1:{CALLBACK_PORT}{path}"))
        .map_err(|err| ErrorView::new("callback_failed", err.to_string()))?;
    let mut code = None;
    let mut state = None;
    for (key, value) in callback.query_pairs() {
        match key.as_ref() {
            "code" => code = Some(value.to_string()),
            "state" => state = Some(value.to_string()),
            _ => {}
        }
    }
    let html = if code.is_some() {
        "<html><body style=\"font-family:-apple-system;background:#101826;color:#f8fafc;display:grid;place-items:center;height:100vh\"><main style=\"text-align:center\"><h2>登录成功</h2><p>可以关闭此页面，返回百务。</p></main></body></html>"
    } else {
        "<html><body style=\"font-family:-apple-system;background:#101826;color:#f8fafc;display:grid;place-items:center;height:100vh\"><main style=\"text-align:center\"><h2>登录未完成</h2><p>请返回百务重试。</p></main></body></html>"
    };
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Type: text/html; charset=utf-8\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{}",
        html.as_bytes().len(),
        html
    );
    let _ = stream.write_all(response.as_bytes()).await;
    let _ = stream.shutdown().await;

    if state.as_deref() != Some(start.state.as_str()) {
        return Err(ErrorView::new("oidc_state_invalid", "OIDC state 校验失败"));
    }
    let code = code.ok_or_else(|| ErrorView::new("login_cancelled", "登录被取消"))?;
    api.exchange(&code, &start.state).await
}
