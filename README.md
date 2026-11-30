<p align="center">
  <img src="assets/brand/baiwu-mark.svg" width="88" alt="百务 BAIWU" />
</p>

<h1 align="center">百务 BAIWU</h1>

<p align="center"><strong>百务归一，经营有序。</strong></p>

<p align="center">
  基于 EasyTier 与 yufu 的企业 VPN 与业务工作台<br />
  OIDC · 设备准入 · 网络/IP 分配 · 短期凭据 · 审计 · 自动更新
</p>

<p align="center">
  <a href="https://github.com/Bin-hy/baiwu/releases/latest"><img src="https://img.shields.io/github/v/release/Bin-hy/baiwu?style=flat-square&color=0f766e" alt="Release" /></a>
  <a href="https://github.com/Bin-hy/baiwu/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Bin-hy/baiwu/ci.yml?branch=main&style=flat-square&label=CI" alt="CI" /></a>
  <img src="https://img.shields.io/badge/EasyTier-2.7.1-2dd4bf?style=flat-square" alt="EasyTier 2.7.1" />
  <a href="https://github.com/Bin-hy/yufu"><img src="https://img.shields.io/badge/identity-yufu-2ea44f?style=flat-square" alt="yufu OIDC" /></a>
  <img src="https://img.shields.io/badge/macOS-13%2B-101826?style=flat-square" alt="macOS 13+" />
  <a href="https://www.baiwu.gataccay.com"><img src="https://img.shields.io/badge/website-baiwu.gataccay.com-0f766e?style=flat-square" alt="Website" /></a>
</p>

<p align="center">
  <a href="https://www.baiwu.gataccay.com">官网</a> ·
  <a href="https://www.baiwu.gataccay.com/download/">下载客户端</a> ·
  <a href="https://github.com/Bin-hy/baiwu/releases">Releases</a> ·
  <a href="https://github.com/Bin-hy/yufu">yufu SSO</a> ·
  <a href="deploy/README.md">部署指南</a> ·
  <a href="https://www.baiwu.gataccay.com/easytier/">EasyTier 2.7 教程</a> ·
  <a href="mac/Packaging/README.md">打包指南</a>
</p>

