# 百务三端客户端更新一致性 Tasks

> 本机是 macOS。Go、Swift、Vite、YAML 可本地验证；Windows/Linux 的 Rust 与安装器构建以 GitHub Actions 为准。

## 文件清单

| 操作 | 文件 | 职责 |
|---|---|---|
| 修改 | `server/internal/config/config.go` | 平台资产映射配置 |
| 修改 | `server/internal/httpapi/client_config.go` | 下发 `update_assets` |
| 修改 | `server/internal/httpapi/client_config_test.go` | 兼容与映射测试 |
| 修改 | `mac/App/Sources/UpdateService.swift` | 资产选择、校验文件、SHA-256 |
| 修改 | `mac/App/Sources/AppModel.swift` | 下载校验、安装版检测、重启 |
| 修改 | `mac/App/Sources/AppDelegate.swift` | 回到前台触发检测 |
| 修改 | `mac/App/Sources/Views/HomeView.swift` | 重启提示条 |
| 修改 | `mac/App/Sources/Views/SettingsView.swift` | 更新卡片与重启 |
| 修改 | `mac/build.sh` | 链接 CryptoKit |
| 修改 | `mac/Packaging/scripts/preinstall` | 历史 bundle 清理 |
| 修改 | `mac/Packaging/scripts/postinstall` | LaunchServices 刷新 |
| 修改 | `windows/service/install_windows.go` | keep-data 卸载 |
| 修改 | `windows/service/main_windows.go` | 解析 `--keep-data` |
| 新建 | `windows/service/uninstall_policy.go` | 数据保留策略 |
| 新建 | `windows/service/uninstall_policy_test.go` | 策略测试 |
| 修改 | `windows/installer/main.wxs` | 升级专用卸载动作 |
| 修改 | `windows/build.ps1` | 版本/更新源注入 |
| 新建 | `windows/ui/src-tauri/src/update.rs` | 更新模块 |
| 修改 | `windows/ui/src-tauri/src/lib.rs` | 命令注册 |
| 修改 | `windows/ui/src/App.vue` | 更新 UI |
| 新建 | `linux/ui/src-tauri/src/update.rs` | 更新模块 |
| 修改 | `linux/ui/src-tauri/src/lib.rs` | 命令注册 |
| 修改 | `linux/ui/src/App.vue` | 更新 UI |
| 修改 | `linux/build.sh` | 版本/更新源注入 |
| 修改 | `.github/workflows/release.yml` | 版本校验与升级冒烟 |
| 修改 | `.github/workflows/windows.yml` | 版本注入构建 |
| 修改 | `README.md`、`CHANGELOG.md`、`mac/Packaging/README.md`、`windows/README.md`、`linux/README.md` | 文档 |

## T1 后端资产配置

**文件：** `server/internal/config/config.go`
**依赖：** 无

**步骤：**

1. 在 `Config` 增加 `ClientUpdateAssets map[string]string`。
2. 新增默认映射：`macos`、`windows-x64`、`windows-arm64`、`linux-x64`、`linux-arm64` 对应现有发布资产名。
3. 在 `Load` 中先放入默认映射；若 `CLIENT_UPDATE_ASSETS` 非空，解析 JSON 并合并覆盖。
4. 非法 JSON 返回启动错误；空白值忽略。

**验证：** `cd server && go build ./...` 通过。

## T2 后端响应与测试

**文件：** `server/internal/httpapi/client_config.go`、`server/internal/httpapi/client_config_test.go`
**依赖：** T1

**步骤：**

1. 响应增加 `update_assets`，值为配置映射的副本。
2. `update_asset_name` 取 `macos` 资产；缺失时回退配置字段，再回退 `BinERP-macos-universal.pkg`。
3. 测试默认映射包含五个平台键；`update_asset_name` 等于 `update_assets.macos`。
4. 增加自定义映射的测试，确认覆盖生效。

**验证：** `cd server && go test ./internal/config ./internal/httpapi` 通过。

## T3 Mac 更新服务

**文件：** `mac/App/Sources/UpdateService.swift`
**依赖：** 无

**步骤：**

