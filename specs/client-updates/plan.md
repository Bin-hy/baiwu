# 百务三端客户端更新一致性 Plan

## 架构概览

```
后端 /api/client/config（公开）
        │  update_feed + update_assets[platform-arch] + 旧 update_asset_name
        ▼
各端 Update 模块（macOS Swift / Windows Rust / Linux Rust）
  源解析 → 24h 节流 → 查 Release → 版本比较 → 选资产
  → 下载 → SHA-256 校验 → 交系统安装器 → 重启感知
        │
        ▼
安装/打包层：pkg / MSI / deb
  覆盖安装、保留状态、单一实例、版本由 tag 注入
        │
        ▼
UI：设置页“更新”卡片 + 主界面提示条
```

更新能力由四层组成：

1. **控制面配置**：后端公开接口下发更新源和平台资产映射，不包含任何密钥或用户身份。
2. **客户端更新模块**：三端行为一致，负责检查、比较、下载、校验、安装交接和重启感知。
3. **安装器与打包**：保证升级覆盖同一安装位置、保留用户状态、不产生第二份应用。
4. **发布 CI**：把 tag 版本注入三端产物，并校验安装包元数据一致。

## 核心数据结构

### 后端配置

`server/internal/config/config.go` 增加：

```go
ClientUpdateAssets map[string]string
```

默认映射：

```go
map[string]string{
    "macos":         "BinERP-macos-universal.pkg",
    "windows-x64":   "BAIWU-Windows-x64.msi",
    "windows-arm64": "BAIWU-Windows-arm64.msi",
    "linux-x64":     "BAIWU-Linux-x64.deb",
    "linux-arm64":   "BAIWU-Linux-arm64.deb",
}
```

可用 `CLIENT_UPDATE_ASSETS`（JSON 对象）覆盖或补充。解析失败视为启动错误，避免带病下发。

### 公开配置响应

`GET /api/client/config`：

```json
{
  "product_name": "百务",
  "update_feed": "https://api.github.com/repos/Bin-hy/baiwu/releases/latest",
  "update_asset_name": "BinERP-macos-universal.pkg",
  "update_assets": {
    "macos": "BinERP-macos-universal.pkg",
    "windows-x64": "BAIWU-Windows-x64.msi",
    "windows-arm64": "BAIWU-Windows-arm64.msi",
    "linux-x64": "BAIWU-Linux-x64.deb",
    "linux-arm64": "BAIWU-Linux-arm64.deb"
  },
  "minimum_supported_version": ""
}
```

`update_asset_name` 永远等于 macOS 资产，供旧客户端使用。

### macOS

`ClientRuntimeConfig` 增加：

```swift
let updateAssets: [String: String]?
```

`UpdateInfo` 增加：

```swift
let checksumURL: URL?
```

`AppModel` 增加：

```swift
@Published var installedUpdateVersion: String?
```

### Windows / Linux Rust

```rust
#[derive(Deserialize)]
struct ClientConfig {
    update_feed: Option<String>,
    update_asset_name: Option<String>,
    update_assets: Option<HashMap<String, String>>,
}

#[derive(Deserialize)]
struct GitHubRelease {
    tag_name: String,
    html_url: String,
    body: Option<String>,
    assets: Vec<GitHubAsset>,
}

#[derive(Deserialize)]
struct GitHubAsset {
    name: String,
    browser_download_url: String,
}

#[derive(Serialize, Clone)]
pub struct UpdateView {
    pub current_version: String,
    pub latest_version: String,
    pub notes: Option<String>,
    pub release_url: Option<String>,
}
```

更新状态文件（用户配置目录下 `update.json`）：

```json
{
  "last_checked": 1760000000,
  "skipped_version": "0.6.0"
}
```

Tauri 运行时状态：

```rust
struct UpdateRuntime {
    latest: Mutex<Option<UpdateInfo>>,
    checking: Mutex<bool>,
    downloading: Mutex<bool>,
}

struct UpdateInfo {
    version: String,
    asset_name: String,
    download_url: String,
    checksum_url: String,
    notes: Option<String>,
    release_url: Option<String>,
}
```

## 核心接口

### macOS `UpdateService`

```swift
static func fetchClientConfig(baseURL: String) async -> ClientRuntimeConfig?
static func checkLatest(feed: String, assetName: String, checksumName: String) async -> UpdateInfo?
static func verifySHA256(data: Data, expected: String) -> Bool
static func isNewer(_ candidate: String, than current: String) -> Bool
```

- `checkLatest` 先找资产名，再找 `<assetName>.sha256`；找不到校验资产时返回 nil，由调用方按“更新源异常”处理。
- `verifySHA256` 使用 CryptoKit，十六进制比较忽略大小写。

