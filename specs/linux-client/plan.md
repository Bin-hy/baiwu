# 百务 Linux 核心客户端 Plan

## 架构概览

Linux 客户端沿用 Windows 的三层结构与协议契约，只替换平台适配层：

- **Tauri UI（普通用户）**：Vue 3 主窗口、登录页、状态与设置；界面从 `windows/ui` 复制后做 Linux 适配。
- **Rust Tauri Core（普通用户）**：OIDC loopback、BFF 请求签名、Secret Service/文件凭据存储、Unix socket 调用；WebView 不接触 token 和私钥。
- **Go Helper（root，systemd system unit）**：接收已签名 profile，验证 Ed25519 签名和 trust pin，写 EasyTier 配置，启动/停止 `easytier-core`，管理 TUN 和日志。

```text
Vue UI
  └─ Tauri invoke
       └─ Rust Core
            ├─ yufu OIDC（xdg-open + 127.0.0.1:53682）
            ├─ BFF API + P-256 设备签名
            ├─ Secret Service / 0600 文件回退
            └─ Unix socket ── Go Helper（systemd, root）
                                  ├─ profile 验签 / trust pin
                                  ├─ easytier-core
                                  └─ TUN / Split Tunnel
```

与 Windows 的关键差异：

| 维度 | Windows | Linux |
|------|---------|-------|
| 特权层 | Windows Service（LocalSystem） | systemd system unit（root） |
| IPC | 命名管道 + SDDL | Unix domain socket + 文件权限 + `SO_PEERCRED` |
| TUN | Wintun | 系统 `/dev/net/tun` |
| 凭据 | Credential Manager | Secret Service，缺失时 0600 文件 |
| 托盘 | 原生托盘 | AppIndicator，缺失时仅主窗口 |
| 打包 | MSI | `.deb` + `dpkg-deb` 自定义组装 |

## 核心数据结构

### DeviceIdentity（Rust）

```rust
struct DeviceIdentity {
    private_key_p256: [u8; 32], // Secret Service 或回退文件
    public_key_sec1: Vec<u8>,   // 65-byte uncompressed P-256
    device_id: String,          // lnx- + sha256(public_key)[..16] hex
}
```

设备 ID 使用 `lnx-` 前缀；注册请求显式发送 `platform=linux`。

### Session

```rust
struct Session {
    token: String,       // Secret Service 或回退文件
    username: String,
    email: String,
    expires_at: Option<i64>,
}
```

### ServiceRequest / ServiceResponse

与 Windows/macOS 完全一致，协议版本 2，一行 JSON：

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

socket 路径：`/run/baiwu/helper.sock`；请求上限 256 KiB，单连接 45 秒 deadline。

### Profile / TrustEntry

直接复用 Windows 的校验规则和 trust store 格式：

```rust
struct Profile {
    version: i32,                 // 1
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

trust store：`/var/lib/baiwu/trust.json`，0600 root；按规范化 backend origin 索引。

### CredentialStore（Rust）

```rust
enum StorageMode { SecretService, File }