1. `ClientRuntimeConfig` 增加 `updateAssets: [String: String]?`，解码键 `update_assets`。
2. 增加资产选择方法：优先 `updateAssets["macos"]`，回退 `updateAssetName`，再回退 `AppConfig.updateAssetName`。
3. `checkLatest` 增加校验资产名参数；在 Release 资产中查找 `<assetName>.sha256`，写入 `UpdateInfo.checksumURL`。
4. 增加 `verifySHA256(data:expected:)`，使用 CryptoKit，忽略大小写比较十六进制。

**验证：** `BINERP_VERSION=0.6.0 mac/build.sh` 编译通过。

## T4 Mac 下载校验

**文件：** `mac/App/Sources/AppModel.swift`
**依赖：** T3

**步骤：**

1. `checkForUpdates` 传递 macOS 资产名和校验资产名。
2. `downloadUpdate` 先下载 `.sha256`，取第一段十六进制。
3. 下载 pkg 后调用 `verifySHA256`；不匹配或下载不完整时设置 `updateError`，不打开 Installer。
4. 校验通过后移动到下载目录，保留同名文件避让逻辑，再打开 Installer。

**验证：** `BINERP_VERSION=0.6.0 mac/build.sh` 编译通过。

## T5 Mac 重启感知

**文件：** `mac/App/Sources/AppModel.swift`、`mac/App/Sources/AppDelegate.swift`、`mac/build.sh`
**依赖：** T3

**步骤：**

1. 增加安装目录常量 `/Applications/百务.app` 和 `installedUpdateVersion` 发布属性。
2. `checkInstalledVersion` 仅在当前 bundle 路径等于安装目录时执行；读取安装版 `CFBundleShortVersionString`。
3. 安装版版本高于运行版本时设置 `installedUpdateVersion`，否则清空。
4. 在定时器每 30 tick（约 60 秒）调用一次。
5. `AppDelegate.applicationDidBecomeActive` 调用 `AppModel.shared.checkInstalledVersion()`。
6. 增加 `relaunch()`：打开安装版后终止当前进程。
7. `build.sh` 的 swiftc 增加 `-framework CryptoKit`。

**验证：** `BINERP_VERSION=0.6.0 mac/build.sh` 通过；`plutil -p mac/build/百务.app/Contents/Info.plist | grep CFBundleShortVersionString` 输出 `0.6.0`。

## T6 Mac 更新 UI

**文件：** `mac/App/Sources/Views/HomeView.swift`、`mac/App/Sources/Views/SettingsView.swift`
**依赖：** T5

**步骤：**

1. 主界面在存在 `installedUpdateVersion` 时显示“已更新到 vX，重启应用”，按钮调用 `relaunch()`。
2. 设置页更新卡片显示当前版本、最新版本、发布说明，以及下载/稍后。
3. 存在 `installedUpdateVersion` 时在设置页增加重启按钮。
4. 保留现有检查更新按钮和错误展示。

**验证：** `BINERP_VERSION=0.6.0 mac/build.sh` 编译通过。

## T7 Mac 安装脚本

**文件：** `mac/Packaging/scripts/preinstall`、`mac/Packaging/scripts/postinstall`
**依赖：** 无

**步骤：**

1. preinstall 保留停止 Helper 和清理 `BinERP.app`，追加清理 `/Applications/BAIWU.app`；不删除 `/Applications/百务.app`。
2. postinstall 在 socket 检查前调用 LaunchServices 注册工具刷新 `/Applications/百务.app`，失败忽略。
3. 确保两个脚本仍以非零退出表示安装失败的位置不变。

**验证：**

```bash
bash -n mac/Packaging/scripts/preinstall mac/Packaging/scripts/postinstall
BINERP_CORE=/bin/true BINERP_VERSION=0.6.0 ./mac/Packaging/build-pkg.sh
pkgutil --expand mac/build/BinERP-macos-universal.pkg /tmp/baiwu-pkg
grep -n "BAIWU.app\|lsregister" /tmp/baiwu-pkg/Scripts/preinstall /tmp/baiwu-pkg/Scripts/postinstall
```

## T8 Windows 保留数据卸载

**文件：** `windows/service/install_windows.go`、`windows/service/main_windows.go`
**依赖：** 无

**步骤：**

1. `uninstallService` 改为接收 `keepData bool`；默认保留数据，只有显式 `--purge-data` 时删除 `%ProgramData%\BAIWU`。
2. `main` 解析 `--uninstall` 后的 `--keep-data`/`--purge-data` 参数并传入。
3. 保持删除服务、停止服务的顺序不变。