### macOS `AppModel`

```swift
func checkInstalledVersion()
func relaunch()
```

- `checkInstalledVersion` 只在当前 bundle 路径等于 `/Applications/百务.app` 时读取该 bundle 的 `CFBundleShortVersionString`。
- 发现安装版版本高于运行版本时设置 `installedUpdateVersion`；相等或更低时清空。
- `relaunch` 打开 `/Applications/百务.app` 后退出当前进程。

### Tauri 命令（Windows / Linux）

```rust
#[tauri::command] fn app_version(app: tauri::AppHandle) -> String
#[tauri::command] async fn check_update(force: bool) -> Result<Option<UpdateView>, ErrorView>
#[tauri::command] fn skip_update(version: String) -> Result<(), ErrorView>
#[tauri::command] async fn download_update() -> Result<String, ErrorView>
#[tauri::command] fn install_update(app: tauri::AppHandle, path: String) -> Result<(), ErrorView>
#[tauri::command] fn installed_update_version() -> Option<String>
```

- `app_version` 返回 `app.package_info().version.to_string()`。
- `check_update(force=false)` 受 24h 节流；`force=true` 忽略节流但保留跳过版本判断。
- `download_update` 重新使用已缓存的 `UpdateInfo`，校验失败返回错误码 `checksum_mismatch`。
- `install_update` 只接受位于下载目录、扩展名匹配当前平台安装包的路径。
- `installed_update_version` 仅 Linux 实现；Windows 返回 `None`。

### Windows 服务卸载

```go
func uninstallService(keepData bool) error
```

- `--uninstall`：完整卸载，删除服务并清理 `%ProgramData%\BAIWU`。
- `--uninstall --keep-data`：升级卸载，只删除服务，保留配置、信任和日志。

## 模块设计

### 后端配置模块

**职责：** 下发更新源与平台资产，保持旧客户端兼容。

**修改点：**

- `config.go`：新增 `ClientUpdateAssets`、默认映射、`CLIENT_UPDATE_ASSETS` JSON 解析。
- `client_config.go`：响应增加 `update_assets`，`update_asset_name` 取 `macos` 资产。
- 测试：默认五平台键齐全；覆盖配置生效；`update_asset_name` 与 `macos` 一致。

**依赖：** 无新增。

### macOS 更新模块

**职责：** 检查、下载、校验、打开 Installer、检测安装版版本并重启。

**修改点：**

- `UpdateService`：解析 `update_assets`；资产键 `macos`；查找 `.sha256` 资产；SHA-256 校验。
- `AppModel.downloadUpdate`：下载 pkg 和校验文件，校验通过后移动到 Downloads，再打开 Installer；失败时设置可读错误，不启动安装器。
- `AppModel.checkInstalledVersion`：60 秒节流，在定时器 tick 和应用回到前台时调用。
- `AppModel.relaunch`：打开安装版并退出。
- UI：`HomeView` 增加“已更新到 vX，重启应用”；`SettingsView` 增加重启按钮和安装版版本提示。

**依赖：** CryptoKit（`build.sh` 增加 `-framework CryptoKit`）。

### macOS 安装层

**职责：** 覆盖升级、清理历史 bundle、刷新应用索引。

**修改点：**

- `preinstall`：在现有清理后追加 `rm -rf "/Applications/BAIWU.app"`；保留 `BinERP.app` 清理；不删除 `百务.app`。
- `postinstall`：调用 LaunchServices 注册工具刷新 `/Applications/百务.app`，失败不影响安装退出码。
- `build-pkg.sh`：版本注入逻辑保持不变，新增 CI 版本校验步骤在 workflow 中完成。

### Windows 更新模块

**职责：** 与 macOS 行为对齐的检查、下载、校验、安装交接。

**修改点：**

- 新增 `update.rs`：
  - `platform_asset_key()`：`windows-x64` / `windows-arm64`。
  - `fetch_config(backend)`：公开配置，10 秒超时。
  - `check_latest(feed, asset_name)`：解析 Release，生成下载和校验 URL。
  - `is_newer()`：数值段比较。
  - 状态文件读写：`last_checked`、`skipped_version`。
  - `download()`：HTTPS 下载安装包和 `.sha256`，校验后写入下载目录；同名文件加时间戳后缀。
  - `install()`：`msiexec /i <path>` 启动交互安装器，然后 `app.exit(0)`。
- `lib.rs`：注册 `update` 模块、`UpdateRuntime`、六个命令。
- `App.vue`：应用版本、更新提示条、设置页更新卡片、下载中/错误状态。

**依赖：** 复用现有 `reqwest`、`sha2`、`hex`、`dirs`、`chrono`、`serde`；不新增依赖。