struct CredentialStore {
    mode: StorageMode, // 启动时探测
}
```

- **SecretService**：`keyring` 3，features 使用 `linux-native-sync-persistent` + `crypto-rust`（Secret Service 持久化，并对传输加密；单独的 `linux-native` 只是内核 keyring，重启丢失）。该后端依赖系统 libdbus：构建需要 `libdbus-1-dev`，运行需要 `libdbus-1-3`。条目服务名 `BAIWU`，键 `device-key`、`session`、`username`、`email`，与 Windows 命名一致。
- **File 回退**：`$XDG_DATA_HOME/baiwu/credentials/device-key` 与 `session.json`，目录 0700、文件 0600；仅当 Secret Service 探测失败时启用，并把 `StorageMode::File` 返回给 UI 提示风险。

### UnixPeer（Go）

```go
type peer struct {
    uid uint32
    pid int32
}
```

socket 文件设为 0666（等价于 macOS 的 `staff` 可连接），授权判定在服务端。0666 只放宽了文件层可连接性，任何未授权 uid 在读取请求前即被拒绝；单连接只读取一行、上限 256 KiB、45 秒超时，避免本地进程长期占用。

- uid 0；
- 属于 `sudo` 或 `adm` 组；
- 或为 logind 中 `Active=true`、`Remote=false`、位于 `seat0` 的会话用户（通过 system bus 查询 `org.freedesktop.login1`，结果缓存 10 秒）；
- D-Bus 不可用时退化为 root + `sudo`/`adm` 组。

## 模块设计

### 1. Rust 安全与 API 层

**职责：** 设备密钥、凭据存储、BFF 请求签名、会话恢复、Unix socket 客户端。

**模块（从 `windows/ui/src-tauri/src` 复制后适配）：**

- `identity.rs`：生成/读取 P-256 私钥，导出 SEC1 公钥，派生 `lnx-` 设备 ID。
- `credentials.rs`：Linux 分支实现 Secret Service + 文件回退；探测失败时切换 `StorageMode::File` 并记录原因（不记录密钥内容）。
- `signing.rs`：签名消息格式与 macOS/Windows 完全一致：
  ```text
  METHOD
  /path
  base64(sha256(body))
  RFC3339 UTC timestamp
  base64url(nonce)
  ```
  P-256 ECDSA / SHA-256 / ASN.1 DER / base64，请求头不变。
- `api.rs`：`reqwest` 调用 `/api/auth/start`、`/api/auth/callback`、`/api/devices/register`、`/api/profile/public-key`、`/api/profile`、`/api/device/status`、`/api/logout`。
- `settings.rs`：`$XDG_CONFIG_HOME/baiwu/settings.json` 保存后端 override；默认值来自构建期 `BINERP_BASE_URL`。
- `unix.rs`：替换 `pipe.rs`，用 `std::os::unix::net::UnixStream` 连接 `/run/baiwu/helper.sock`，一行 JSON 请求/响应；超时 45 秒；错误映射为 UI 可读文案。
- `oidc.rs`：沿用系统浏览器 + loopback；Linux 用 `open` crate（xdg-open）打开授权页，端口仍为 `53682`。
- `tray.rs`：Tauri tray-icon；创建失败只记录并继续，返回 `tray_available=false`。
- `lib.rs` / `commands.rs` / `main.rs`：单实例、关窗隐藏、退出停止隧道、命令注册。

### 2. Tauri UI

**职责：** 主窗口与设置。

- 从 `windows/ui/src` 复制 `App.vue`、`main.ts`、`style.css`，保持视觉与信息架构一致。
- 文案把 “Windows Service” 改为 “系统服务”，设置页新增两项只读状态：凭据存储模式、托盘是否可用。
- 设置页提供“打开日志位置”和可复制诊断摘要；日志目录不可读时展示 `journalctl -u baiwu-helper` 指引。
- Tauri 配置：`identifier=com.binhy.baiwu.linux`，`productName=BAIWU`，`bundle.active=false`；二进制由自定义 deb 组装。
- 窗口行为：`CloseRequested` 隐藏；托盘/菜单“退出”或显式退出时先调用 stop，再退出；`tauri-plugin-single-instance` 捕获二次启动并显示已有窗口。

### 3. Go Helper

**职责：** 特权隧道生命周期、profile 信任、Unix socket 服务。

**模块：**

- `protocol.go`：复制 Windows 版本，调整 `serviceVersion`、socket 路径常量。
- `profile.go`、`trust.go`：复制 Windows 实现，保持字节级契约；增加 golden vector 测试。
- `main_linux.go`：flag `--socket`、`--core`、`--config`、`--trust`、`--log`；SIGTERM/SIGINT 时停止 core、关闭 listener、删除 socket。
- `socket_linux.go`：`net.ListenUnix` + chmod 0666；`SO_PEERCRED` 读取调用者 uid/pid；logind/组授权；协议处理与 Windows 一致。
- `manager_linux.go`：与 Windows 同构的 connect/stop/status/reset-trust；EasyTier 配置写法一致（`instance_name`、`ipv4`、`peer`、`enable_encryption`、`mtu`、`accept_dns=false`）；连接前检查 `/dev/net/tun` 可打开，不可用时返回 `tun_unavailable`；用进程组管理 core，先 SIGTERM 后 SIGKILL；ready 判定复用“接口地址 + TCP 探测”。
- `logging.go`：写 `/var/log/baiwu/helper.log` 与 `core.log`，0640 root:adm；日志目录由 tmpfiles.d 以 setgid 方式创建（2750 root:adm），新文件自动继承 adm 组，避免在收窄 capability 后仍需 `CAP_CHOWN`；不记录 credential、token、私钥或完整 profile。

**约束：** Helper 不持有 OIDC token 和设备私钥；credential 只通过子进程环境 `ET_CREDENTIAL` 传递。

### 4. 打包与 systemd

**职责：** 单次 `sudo` 安装、覆盖升级、彻底卸载。

deb 包名 `baiwu`，Architecture `amd64`/`arm64`，文件布局：

```text
/usr/bin/baiwu
/usr/lib/baiwu/baiwu-helper
/usr/lib/baiwu/easytier-core
/lib/systemd/system/baiwu-helper.service
/usr/lib/tmpfiles.d/baiwu.conf
/usr/share/applications/baiwu.desktop
/usr/share/icons/hicolor/128x128/apps/baiwu.png
/etc/logrotate.d/baiwu
/usr/share/doc/baiwu/
```

systemd unit 要点：

```ini
[Service]
Type=simple
ExecStart=/usr/lib/baiwu/baiwu-helper --socket /run/baiwu/helper.sock \
  --core /usr/lib/baiwu/easytier-core --config /var/lib/baiwu/client.toml \
  --trust /var/lib/baiwu/trust.json --log /var/log/baiwu/core.log