> [!IMPORTANT]
> 百务不是 VPN 协议实现，也不是 EasyTier 的 fork。百务直接依赖 EasyTier 作为 VPN 数据面，并以 [yufu](https://github.com/Bin-hy/yufu) 作为自托管 OIDC 身份提供方，补齐企业接入所需的身份、设备、网络分配、凭据、信任和运维层。

## 下载

| 平台 | 安装包 | 校验 |
|------|--------|------|
| macOS 13+（Universal） | [BinERP-macos-universal.pkg](https://github.com/Bin-hy/baiwu/releases/latest/download/BinERP-macos-universal.pkg) | [SHA-256](https://github.com/Bin-hy/baiwu/releases/latest/download/BinERP-macos-universal.pkg.sha256) |
| Windows x64 | [BAIWU-Windows-x64.msi](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Windows-x64.msi) | [SHA-256](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Windows-x64.msi.sha256) |
| Windows ARM64 | [BAIWU-Windows-arm64.msi](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Windows-arm64.msi) | [SHA-256](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Windows-arm64.msi.sha256) |
| Ubuntu 22.04/24.04 x64 | [BAIWU-Linux-x64.deb](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Linux-x64.deb) | [SHA-256](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Linux-x64.deb.sha256) |
| Ubuntu 22.04/24.04 ARM64 | [BAIWU-Linux-arm64.deb](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Linux-arm64.deb) | [SHA-256](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Linux-arm64.deb.sha256) |

下载后请校验 SHA-256。macOS 首次安装可能被 Gatekeeper 拦截；Windows MSI 未签名时可能被 SmartScreen 提示为未知发布者；Linux deb 未做包签名。

## 为什么是百务

企业接入的问题通常不是“缺一个 VPN 客户端”，而是身份、设备、网络和凭据分散在不同地方。

| 统一身份 | 可信设备 | 可控网络 |
|----------|----------|----------|
| 员工用公司 OIDC 登录，不再共享一套网络密码。 | 每台设备有 P-256 密钥，私钥留在 Keychain / Credential Manager。 | 网络、CIDR/IP 池、设备 IP 和 credential 都在控制面登记。 |
| 管理员获得可追踪的会话和设备记录。 | profile 由 Ed25519 签名，Helper 验签后建立隧道。 | 短期 credential 可轮换、撤销，并按后端 pin 信任。 |

## 架构

```mermaid
flowchart LR
    subgraph Mac["macOS 客户端"]
        App["百务 App<br/>OIDC · 工作台 · 更新"]
        Helper["Go Helper<br/>profile 验签 · trust pin"]
        Core["easytier-core<br/>utun · Split Tunnel"]
        App --- Helper
        Helper --> Core
    end

    subgraph Linux["Linux 客户端"]
        LApp["百务 App<br/>Tauri · OIDC"]
        LHelper["baiwu-helper<br/>systemd · 验签 · trust pin"]
        LCore["easytier-core<br/>TUN · Split Tunnel"]
        LApp --- LHelper
        LHelper --> LCore
    end

    BFF["百务 BFF<br/>Go · Vue · SQLite<br/>身份 · 设备 · IPAM · 审计"]
    IdP["yufu<br/>OIDC identity provider"]
    Central["EasyTier 2.7 central<br/>gateway · credential"]
    Proxy["EasyTier proxy"]
    Intranet["企业内网"]

    App -->|OIDC authorize| IdP
    App -->|HTTPS / session| BFF
    LApp -->|OIDC authorize| IdP
    LApp -->|HTTPS / session| BFF
    BFF -->|token exchange| IdP
    BFF -->|central API| Central
    Core <-->|加密隧道| Central
    LCore <-->|加密隧道| Central
    Central <--> Proxy
    Proxy <--> Intranet
```

## 依赖边界

**EasyTier 负责：**

- 加密隧道、P2P、relay、NAT 穿透和 TUN/utun
- 虚拟网络、路由、peer 发现和数据转发
- Secure Mode、credential 校验
- 2.7 central、gateway、proxy 节点

**yufu 负责：**

- 自托管 OIDC issuer、Discovery 和授权端点
- 企业账号、登录页、密码与登录会话
- OAuth 2.0/OIDC code exchange 所需的 token 与 ID Token
- 应用接入审批、用户访问分配和身份审计

**百务负责：**

- 调用 yufu OIDC 完成 macOS/Windows/Linux 登录，并在控制面建立用户会话
- 设备注册、P-256 设备签名
- 网络登记、CIDR/IP 池和设备虚拟 IP 分配
- 通过 EasyTier central credential API（或兼容 SSH 路径）签发、轮换、撤销短期 credential
- Ed25519 profile 签名、Helper 验签、后端公钥 pin 和显式信任
- macOS 原生工作台、菜单栏、Split Tunnel、自动更新
- Linux Tauri 工作台、systemd Helper、TUN、Split Tunnel
- 管理端、审计、凭据生命周期和多后端部署

默认使用 EasyTier 2.7.1 central credential API；保留 EasyTier 2.6.4/SSH 管理路径用于兼容已有节点。EasyTier 的 group ACL 不被百务当作强 ACL，设备边界仍以 credential、网络隔离和主机控制为准。

### 身份层：yufu

百务**不实现身份提供方**。员工登录、账号和 OIDC token 由 [yufu](https://github.com/Bin-hy/yufu) 负责，百务只作为 OIDC 客户端：

- Mac App 通过系统应用内授权面板打开 yufu
- BFF 从当前后端读取 OIDC issuer/client 配置并发起授权
- 回调由 App 交给 BFF，BFF 与 yufu 完成 code exchange
- 百务把 OIDC `sub` 映射为本地用户，并继续设备注册和 profile 签发

部署 yufu 的完整说明见 [yufu 文档](https://yufu-sso.pages.dev/)。百务仓库不包含 yufu 服务端。

## 快速开始

### macOS 客户端

从 [最新 Release](https://github.com/Bin-hy/baiwu/releases/latest) 下载 `BinERP-macos-universal.pkg` 和 `.sha256`，双击安装，使用公司 OIDC 登录。

要求 macOS 13+，同时支持 Apple Silicon 与 Intel。当前安装包未签名/未公证，首次安装可能需要在“系统设置 → 隐私与安全性”中放行。

### Windows 客户端

从 [最新 Release](https://github.com/Bin-hy/baiwu/releases/latest) 下载对应架构的 `BAIWU-Windows-x64.msi` 或 `BAIWU-Windows-arm64.msi`，校验 `.sha256` 后双击安装。首次安装需要一次管理员授权，日常连接不需要 UAC。

要求 Windows 10 22H2/11，并安装 WebView2 Runtime。详细说明见 [windows/README.md](windows/README.md)。

### 后端镜像

```bash
docker pull ghcr.io/bin-hy/baiwu:latest
```

完整 Compose、环境变量、EasyTier central 和 Caddy 配置见 [deploy/README.md](deploy/README.md)。

## 产品能力

| 能力 | 当前实现 |
|------|----------|
| 身份 | yufu OIDC 登录、用户会话、管理员本地密码与 OIDC 绑定 |
| 设备 | P-256 设备密钥、设备注册、禁用/恢复、nonce 防重放 |
| 网络 | 网络注册表、CIDR/IP 池、自动 IP 分配、Split Tunnel |
| 凭据 | 每次连接签发短期 credential，按设备轮换/撤销 |
| 信任 | Ed25519 profile 验签、后端公钥 pin、显式重新信任 |
| 管理 | 单二进制内嵌 Vue 管理端、设备/网络/凭据/审计 |
| 交付 | universal pkg、GHCR 多架构镜像、Cloudflare Pages 官网、自动更新 |

ERP 业务模块属于后续路线。当前版本交付的是“企业网络与业务工作台”底座，不把规划中的 ERP 能力写成已实现。

## 相关项目

| 项目 | 职责 | 关系 |
|------|------|------|
| [EasyTier](https://github.com/EasyTier/EasyTier) | P2P VPN 数据面、central/gateway/proxy | 百务依赖它建立加密隧道和虚拟网络 |
| [yufu](https://github.com/Bin-hy/yufu) | 自托管 OIDC 身份提供方 | 百务通过标准 OIDC 接入员工身份 |
| [baiwu](https://github.com/Bin-hy/baiwu) | 企业网络与业务工作台 | 本仓库，负责接入编排和管理体验 |

<details>
<summary><strong>仓库结构</strong></summary>

```text
server/   Go 控制面 + 内嵌 Vue 管理端
web/      Vue 3 + TypeScript 管理端源码
mac/      SwiftUI 客户端、Go Helper、构建与安装脚本
windows/  Tauri + Vue 客户端、Go Windows Service、MSI 构建
linux/    Tauri + Vue 客户端、Go Helper、systemd 与 deb 构建
site/     Astro 品牌官网
assets/   归一印与 App 图标 SVG
deploy/   Compose、环境变量、systemd、Caddy/Nginx 示例
specs/    spec / plan / task / checklist
Dockerfile  后端多阶段镜像
```

</details>

## 1. 构建

### 控制面

先构建前端，再构建 Go 二进制（Go 使用 `embed` 打包 `server/webdist/dist`）。

```bash
cd web
npm ci
npm run build

cd ../server
go build -trimpath -o bin/bin-erp ./cmd/bin-erp
```

### macOS 客户端

```bash
cd mac
./build.sh
```

产物：

```text
mac/build/百务.app
mac/build/easytier-helper
```

产物为 ad-hoc 签名，仅用于内部试点。若设置了 `EASYTIER_CORE`，构建脚本会把它复制到 `mac/build/easytier-core`：

```bash
EASYTIER_CORE=/path/to/easytier-core ./build.sh
```

### Windows 客户端

Windows 核心客户端由 Tauri 2 + Vue UI、Go Windows Service 和 EasyTier Windows core/Wintun 组成。需要 Windows 10 22H2/11、Go 1.26.5、Node 22、Rust MSVC target 和 Tauri 2 CLI。

```powershell
.\windows\build.ps1 -Arch x64
# 或 ARM64
.\windows\build.ps1 -Arch arm64
```

产物为 `windows/dist/BAIWU-Windows-x64.msi` 或 `arm64.msi`。v0.4.0 起 Windows x64/ARM64 MSI 随 GitHub Release 发布；真实 Windows 登录、Wintun 和跨设备隧道仍需在设备上验收。详细说明见 `windows/README.md`。

### Linux 客户端

Linux 核心客户端由 Tauri 2 + Vue UI、Go Helper（systemd，root）和 EasyTier Linux core 组成。需要 Ubuntu 22.04/24.04、Go 1.26.5、Node 22、Rust stable、WebKitGTK 4.1 与 AppIndicator 开发包。

```bash
./linux/build.sh --arch x64
# 或
./linux/build.sh --arch arm64
```

产物为 `linux/dist/BAIWU-Linux-x64.deb` 或 `arm64.deb`。构建必须在 `ubuntu:22.04` 环境完成，以保证 glibc 2.35 基线。详细说明见 `linux/README.md`。


## 2. 配置

环境变量见 `deploy/binerp.env.example`。最少需要：

```bash
export APP_BASE_URL="https://binerp.example.com"
export HTTP_ADDR="127.0.0.1:8080"
export DB_PATH="/var/lib/binerp/data/binerp.db"
export OIDC_ISSUER_URL="https://cobotrix.example.com"
export OIDC_CLIENT_ID="app_xxx"
export OIDC_CLIENT_SECRET="..."
export OIDC_MAC_REDIRECT_URL="http://127.0.0.1:53682/callback"
export OIDC_ADMIN_REDIRECT_URL="https://binerp.example.com/admin/api/oidc/callback"
export PROFILE_KEY_PATH="/var/lib/binerp/data/profile.key"
export CLIENT_UPDATE_FEED="https://api.github.com/repos/OWNER/REPO/releases/latest"
```

OIDC 客户端需要登记两个回调：

- Mac 登录：`http://127.0.0.1:53682/callback`
- 管理员绑定：`https://<控制面域名>/admin/api/oidc/callback`

身份提供方若只接受 HTTPS 回调，管理员绑定必须走正式 HTTPS 域名。Mac 客户端使用 loopback HTTP，这是 OIDC 原生应用规范允许的形式。

客户端更新源与平台资产由 `/api/client/config` 下发：`CLIENT_UPDATE_FEED` 留空时使用客户端构建期 `BINERP_UPDATE_FEED`；`CLIENT_UPDATE_ASSETS` 可用 JSON 覆盖默认的 macOS/Windows/Linux 资产映射；`CLIENT_UPDATE_ASSET_NAME` 仅保留给旧版 macOS 客户端；`CLIENT_MIN_VERSION` 可选，作为最低支持版本元数据下发（当前不强制阻断）。

### 初始化密钥与管理员

```bash
cd server

# 生成 profile Ed25519 签名私钥，输出对应公钥
./bin/bin-erp gen-profile-key /var/lib/binerp/data/profile.key

# 生成管理员 Argon2id 哈希
printf '%s\n' 'your-strong-password' | ./bin/bin-erp hash-password
```

把输出的哈希写入 `ADMIN_SEED_PASSWORD_HASH`。首次启动且 `admins` 为空时会创建种子管理员；首次登录强制改密。

> `PROFILE_KEY_PATH` 必须持久化并限制为 600。丢失后需要重新生成并重装所有 Helper，否则旧 Helper 会拒绝新 profile。

## 3. 启动

```bash
cd server
set -a
source /etc/binerp/binerp.env
set +a
./bin/bin-erp
```

管理端：`https://<控制面域名>/admin/`

首次进入：

1. 用种子管理员登录并修改密码。
2. 在“设置”中绑定 yufu OIDC 身份（可选，用于审计关联）。
3. 在“网络”中登记已部署的 EasyTier 网络：网络名、入口 peer、管理 SSH、CLI、CIDR、IP 池、就绪地址。
4. 未设置 `DEFAULT_NETWORK_ID` 时，新设备自动分配到第一个启用网络。

### 管理节点要求

控制面通过 SSH 执行每条网络的 `AdminCLI`，例如：

```text
/usr/local/bin/easytier-cli -p 127.0.0.1:15888
```

要求：

- `AdminSSH` 是控制面用户 `~/.ssh/config` 中可用的 Host 别名，已配置免密密钥和 known_hosts。
- EasyTier 管理节点已启用 Secure Mode，并以 credential 模式运行。
- 节点启动参数包含管理员公钥文件（`--credential-file`），能即时信任控制面新签发的 credential。
- `easytier-cli credential generate/revoke` 可用。
- 网络 admin 节点的 `group` 与控制台登记的一致。

控制面不保存 network_secret，也不会在 credential 签发失败时降级为共享密码。

### EasyTier 2.7 central credential API

完整的 central、gateway、proxy 与 BFF 关联教程见官网 [EasyTier 2.7 部署与配置](https://www.baiwu.gataccay.com/easytier/)。

已部署 EasyTier 2.7 `easytier-web` central mode 时，百务不再 SSH 到管理节点：

```bash
export EASYTIER_CENTRAL_URL=https://et-web.internal:11211
export EASYTIER_CENTRAL_USERNAME=binerp-service
export EASYTIER_CENTRAL_PASSWORD=...
```

- 三项必须同时配置；留空则使用 SSH。
- central 中必须存在与百务网络 `network_name` 同名的网络。
- 2.7 当前 credential API 不支持 ACL group；百务的 group 字段在该模式下不会下发。
- 2.7 会持有 credential/network secret；该服务应只监听管理网/回环，并通过 TLS/私有隧道暴露。
- 需要专用 easytier-web 服务账号；当前版本没有服务 Token，adapter 使用用户名/密码建立会话并自动重登录。
- 百务网络表中的 `admin_ssh/admin_cli` 在 central 模式下不再用于签发，但仍作为旧模式的兼容字段保留。

### 2.7 运行面

`deploy/` 提供 `binerp-et-web.service` 和 `binerp-et-proxy.service` 模板：

- `binerp-et-web`：central API 只监听 127.0.0.1:11211，网关/config-server 监听 11010；启用 `--gateway-relay-data`，为无法完成 P2P 的客户端提供中继。
- `binerp-et-proxy`：在管理节点运行 2.7 core，分配 `10.14.0.1/16`，连接本地 gateway。
- proxy 使用 API 生成的长期 credential（建议 90 天并纳入轮换）；credential 放在 600 权限的 EnvironmentFile。
- 2.7.1 central credential API 生成的 credential 固定 `allow_relay=false`；需要 relay 时由 central gateway 的 `--gateway-relay-data` 承担，不依赖 credential 中继权限。
- 11010 只能由一个进程监听；不要同时运行独立的 EasyTier node 和 `binerp-et-web`，否则 central 会因端口冲突反复退出。
- `network_secret`、credential secret 与 SQLite 数据库都位于 2.7 控制面，必须纳入加密备份和访问控制。
- BFF 与 2.7 API 应部署在同一管理网络；本地开发若通过 SSH 隧道访问，只把隧道用于管理 API，不进入 App profile。

## 4. 客户端安装

### macOS：安装 pkg

发布包由 GitHub Actions 在 `v*` tag 构建，包含 App、Helper、EasyTier core 和 LaunchDaemon。可从 [Releases](https://github.com/Bin-hy/baiwu/releases) 下载：

1. 从公开 Release 下载 `BinERP-macos-universal.pkg` 和 `.sha256`，校验后者。
2. 双击 pkg 或执行 `sudo installer -pkg BinERP-macos-universal.pkg -target /`，完成一次管理员授权。
3. 第一版未签名/未公证，被 Gatekeeper 拦截时右键“打开”，或在“系统设置 → 隐私与安全性”中允许。
4. 打开 App，登录页直接使用构建默认后端；普通员工无需配置服务地址、网络、peer、credential 或 core 路径。
5. OIDC 使用 macOS 系统应用内授权面板；登录成功后自动注册设备并连接。
6. 主窗口侧边栏包含首页、设备、账号、设置。关闭窗口不会退出 App，Dock 或菜单栏可重新打开。

安装包构建、CI 变量、升级与卸载见 [`mac/Packaging/README.md`](mac/Packaging/README.md)。

### Windows：安装 MSI

1. 从 [Releases](https://github.com/Bin-hy/baiwu/releases) 下载 `BAIWU-Windows-x64.msi` 或 `BAIWU-Windows-arm64.msi` 和对应 `.sha256`。
2. 用 PowerShell `Get-FileHash -Algorithm SHA256` 校验。
3. 双击 MSI，完成一次管理员授权；安装器会注册并启动 `BAIWUService`。
4. 打开百务，使用公司 OIDC 登录；托盘会显示连接状态。
5. Windows 安装包未做 Authenticode/EV 签名，SmartScreen 可能提示未知发布者。

Windows 的 Service、Wintun、日志和排障见 [`windows/README.md`](windows/README.md)。

### macOS：手动安装（开发）

1. 把 `百务.app` 拖入“应用程序”。
2. ad-hoc 应用首次打开会被 Gatekeeper 拦截：右键“打开”，或在“系统设置 → 隐私与安全性”中允许。
3. 安装 Helper（需要一次管理员授权）：

```bash
sudo ./mac/install-helper.sh \
  --server https://binerp.example.com \
  --core ./mac/build/easytier-core
```

`--core` 可省略，但目标路径 `/usr/local/libexec/binerp/easytier-core` 必须已存在。安装脚本会从控制面 `/api/profile/public-key` 获取 profile 公钥。

Apple Silicon 与 Intel 的 App/Helper 均为 universal 构建；`easytier-core` 需要自行提供对应架构版本。

卸载：

```bash
sudo ./mac/uninstall-helper.sh
```

会删除 LaunchDaemon、socket、Helper、配置和日志，不删除 App 与用户 Keychain。

### 更新

三端客户端启动后及每 24 小时从当前后端的 `/api/client/config` 获取更新源，并按平台/架构选择资产；发现新版本时在主窗口、设置和菜单栏/托盘提示。点击“下载更新”会下载安装包和对应 `.sha256`，校验通过后交给系统安装器：macOS 打开 Installer，Windows 启动 MSI 并保留 UAC，Linux 交给软件中心或包管理器。不会静默安装或自行提权。

macOS 和 Linux 安装完成后会检测到磁盘上的新版本并提示重启；Windows 在启动 MSI 前退出应用，重新打开即为新版本。升级保留后端地址、会话、设备身份、profile 信任和日志；Windows 只有显式完整卸载才清理配置与信任。选择“稍后”后同一版本本轮不再提示。

### 客户端行为

- 设备私钥：CryptoKit P-256，私钥只存 Keychain；设备 ID 由公钥哈希派生。
- profile：服务端 Ed25519 签名，Helper 校验签名、版本、设备 ID、到期时间。
- profile 信任：Helper 首次连接某个后端时获取并 pin 该后端的 profile 公钥；公钥变化必须显式重新信任，不静默覆盖。
- credential：只在内存与子进程环境 `ET_CREDENTIAL` 中使用，不写入 TOML、日志或磁盘。
- 路由：只导入 EasyTier 网络路由，不接管默认路由，不修改系统 DNS。
- 管理员禁用、撤销、切换网络、清空 credential 或修改 IP 后，客户端在下一次 10 秒状态轮询时停止隧道并提示，不自动重连。
- Helper 仅允许控制台登录用户、root 与 admin 组本地用户连接，socket 为 `root:staff 660`。
- 主窗口支持原生全屏、窗口缩放和单窗口模式；设置页内嵌在主窗口中。
- Helper 的 EasyTier core 使用 `127.0.0.1:13020`（listener）和 `127.0.0.1:15889`（RPC），避免与机器上其他 EasyTier 实例冲突。
- 设置中的“自建部署”可切换后端；切换会清除会话、停止隧道并重新登录。
- ad-hoc 重新构建后，macOS 可能要求重新授权 Keychain 中的会话/设备密钥。

## 5. 官网

官网是独立的 Astro 静态项目，部署目标为 Cloudflare Pages 的 `www.baiwu.gataccay.com`：

```bash
cd site
npm ci
npm run check
npm run build
```

Cloudflare Pages 的 Root directory 填 `site`，Build command 填 `npm ci && npm run build`，输出目录 `dist`。详细步骤见 `site/README.md`。官网不依赖控制面运行时，也不会修改 `baiwu.gataccay.com` 后端。

## 6. 部署

### Docker Compose（推荐）

每次 `v*` 发布都会推送后端镜像：

```text
ghcr.io/bin-hy/baiwu:v0.6.0
ghcr.io/bin-hy/baiwu:latest
```

```bash
cd deploy
cp binerp.container.env.example binerp.container.env
chmod 600 binerp.container.env

docker compose run --rm binerp gen-profile-key /data/profile.key
printf '%s\n' 'your-strong-password' | \
  docker compose run --rm -T binerp hash-password

docker compose pull
docker compose up -d
curl -fsS http://127.0.0.1:8080/healthz
```

容器以非 root 用户运行，`/data` 保存 SQLite 和 profile 私钥，只监听 `127.0.0.1:8080`；TLS 由 Nginx/Caddy 终止。详细说明、GHCR 可见性和备份方式见 [`deploy/README.md`](deploy/README.md)。

运行时密钥只配置在服务器的 `deploy/binerp.container.env`，不要放进 GitHub Actions 或镜像。

### systemd（不用容器）

`deploy/` 提供：

- `binerp.env.example`：完整环境变量说明
- `binerp.service`：systemd 单元
- `nginx.conf.example`：TLS 反向代理

部署要点：

```bash
sudo install -d -m 750 -o binerp -g binerp /var/lib/binerp/data
sudo install -m 600 -o binerp -g binerp binerp.env /etc/binerp/binerp.env
sudo install -m 755 bin-erp /usr/local/bin/bin-erp
sudo systemctl daemon-reload
sudo systemctl enable --now binerp
```

SSH 身份放在服务用户 home：

```text
/var/lib/binerp/.ssh/config
/var/lib/binerp/.ssh/id_ed25519
/var/lib/binerp/.ssh/known_hosts
```

权限 600/700。反向代理终止 TLS，控制面只监听 `127.0.0.1:8080`。

### 发布与 GitHub Actions

在仓库 `Settings → Environments` 创建 `production` 环境，添加 Environment variable：

- `BINERP_BASE_URL`：macOS 客户端默认后端，必须是 `https://`
- `BINERP_UPDATE_FEED`：可选，默认当前仓库 latest Release API

后端运行时的 OIDC、数据库和 EasyTier central 凭据属于服务器配置，不要放进 GitHub Actions。

发布前编写 `.github/release-notes/v<version>.md`，然后推送 tag：

```bash
git tag v0.6.0
git push origin v0.6.0
```

workflow 会同时构建后端多架构镜像、macOS pkg、Windows MSI 和 Linux deb，全部成功后创建 GitHub Release；Release notes 从版本文件读取。

## 7. 备份与恢复

业务数据在 SQLite（WAL）与 profile 私钥中。credential secret 不在数据库中。

备份：

```bash
sqlite3 /var/lib/binerp/data/binerp.db ".backup '/backup/binerp-$(date +%F).db'"
install -m 600 /var/lib/binerp/data/profile.key /backup/profile.key
```

恢复：

```bash
sudo systemctl stop binerp
cp /backup/binerp-YYYY-MM-DD.db /var/lib/binerp/data/binerp.db
rm -f /var/lib/binerp/data/binerp.db-wal /var/lib/binerp/data/binerp.db-shm
cp /backup/profile.key /var/lib/binerp/data/profile.key
sudo chown binerp:binerp /var/lib/binerp/data/binerp.db /var/lib/binerp/data/profile.key
sudo chmod 600 /var/lib/binerp/data/profile.key
sudo systemctl start binerp
```

恢复后，数据库中记录的 credential 与实际 EasyTier 节点可能短暂不一致；设备下次连接会签发新 credential 并撤销旧记录。需要立即清理时，在管理端对设备执行“轮换”。

## 8. 测试

```bash
cd server
go test ./...
go vet ./...

cd ../web
npm run check
npm run build

cd ../mac/Helper
go test ./...

cd ../../site
npm run check
npm run build

cd ..
docker build -t binerp-backend:test .
```

服务端集成测试覆盖：管理员登录/CSRF、网络校验、Mac 设备注册与签名 profile、设备禁用、OIDC 绑定回调、静态资源 SPA 回退。

## 9. 已知限制

- Secure Mode 的 group ACL 在 EasyTier 上游仍存在数据包身份可伪造问题（issue #2893），本轮只依赖设备 credential 与网络隔离，不把 group 当强 ACL。
- 管理员本地密码仍是主登录方式；OIDC 仅用于身份绑定与审计。
- 凭据在每次连接时轮换，profile 有效期 1 小时；不做后台定时轮换。
- 不做管理员 CRUD、角色、TOTP、自动审批。
- 不做 Network Extension；Helper 需要 root LaunchDaemon 和一次安装授权。
- 不做 Developer ID/公证；正式外部分发前需要签名与公证。ad-hoc 重新构建后，macOS 可能要求重新授权 Keychain 设备密钥。
- 不做 HA、多实例、Postgres、Redis。
- Windows 核心客户端已随 v0.6.0 发布 MSI；真实 Windows 登录与跨平台隧道仍需真机验收。
- Linux 一期只支持 Ubuntu 22.04/24.04 的 deb；已完成容器/CI 构建与安装 smoke，真实桌面登录与隧道仍需企业内验收。不在 apt 仓库分发；应用内可检查并下载 deb，交给系统软件中心安装。不做无头 CLI 或 Fedora/RHEL 包。GNOME 托盘依赖 AppIndicator 扩展，缺失时以主窗口为准。