**验证：** `cd windows/service && GOOS=windows GOARCH=amd64 go build ./...` 通过。

## T9 Windows 卸载策略测试

**文件：** `windows/service/uninstall_policy.go`、`windows/service/uninstall_policy_test.go`
**依赖：** T8

**步骤：**

1. 新建无 build tag 的策略文件，提供 `uninstallKeepsData(args []string) bool` 和 `shouldRemoveProgramData(keepData bool) bool`。
2. Windows 入口使用该策略，避免平台相关逻辑难以测试。
3. 测试 `--keep-data` 识别、默认删除、保留时不删除。

**验证：** `cd windows/service && go test ./...` 通过。

## T10 WiX 升级动作

**文件：** `windows/installer/main.wxs`
**依赖：** T8

**步骤：**

1. 现有 `RemoveBaiwuService` 命令改为 `--uninstall --purge-data`，条件为 `REMOVE~="ALL" AND NOT UPGRADINGPRODUCTCODE`。
2. 新增 `RemoveBaiwuServiceKeepData`，命令为 `--uninstall --keep-data`，条件 `REMOVE~="ALL" AND UPGRADINGPRODUCTCODE`。
3. 新增 `BackupBaiwuData` 在 `RemoveExistingProducts` 前备份 ProgramData，`RestoreBaiwuData` 在启动新服务前恢复，覆盖旧版 MSI 升级。
4. 保留 `MajorUpgrade` 和固定 UpgradeCode。

**验证：** `xmllint --noout windows/installer/main.wxs`；CI `windows.yml` 构建与安装/卸载 smoke 通过。

## T11 Windows 版本注入

**文件：** `windows/build.ps1`
**依赖：** 无

**步骤：**

1. 增加 `-Version` 参数，默认读 `BINERP_VERSION`，再回退 `tauri.conf.json` 的 `version`。
2. 构造 `--config` JSON 覆盖 `version`，传给 `npm run tauri build`。
3. 构建前确保 `BINERP_UPDATE_FEED` 传给 Tauri 编译环境。
4. 保持 MSI 复制与 SHA-256 产物逻辑不变。

**验证：** CI `windows.yml` 构建通过，MSI 版本等于输入的 `BINERP_VERSION`。

## T12 Windows 更新核心

**文件：** `windows/ui/src-tauri/src/update.rs`
**依赖：** 无

**步骤：**

1. 定义配置、Release、资产、更新视图、运行时状态结构。
2. 实现 `platform_asset_key`、`is_newer`、`parse_checksum` 和 Release 资产选择。
3. 实现配置读取：后端公开配置优先，`option_env!("BINERP_UPDATE_FEED")` 回退。
4. 实现节流与跳过状态文件读写（用户配置目录 `BAIWU/update.json`）。
5. 为版本比较、资产键、校验值解析添加单元测试。

**验证：** `cd windows/ui/src-tauri && cargo fmt --check`；CI `windows.yml` 的 `cargo test` 通过。

## T13 Windows 下载与安装命令

**文件：** `windows/ui/src-tauri/src/update.rs`
**依赖：** T12

**步骤：**

1. `download_update` 复用缓存的最新版本信息，下载安装包和 `.sha256`。
2. 校验 SHA-256；失败返回 `checksum_mismatch`，不写最终文件。
3. 下载目录同名文件追加时间戳后缀。
4. `install_update` 启动 `msiexec /i <path>`，随后 `app.exit(0)`。
5. 封装 `app_version`、`check_update`、`skip_update` 命令。

**验证：** CI `windows.yml` 的 `cargo test` 与构建通过。

## T14 Windows 命令注册

**文件：** `windows/ui/src-tauri/src/lib.rs`
**依赖：** T13

**步骤：**

1. 增加 `mod update;`。
2. 在 `setup` 中管理 `UpdateRuntime`。
3. 在 `invoke_handler` 注册 `app_version`、`check_update`、`skip_update`、`download_update`、`install_update`、`installed_update_version`。

**验证：** CI `windows.yml` 构建通过。

## T15 Windows 更新 UI

**文件：** `windows/ui/src/App.vue`
**依赖：** T14

**步骤：**

1. 增加应用版本、更新信息、下载/错误状态。
2. 启动时读取应用版本并执行一次 `check_update(false)`。
3. 主界面显示可用的更新提示条。
4. 设置页增加“更新”卡片：当前版本、最新版本、发布说明、检查更新、下载、稍后。
5. 下载中禁用重复点击，错误可重试。