RuntimeDirectory=baiwu
RuntimeDirectoryMode=0755
StateDirectory=baiwu
WorkingDirectory=/var/lib/baiwu
UMask=0027
AmbientCapabilities=CAP_NET_ADMIN CAP_NET_RAW
CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_RAW
Restart=on-failure
RestartSec=2
WantedBy=multi-user.target
```

日志目录不再使用 `LogsDirectory`，改由 `/usr/lib/tmpfiles.d/baiwu.conf` 创建 `2750 root:adm` 的 `/var/log/baiwu`；helper 创建日志文件时自动继承 adm 组。这样在 `CapabilityBoundingSet` 去掉 `CAP_CHOWN` 后仍能保证管理员可读。

- `postinst configure`：`daemon-reload`、`enable`、`restart`；覆盖升级时保留 `/var/lib/baiwu`。
- `prerm upgrade`：停止服务以替换二进制；`prerm remove`：停止并 disable。
- `postrm purge`：删除 `/var/lib/baiwu`、`/var/log/baiwu`；**不删除用户级凭据**（与 Windows 保留设备身份一致），登出会清除会话。
- 依赖声明：`libwebkit2gtk-4.1-0`、`libgtk-3-0`、`libayatana-appindicator3-1`；`Recommends: gnome-keyring | kwallet`。

### 5. CI 与发布

- `.github/workflows/ci.yml` 新增 `linux` job：使用 `container: ubuntu:22.04`（跑在 `ubuntu-24.04`），安装 Tauri 依赖与 `libdbus-1-dev`，跑 Go 测试、Vue 构建、Rust 测试、`build.sh --arch amd64`、`dpkg-deb -c` 检查和 GLIBC 符号上限检查。
- `.github/workflows/release.yml` 新增 `linux-amd64`（`ubuntu-24.04` + `container: ubuntu:22.04`）与 `linux-arm64`（`ubuntu-24.04-arm` + `container: ubuntu:22.04`）；产物 `BAIWU-Linux-x64.deb`、`BAIWU-Linux-arm64.deb` 及 `.sha256`。
- `publish` job 的 `needs` 和 `files` 增加两个 Linux 产物；发布前必须补对应 tag 的 release notes 文件。
- 22.04 兼容由“在 ubuntu:22.04 环境构建”保证，而不是在 24.04 构建后声明兼容；用 `readelf --version-info` 检查最高 `GLIBC_` 符号不超过 2.35。
- 原因：GitHub 的 Ubuntu 22.04 runner 镜像已进入弃用期（2026-09-17 开始，2027-04-17 完全停止）；用 24.04 runner + 22.04 容器可以固定 glibc 2.35，并同时覆盖 amd64/arm64。
- systemd 安装 smoke 不能在容器 job 内运行，改在独立的 24.04 runner 上执行；容器内只做包结构和 GLIBC 检查。

### 6. 文档与站点

- 新增 `linux/README.md`：下载、`dpkg -i`、依赖、构建、安全边界、AppIndicator/GNOME 扩展说明、已知限制。
- 更新根 `README.md`：下载表、架构图、构建说明、已知限制。
- 更新 `site`：下载页新增 Linux 面板、安装要求、SHA-256 链；首页平台徽标加入 Ubuntu。

## 模块交互

### 登录

```text
Vue login
  → Rust login
  → BFF /api/auth/start
  → xdg-open → yufu
  → loopback code
  → BFF /api/auth/callback
  → Secret Service / 文件 session
  → UI home
