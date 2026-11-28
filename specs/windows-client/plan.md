# 百务 Windows 核心客户端 Plan

## 架构概览

Windows 客户端由三个层组成：

- **Tauri UI（普通用户）**：Vue 3 工作台、托盘、登录页、状态和设置。
- **Rust Tauri Core（普通用户）**：不把 token/私钥暴露给 WebView；负责 HTTP、P-256 签名、OIDC loopback、命名管道调用和设置持久化。
- **Go Windows Service（LocalSystem）**：接收已签名 profile，验证 Ed25519 签名和 trust pin，写 EasyTier 配置，启动/停止 `easytier-core.exe`，管理 Wintun 和日志。

两者只通过受 ACL 保护的命名管道通信。Service 不持有用户 OIDC token 或设备私钥，UI 不直接以管理员权限启动 core。

```text
Vue UI
  └─ Tauri invoke
       └─ Rust Core
            ├─ yufu OIDC（系统浏览器 + loopback）
            ├─ BFF API + P-256 设备签名
            ├─ Windows Credential Manager
            └─ Named Pipe ── Go Windows Service
                                ├─ profile 验签 / trust pin
                                ├─ easytier-core.exe
                                └─ Wintun / TUN / Split Tunnel
```

## 核心数据结构

### DeviceIdentity（Rust）

```rust
struct DeviceIdentity {
    private_key_p256: [u8; 32], // Credential Manager
    public_key_sec1: Vec<u8>,   // 65-byte uncompressed P-256
    device_id: String,          // win- + sha256(public_key)[..16] hex
}
```

设备 ID 使用 `win-` 前缀；服务端只要求非空且唯一，`platform=windows` 由注册请求显式发送。

### SignedRequest

```rust
struct SignedRequest {
    method: String,
    path: String,
    body_sha256_b64: String,
    timestamp_rfc3339: String,
    nonce_base64url: String,
    signature_der_b64: String,
}
```

签名消息与 macOS 完全一致：

```text
METHOD
/path
base64(sha256(body))
RFC3339 UTC timestamp
base64url(nonce)
```

P-256 ECDSA 使用 SHA-256、ASN.1 DER 后 base64；请求头为 `Authorization`、`X-Device-ID`、`X-Device-Timestamp`、`X-Device-Nonce`、`X-Device-Signature`。

### Session

```rust
struct Session {
    token: String,       // Windows Credential Manager
    username: String,
    email: String,
    expires_at: Option<i64>,
}
```

### ServiceRequest / ServiceResponse

```rust
struct ServiceRequest {
    protocol: u32,                    // 2
    cmd: String,                      // connect/stop/status/reset-trust
    backend_origin: Option<String>,
    profile_public_key: Option<String>,
    profile: Option<String>,          // base64
    signature: Option<String>,        // base64
}

struct ServiceResponse {
    ok: bool,
    running: bool,
    ready: bool,
    pid: Option<u32>,
    protocol: u32,
    version: String,
    code: Option<String>,
    error: Option<String>,
}
```

命名管道名：`\\.\pipe\baiwu-service`。协议使用一行 JSON，请求和响应与 macOS Helper 语义一致。

### Profile / TrustEntry

```rust
struct Profile {
    version: i32,
    device_id: String,
    network_name: String,
    credential_secret: String,
    peer_urls: Vec<String>,
    ipv4: String,
    mtu: i32,
    ready_addr: String,
    expires_at: i64,
}

struct TrustEntry {
    profile_public_key: String,
    pinned_at: i64,
}
```

Trust store：`%ProgramData%\BAIWU\trust.json`，按规范化 backend origin 索引；Service 以 LocalSystem 自动写入并设置 ACL。

## 模块设计

### 1. Rust 安全与 API 层

**职责：** 设备密钥、Credential Manager、BFF 请求签名、会话恢复。

**模块：**

- `identity.rs`：生成/读取 P-256 私钥，导出 SEC1 公钥，派生 `win-` 设备 ID。
- `credentials.rs`：通过 Windows Credential Manager 保存 device key、session token、用户名/邮箱；target 名使用 `BAIWU/device-key`、`BAIWU/session`。
- `signing.rs`：生成 timestamp/nonce，按 macOS 同款消息格式签名。
- `api.rs`：`reqwest` 调用 `/api/auth/start`、`/api/auth/callback`、`/api/devices/register`、`/api/profile/public-key`、`/api/profile`、`/api/device/status`、`/api/logout`。
- `settings.rs`：保存非敏感设置（后端 override）到 `%AppData%\BAIWU\settings.json`；默认 backend 来自构建期 `BINERP_BASE_URL`。

**约束：** token 和私钥只在 Rust 内存/Credential Manager 中出现，不通过 Tauri 事件或 Vue 状态返回。

### 2. OIDC Loopback

**职责：** 完成 yufu Authorization Code 登录，不启动内嵌 WebView。

**流程：**