**验证：** `cd windows/ui && npm ci && npm run build` 通过。

## T16 Linux 更新模块

**文件：** `linux/ui/src-tauri/src/update.rs`
**依赖：** 无

**步骤：**

1. 按 Windows 模块结构实现，资产键为 `linux-x64` / `linux-arm64`。
2. `install_update` 优先 `xdg-open <deb>`；失败时打开下载目录并返回提示。
3. `installed_update_version` 执行 `dpkg-query -W -f=${Version} baiwu`，失败返回 `None`。
4. 增加版本比较、资产键、校验值解析测试。

**验证：** CI `linux-amd64` / `linux-arm64` 的 `cargo test` 通过。

## T17 Linux 命令与 UI

**文件：** `linux/ui/src-tauri/src/lib.rs`、`linux/ui/src/App.vue`
**依赖：** T16

**步骤：**

1. 注册命令与 `UpdateRuntime`，与 Windows 一致。
2. UI 增加应用版本、提示条、更新卡片、下载/错误状态。
3. 检测到已安装新版本时显示“重启应用”，调用后端重启命令。
4. 后端重启命令使用 Tauri 的应用重启能力。

**验证：** `cd linux/ui && npm ci && npm run build` 通过；CI Linux 构建通过。

## T18 Linux 版本注入

**文件：** `linux/build.sh`
**依赖：** 无

**步骤：**

1. 移除 `BINERP_VERSION` 与 `tauri.conf.json` 必须相等的硬性检查。
2. 版本默认取 `BINERP_VERSION`，缺失时读 `tauri.conf.json`。
3. Tauri 构建增加 `--config` 覆盖 `version`。
4. `BINERP_UPDATE_FEED` 传入 Tauri 构建环境。
5. deb 的 `Version` 继续使用同一个版本值。

**验证：** `bash -n linux/build.sh`；CI 构建后 `dpkg-deb -f linux/dist/BAIWU-Linux-x64.deb Version` 等于 tag。

## T19 发布流程

**文件：** `.github/workflows/release.yml`
**依赖：** T11、T18

**步骤：**

1. Windows 与 Linux 构建步骤传入 `BINERP_VERSION=${GITHUB_REF_NAME#v}` 和 `BINERP_UPDATE_FEED`。
2. macOS 构建后展开 pkg，读取 `PackageInfo` 版本并与 tag 比较。
3. Windows 构建后用 WindowsInstaller COM 查询 MSI `ProductVersion` 并与 tag 比较。
4. Linux 构建后用 `dpkg-deb -f` 校验版本。
5. Windows smoke 增加升级保留数据检查：安装后写标记文件，重装 MSI，断言标记仍存在。
6. 任一校验失败即失败，不发布。

**验证：** `ruby -e 'require "yaml"; YAML.load_file(".github/workflows/release.yml"); puts "ok"'`；CI tag 构建通过。

## T20 Windows CI

**文件：** `.github/workflows/windows.yml`
**依赖：** T11

**步骤：**

1. 构建步骤传入 `BINERP_UPDATE_FEED`。
2. 版本由 `build.ps1` 从 `tauri.conf.json` 或环境变量读取，保持 CI 与发布一致。
3. 保留 Go/Rust 测试和安装 smoke。

**验证：** Ruby 解析 YAML；CI `windows.yml` 通过。

## T21 文档

**文件：** `README.md`、`CHANGELOG.md`、`mac/Packaging/README.md`、`windows/README.md`、`linux/README.md`
**依赖：** T19

**步骤：**

1. 说明三端统一的更新检查、下载、安装和重启行为。
2. 说明版本来自 tag，发布流程自动注入。
3. 说明 Windows 升级保留配置与信任，只有完整卸载才清理。
4. 更新 CHANGELOG 的 Unreleased。
5. 更新 macOS 升级说明中的历史 bundle 清理与重启提示。

**验证：** 人工核对命令、路径与实际脚本一致。

## 执行顺序

```
T1 → T2

T3 → T4 → T5 → T6
T7

T8 → T9 → T10
T11

T12 → T13 → T14 → T15

T16 → T17
T18

T11,T18 → T19 → T20 → T21
```

T3–T7、T8–T11、T12–T15、T16–T18 可在 T2 之后并行。