```

### 连接

```text
Vue connect
  → Rust signed /api/profile
  → Rust fetch /api/profile/public-key
  → Unix socket connect
  → Go Helper profile verify + trust pin
  → write /var/lib/baiwu/client.toml
  → easytier-core + TUN
  → status/ready
```

### 状态与撤销

```text
UI 10s tick
  → Rust signed /api/device/status
  → 403 device_disabled/revoked/network_unavailable
  → Rust stop via socket
  → UI 显示原因，不自动重连
```

### 退出与单实例

```text
关窗 → hide
二次启动 → single-instance 唤起主窗口
托盘/菜单退出 → stop → exit
登出 → clear session → stop
```

## 文件组织

```text
linux/
├── README.md                        下载、安装、构建、排障
├── build.sh                         EasyTier 下载、Go/Rust/UI 构建、deb 组装
├── ui/
│   ├── package.json                 baiwu-linux-ui
│   ├── vite.config.ts
│   ├── index.html
│   ├── public/baiwu-mark.svg
│   ├── src/                         App.vue、main.ts、style.css（由 Windows 复制）
│   └── src-tauri/
│       ├── Cargo.toml               baiwu-linux，keyring linux-native-sync-persistent + crypto-rust
│       ├── build.rs                 BINERP_BASE_URL
│       ├── tauri.conf.json          identifier com.binhy.baiwu.linux
│       ├── capabilities/default.json
│       ├── icons/
│       └── src/
│           ├── main.rs
│           ├── lib.rs
│           ├── commands.rs
│           ├── models.rs
│           ├── identity.rs
│           ├── credentials.rs       Secret Service + 文件回退
│           ├── signing.rs
│           ├── api.rs
│           ├── oidc.rs
│           ├── unix.rs              Unix socket 客户端
│           ├── settings.rs
│           └── tray.rs
├── service/
│   ├── go.mod                       module baiwu-linux-service
│   ├── main_linux.go
│   ├── socket_linux.go              SO_PEERCRED + logind 授权
│   ├── manager_linux.go             EasyTier 进程与 TUN
│   ├── protocol.go                  协议 v2（复制并调整常量）
│   ├── profile.go                   profile 校验（复制）
│   ├── trust.go                     trust store（复制）
│   ├── logging.go
│   └── *_test.go
├── packaging/
│   ├── baiwu-helper.service
│   ├── baiwu.desktop
│   ├── logrotate.conf
│   └── deb/
│       ├── control.template
│       ├── postinst
│       ├── prerm
│       └── postrm
└── dist/                            构建产物（gitignore）