### Windows 安装层

**职责：** 保证升级保留数据、单一产品记录。

**修改点：**

- `install_windows.go`：`uninstallService(keepData bool)`；默认保留数据，只有显式 `--purge-data` 才删除 ProgramData。
- `main_windows.go`：解析 `--uninstall --keep-data` 与 `--uninstall --purge-data`。
- `install_windows_test.go`：新增数据删除策略测试。
- `main.wxs`：
  - 完整卸载动作使用 `--uninstall --purge-data`，条件 `REMOVE~="ALL" AND NOT UPGRADINGPRODUCTCODE`。
  - 升级卸载动作使用 `--uninstall --keep-data`，条件 `REMOVE~="ALL" AND UPGRADINGPRODUCTCODE`。
  - 从旧版 MSI 升级时，安装器在 `RemoveExistingProducts` 前备份 `%ProgramData%\BAIWU`，在启动新服务前恢复，覆盖旧卸载程序仍会删数据的跨版本场景。
  - 两个卸载动作都在 `RemoveFiles` 前执行。
- `build.ps1`：新增 `-Version` 参数或读取 `BINERP_VERSION`，通过 `--config '{"version":"..."}'` 注入；传递 `BINERP_UPDATE_FEED`。
- `release.yml` / `windows.yml`：传入版本与更新源环境变量。

### Linux 更新模块

**职责：** 与 Windows 相同的更新流程，安装交接改为 deb。

**修改点：**

- 新增 `update.rs`：与 Windows 结构一致，资产键 `linux-x64` / `linux-arm64`。
- `install()`：优先 `xdg-open <deb>`；失败则打开下载目录并返回可读提示。
- `installed_update_version()`：执行 `dpkg-query -W -f=${Version} baiwu`，失败返回 None。
- `lib.rs`：注册命令和状态。
- `App.vue`：与 Windows 相同的更新 UI，增加“重启应用”按钮调用 Tauri restart。
- `build.sh`：移除 `BINERP_VERSION` 与 `tauri.conf.json` 必须相等的限制；通过 `--config` 注入版本；传递 `BINERP_UPDATE_FEED`。
- deb 脚本：保持现有 prerm/postinst 行为，升级保留 `/var/lib/baiwu`。

### 发布与 CI

**职责：** 版本注入、产物校验、升级冒烟。

**修改点：**

- `release.yml`：
  - Windows/Linux 构建步骤传入 `BINERP_VERSION` 和 `BINERP_UPDATE_FEED`。
  - macOS 构建后展开 pkg 读取 `PackageInfo` 版本，与 tag 比较。
  - Windows 构建后通过 WindowsInstaller COM 查询 MSI `ProductVersion`。
  - Linux 构建后使用 `dpkg-deb -f` 读取 `Version`。
  - Windows smoke 增加“升级保留数据”：安装后写标记文件，重装 MSI，标记仍存在。
- `windows.yml`：CI 构建也传入当前版本，避免 CLI 覆盖后行为与发布不一致。
- 文档：更新 `README.md`、`CHANGELOG.md`、三端 README 和 `mac/Packaging/README.md` 的升级说明。

## 模块交互

**检查更新**

1. 客户端启动或用户手动触发。
2. 读取当前后端地址。
3. 自动检查先判断 24h 节流；手动检查跳过节流。
4. 请求后端公开配置；失败则使用构建期更新源。
5. 请求 Release；按平台键选择资产。
6. 比较版本；不高于当前版本则清空更新提示。
7. 若该版本已被用户跳过，则不提示。
8. 结果写入 UI 和运行时状态。

**macOS 升级**

1. 用户点击下载。
2. 下载 pkg 和 `.sha256`。
3. 校验通过后移动到下载目录。
4. 打开 Installer。
5. 用户完成安装；App 继续运行旧进程。
6. 定时检测到 `/Applications/百务.app` 版本高于运行版本。
7. 显示“已更新，重启应用”。
8. 用户点击重启；App 打开安装版并退出当前进程。

**Windows 升级**

1. 用户点击下载。
2. 下载 MSI 和 `.sha256`，校验通过。
3. 启动 `msiexec /i`，应用退出。
4. MSI 停止旧服务、以保留数据方式卸载旧产品、安装新产品、启动新服务。
5. 用户从开始菜单重新打开，即为新版本；信任和配置保留。

**Linux 升级**

1. 用户点击下载。
2. 下载 deb 和 `.sha256`，校验通过。
3. 交给软件中心或包管理器，保留管理员确认。
4. dpkg 执行 prerm 停服务、替换文件、postinst 重启服务。
5. 客户端通过 `dpkg-query` 检测到新版本，提示重启。
6. 用户点击重启，Tauri 重新启动进程。