1. Rust 创建一次性 `TcpListener`，绑定 `127.0.0.1:53682`。
2. GET BFF `/api/auth/start` 取得 authorize URL 和 state。
3. 用默认浏览器打开 authorize URL。
4. 接收 loopback 回调，校验 path、state 和超时。
5. POST code/state 到 BFF `/api/auth/callback`，取得用户会话。
6. 将 token 写入 Credential Manager，返回用户视图给 UI。

**失败：** 端口占用、用户取消、state 不匹配、超时、BFF 错误都返回明确错误；不把 code/token 写日志。

### 3. Go Windows Service

**职责：** 特权隧道生命周期和 profile 信任。

**模块：**

- `service.go`：实现 `svc.Handler`，Start/Stop/Execute，注册为 LocalSystem 自动服务。
- `pipe.go`：`go-winio` 命名管道；ACL 限制 SYSTEM、Administrators 和当前交互用户；校验客户端身份。
- `protocol.go`：JSON 行协议、协议版本 2、请求大小上限。
- `profile.go`：profile 结构、版本、device ID、IPv4、MTU、有效期、后端 origin 和 peer 校验。
- `trust.go`：与 macOS Helper 同契约的 trust store；同一后端公钥不匹配返回 `profile_trust_mismatch`。
- `core.go`：写 `client.toml`，启动 `easytier-core.exe`，用 Job Object 管理进程生命周期，检测 TUN IP 和 ready 地址。
- `paths.go`：`%ProgramFiles%\BAIWU\service` 放 core/wintun，`%ProgramData%\BAIWU` 放配置、trust、日志。
- `logging.go`：滚动日志，不记录 credential、token 或完整 profile。

**连接：**

- 收到 `connect` 后先验签/profile/trust，再写入配置。
- 以 `CREATE_NO_WINDOW` 启动 core，`ET_CREDENTIAL` 只放在子进程环境。
- 返回 `running/ready/pid/code/error`；UI 之后通过 `status` 轮询。
- `stop` 先 SIGTERM/关闭 Job，再清理配置和 pipe 状态。
- `reset-trust` 只删除指定 origin，不删除设备密钥或用户会话。

### 4. Tauri UI

**职责：** 托盘常驻和紧凑主窗口。

**Vue：**

- Login：品牌、OIDC 登录、错误/重试。
- Home：连接状态、虚拟 IP、网络、设备、最近在线、连接/断开。
- Settings：后端地址、信任状态、Helper/Service 版本、日志入口、退出登录。
- 设计 token 复用百务官网的 ink/teal/mint/paper，不引入管理端完整 SPA。

**Tauri：**

- 单窗口 `close` 隐藏到托盘；托盘菜单：打开主窗口、连接、断开、刷新、退出。
- `tauri-plugin-single-instance` 防止重复托盘。
- 启动时恢复 session，调用签名 status；无会话则显示登录页。
- 退出应用：停止隧道、清理 session，再退出；关闭窗口不停止。
- 事件状态：`status-changed`、`session-changed`、`update-available` 不在一期实现自动更新。

### 5. MSI 与安装

**职责：** x64/ARM64 per-machine 安装、服务和运行库。

**包内：**

```text
Program Files\BAIWU\
├── BAIWU.exe                 Tauri UI
└── service\
    ├── baiwu-service.exe
    ├── easytier-core.exe
    ├── wintun.dll
    ├── Packet.dll
    └── WinDivert64.sys
```

- MSI 自定义 WiX fragment 安装/启动 `BAIWU Service`，服务账户 LocalSystem，路径固定。
- WebView2 使用 Evergreen bootstrapper；安装器检测已安装 Runtime。
- `BINERP_BASE_URL` 在构建时写入 Rust；MSI 不携带任何 OIDC secret。
- 卸载停止服务、删除服务和 ProgramData 配置/日志；不删除用户 Credential Manager 中的设备密钥（重新安装可恢复设备身份），登出会清 session。

### 6. CI 与构建

**职责：** Windows Runner 上构建两套架构和 MSI。

- `windows-latest` 构建 x64；`windows-11-arm` 或交叉编译构建 ARM64。
- Go service 用 `GOOS=windows GOARCH=amd64/arm64` 构建。
- Rust/Tauri 使用 `x86_64-pc-windows-msvc` / `aarch64-pc-windows-msvc`。
- 下载 EasyTier 2.7.1 对应 Windows zip，复制 core/wintun/Packet/WinDivert。
- 生成 `BAIWU-Windows-x64.msi`、`BAIWU-Windows-arm64.msi`，做 PE 架构和 MSI 内容检查。
- 先作为 CI artifact；不自动创建 Release，等版本发布流程明确后接入。

## 模块交互

### 登录

```text
Vue login
  → Rust login
  → BFF /api/auth/start
  → default browser → yufu
  → loopback code
  → BFF /api/auth/callback
  → Credential Manager session
  → UI home
```

### 连接