.github/workflows/ci.yml              增加 linux job
.github/workflows/release.yml         增加 linux-amd64/arm64 与发布文件
```

## 技术决策

| 决策点 | 选择 | 理由 |
|--------|------|------|
| UI 复用 | 复制 `windows/ui` 源码，不改 Windows | 避免回归已验证的 Windows 端；两端口径可独立演进，后续再评估抽公共 UI |
| 特权层 | systemd system unit + root | 与 macOS LaunchDaemon 同构；TUN/路由需要 root 或能力位，集中收口 |
| IPC | Unix socket + `SO_PEERCRED` | 与命名管道语义一致；文件权限 + 调用者身份双重校验 |
| socket 权限 | 0666 + 服务端授权 | 避免安装后要求重新登录才能进组；授权由 uid/组/logind 会话决定 |
| 凭据 | Secret Service 优先，文件回退 | 桌面默认有 keyring；无 D-Bus 环境仍可用并显式提示降级 |
| keyring feature | `linux-native-sync-persistent` + `crypto-rust` | 前者启用持久化 Secret Service，后者加密 D-Bus 传输；单独的 `linux-native` 仅内核 keyring，重启丢失 |
| 数据面 | EasyTier 2.7.1 Linux core + 系统 TUN | 与 mac/Windows 同一网络与 credential 语义 |
| 路由/DNS | 只交给 EasyTier 配置，`accept_dns=false` | 与两端一致，不接管默认路由/系统 DNS |
| 打包 | `dpkg-deb` 自定义组装 | Tauri 默认 deb 不包含服务/core/unit；自定义才能一次安装到位 |
| 托盘 | AppIndicator 尽力而为 | GNOME 默认无托盘，不能把扩展作为硬依赖 |
| 22.04 兼容 | 在 `ubuntu:22.04` 容器中构建并检查 GLIBC 符号 | 22.04 runner 镜像已进入弃用期；容器固定 glibc 2.35，amd64/arm64 都可用 |
| 卸载凭据 | 系统级清理，用户级保留 | 与 Windows 保留设备身份一致；避免 root 脚本清理用户 keyring |
| 自动更新 | 不在一期 | 与 Windows 对齐，先保证安装与连接稳定 |

## 兼容与测试策略

- **签名向量**：固定 timestamp/nonce/body，验证 Linux Rust 签名与服务端 `VerifyDeviceRequest` 一致。
- **profile 向量**：使用 macOS/Windows 相同 profile JSON 和 Ed25519 签名，验证 Linux Helper 的验签、过期、设备 ID、IPv4/MTU 和 trust pin。
- **socket 协议**：无 UI 时用测试客户端验证 connect/status/stop/reset-trust、并发、超大请求、协议版本不匹配。
- **凭据授权**：CI 用 root、sudo 组用户、普通用户分别连接 socket，验证授权矩阵；用临时 socket 路径避免污染系统。
- **进程生命周期**：fake core 可执行文件测试启动、ready 超时、崩溃、SIGTERM 清理和 socket 删除。
- **凭据存储**：在无 D-Bus 环境（`dbus-run-session` 外或隔离 HOME/XDG）验证回退到 0600 文件；在有 keyring 的环境验证 Secret Service 往返。
- **UI**：`npm run build`（vue-tsc）；`cargo test`；无真实网络时 mock API/socket。
- **打包**：`dpkg-deb -c`、`dpkg-deb -f` 校验架构与文件；安装/卸载 smoke（systemd 可用时）。
- **真实联调**：Ubuntu 22.04/24.04、amd64/arm64，同一 yufu/BFF/`binhynet`，验证登录、连接、互 ping、禁用设备与撤销。

## 里程碑

1. **M1 本地服务链路**：Go Helper + Unix socket + profile/trust + fake core。
2. **M2 Linux 登录**：Tauri UI、Secret Service/文件回退、OIDC loopback、BFF 设备注册。
3. **M3 真实隧道**：EasyTier Linux core、TUN、连接/断开/状态、系统服务。
4. **M4 桌面形态**：主窗口、单实例、关窗后台、AppIndicator 降级、诊断。
5. **M5 分发**：amd64/arm64 deb、安装/卸载/升级、CI 与 Release 发布。
6. **M6 验收**：真实 Ubuntu 桌面、BFF、yufu、`binhynet` 联调。

## spec 同步记录

spec 的 AC14 已按本 plan 的决策修订为：“没有 Secret Service 的环境中回退到 0600 文件，UI 明确提示存储降级；卸载清理系统级服务、配置与日志，用户级设备密钥与会话保留，登出清除会话。” 与 Windows“重装恢复设备身份”的策略一致。