**失败路径**

- 自动检查：任何网络/解析/资产缺失错误都静默，保留旧状态。
- 手动检查：显示可读错误和重试入口。
- 下载/校验：失败不进入安装，可重试。
- 更新源完全缺失：更新入口禁用或隐藏，登录/连接不受影响。

## 文件组织

```
server/
  internal/config/config.go              — update_assets 配置、默认值、JSON 覆盖
  internal/httpapi/client_config.go      — 响应增加 update_assets
  internal/httpapi/client_config_test.go — 映射与兼容性测试

mac/App/Sources/
  UpdateService.swift                    — 平台资产、校验文件、SHA-256
  AppModel.swift                         — 下载校验、安装版版本检测、重启
  AppConfig.swift                        — macOS 资产键
  Views/HomeView.swift                   — 重启提示条
  Views/SettingsView.swift               — 更新卡片与重启按钮
mac/Packaging/scripts/preinstall         — 历史 bundle 清理
mac/Packaging/scripts/postinstall        — LaunchServices 刷新
mac/build.sh                             — 增加 CryptoKit 链接
mac/Packaging/README.md                  — 升级说明

windows/
  service/install_windows.go             — keep-data 卸载
  service/main_windows.go                — --keep-data 参数
  service/install_windows_test.go        — 数据保留测试
  installer/main.wxs                     — 升级/完整卸载动作拆分
  build.ps1                              — 版本与更新源注入
  ui/src-tauri/src/update.rs             — 更新模块与测试
  ui/src-tauri/src/lib.rs                — 命令注册
  ui/src/App.vue                         — 更新 UI
  README.md                              — 更新说明

linux/
  ui/src-tauri/src/update.rs             — 更新模块与测试
  ui/src-tauri/src/lib.rs                — 命令注册
  ui/src/App.vue                         — 更新 UI
  build.sh                               — 版本与更新源注入
  README.md                              — 更新说明

.github/workflows/release.yml            — 版本校验、升级冒烟
.github/workflows/windows.yml            — 版本注入构建
README.md / CHANGELOG.md                 — 更新能力文档
```

## 技术决策

| 决策点 | 选择 | 理由 |
|---|---|---|
| 更新框架 | 继续自研 GitHub Release 检查 | 现有 pkg/MSI/deb 不适配 Sparkle/Tauri updater；不引入新体系 |
| 资产下发 | 后端返回平台映射 + 保留旧字段 | 三端零配置复用；旧版 macOS 不受影响 |
| 完整性校验 | 使用 Release 自带 `.sha256` 资产 | CI 已产出校验文件，不需要新增发布物 |
| 版本注入 | Tauri `--config` 覆盖 `version`，macOS 改 Info.plist | Tauri 运行时版本和 MSI/deb 元数据都取自该字段；单一来源 |
| Windows 升级保数据 | 卸载默认保留、`--purge-data` 才清理；WiX 按 `UPGRADINGPRODUCTCODE` 区分；旧版 MSI 升级时备份/恢复 ProgramData | 覆盖旧卸载程序仍会删数据的跨版本场景，显式卸载才清理 |
| Mac 重启检测 | 只在运行 `/Applications/百务.app` 时比较磁盘版本 | 开发目录构建产物不触发；直接解决本次误判场景 |
| Linux 重启检测 | `dpkg-query` 读取已安装版本 | 版本权威来源是包管理器 |
| Windows 安装时序 | 启动 msiexec 后退出应用 | 避免 Program Files 文件被占用 |
| 更新状态存储 | 用户配置目录独立 JSON / UserDefaults | 切换后端不会清掉节流和跳过记录 |
| Windows/Linux 代码 | 各自实现一份更新模块 | 仓库不是 Cargo workspace，不为此引入共享 crate |

## Spec 覆盖

| 需求 | 承载模块 |
|---|---|
| F1 检查/节流 | 三端 Update 模块 + 状态文件 |
| F2 提示/跳过 | 三端 Update 模块 + UI |
| F3 平台资产 | 后端 `update_assets` + 三端资产键 |
| F4 下载校验 | 三端 Update 模块 |
| F5 安装引导 | Mac Installer / Windows msiexec / Linux 软件中心 |
| F6 重启感知 | Mac 安装版检测 / Linux dpkg-query / Windows 退出安装 |
| F7 覆盖与单一实例 | pkg preinstall、MSI MajorUpgrade、deb 固定包名 |
| F8 状态保留 | Windows keep-data、Mac/Linux 现有保留路径 |
| F9 版本一致 | build 脚本注入 + CI 校验 |
| F10 后端配置 | 后端配置模块 + 三端回退逻辑 |