```text
Vue connect
  → Rust signed /api/profile
  → Rust fetch /api/profile/public-key
  → Named Pipe connect
  → Go Service profile verify + trust pin
  → write %ProgramData%\BAIWU\client.toml
  → easytier-core.exe + Wintun
  → status/ready
```

### 状态与撤销

```text
UI 10s tick
  → Rust signed /api/device/status
  → 403 device_disabled/revoked/network_unavailable
  → Rust stop pipe
  → UI 显示原因，不自动重连
```

## 文件组织

```text
windows/
├── README.md                    构建、安装、排障
├── service/
│   ├── go.mod
│   ├── main.go                  Windows Service entry
│   ├── service.go               svc.Handler
│   ├── pipe.go                  named pipe + client identity
│   ├── protocol.go              request/response
│   ├── profile.go               profile validation
│   ├── trust.go                 backend pin store
│   ├── core.go                  EasyTier process/Wintun ready check
│   ├── paths.go
│   ├── logging.go
│   └── *_test.go
├── ui/
│   ├── package.json
│   ├── vite.config.ts
│   ├── index.html
│   ├── src/                     Vue views, components, stores
│   └── src-tauri/
│       ├── Cargo.toml
│       ├── build.rs             BINERP_BASE_URL
│       ├── tauri.conf.json
│       ├── icons/
│       └── src/
│           ├── main.rs
│           ├── commands.rs
│           ├── identity.rs
│           ├── credentials.rs
│           ├── signing.rs
│           ├── api.rs
│           ├── oidc.rs
│           ├── pipe.rs
│           ├── settings.rs
│           └── tray.rs
├── installer/
│   └── service.wxs              WiX ServiceInstall/ServiceControl
└── build.ps1                    assemble MSI inputs
.github/workflows/windows.yml   Windows build/test matrix
```

## 技术决策

| 决策点 | 选择 | 理由 |
|--------|------|------|
| UI | Tauri 2 + Vue 3 + TS | 复用现有 Web 设计能力，原生产物和 MSI 可控 |
| 特权层 | Go Windows Service | 与 macOS Helper 的 profile/trust/core 生命周期一致，可交叉编译 |
| 数据面 | EasyTier 2.7.1 + Wintun | 上游已有官方 Windows x64/ARM64 包 |
| 登录 | 系统浏览器 + loopback | 标准 OIDC 原生应用模式，不依赖 IdP 允许 WebView 登录 |
| 密钥/会话 | Credential Manager/DPAPI | Windows 用户隔离，系统凭据管理 |
| UI 与 API | Rust 持有秘密并签名 | Vue/WebView 不接触 device key 和 token |
| Service IPC | Named pipe + JSON v2 | 与 macOS Helper 语义一致，ACL 可收紧 |
| 窗口 | 托盘 + 紧凑主窗口 | 满足日常连接，不引入完整 ERP 工作台 |
| 安装 | per-machine MSI | 服务/驱动需要一次管理员授权，企业部署更标准 |
| 架构 | x64 + ARM64 | 上游 EasyTier 和 WebView2 均提供对应产物 |
| macOS Helper 复用 | 不重构，Windows 服务镜像 profile/trust 契约 | 避免影响已验证的 macOS；用 golden vectors 保证字节级一致 |
| 代码签名 | 一期不签名 | 沿用试点阶段；SmartScreen 手动放行，后续加 Authenticode/EV |
| 自动更新 | 不在一期 | 先保证安装、服务和连接稳定，后续单独设计 |

## 兼容与测试策略

- **签名向量**：用固定 timestamp/nonce/body 校验 Windows Rust 签名与 server `VerifyDeviceRequest` 完全一致。
- **profile 向量**：用 macOS 同一 profile JSON/Ed25519 签名，验证 Windows Service 的验签、过期、设备 ID 和 trust pin。
- **pipe 协议**：无 UI 时用测试客户端验证 connect/status/stop/reset-trust、并发和超大请求上限。
- **服务生命周期**：用 fake core 可执行文件测试启动、ready 超时、崩溃、stop 和 Job Object 清理。
- **UI**：`npm run check`、`npm run build`；Tauri `cargo test`；无真实网络时 mock API 和 pipe。
- **安装端到端**：Windows Runner 安装 MSI，确认服务 running、UI 可启动、卸载清理；x64/ARM64 各自验证架构。
- **真实联调**：Windows + macOS 同一 yufu 客户端/同一 BFF/同一 `binhynet`，验证设备注册、profile、连接和互 ping。

## 里程碑

1. **M1 本地服务链路**：Go Service + named pipe + profile/trust + fake core。
2. **M2 Windows 登录**：Tauri UI、Credential Manager、OIDC loopback、BFF 设备注册。
3. **M3 真实隧道**：EasyTier Windows core、Wintun、连接/断开/状态。
4. **M4 分发**：x64/ARM64 MSI、服务安装、卸载、CI 产物。
5. **M5 验收**：真实 Windows 设备、BFF、yufu 和 binhynet 联调。
