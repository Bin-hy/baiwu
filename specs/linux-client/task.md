# 百务 Linux 核心客户端 Tasks

## 文件清单

| 操作 | 文件 | 职责 |
|------|------|------|
| 新建 | `linux/service/go.mod` | Linux Helper Go 模块 |
| 新建 | `linux/service/protocol.go` | 协议 v2、socket 路径、版本常量 |
| 新建 | `linux/service/profile.go` | profile 解析与校验（复制 Windows 契约） |
| 新建 | `linux/service/trust.go` | 后端 origin pin store（复制 Windows 契约） |
| 新建 | `linux/service/manager_linux.go` | EasyTier core、TUN、connect/stop/status |
| 新建 | `linux/service/socket_linux.go` | Unix socket、`SO_PEERCRED`、logind 授权 |
| 新建 | `linux/service/main_linux.go` | Helper 入口、flag、信号处理 |
| 新建 | `linux/service/logging.go` | 日志文件与脱敏 |
| 新建 | `linux/service/*_test.go` | profile/trust/socket/fake core 测试 |
| 新建 | `linux/ui/` | Tauri 2 + Vue 3 项目（源文件由 `windows/ui` 复制） |
| 新建 | `linux/ui/src-tauri/src/credentials.rs` | Secret Service + 0600 文件回退 |
| 新建 | `linux/ui/src-tauri/src/unix.rs` | Helper Unix socket 客户端 |
| 修改 | `linux/ui/src-tauri/src/identity.rs` | `lnx-` 设备 ID |
| 修改 | `linux/ui/src-tauri/src/api.rs` | `platform=linux` 与错误文案 |
| 修改 | `linux/ui/src-tauri/src/tray.rs` | AppIndicator 尽力而为 |
| 修改 | `linux/ui/src-tauri/src/lib.rs` | 单实例、关窗隐藏、退出停止隧道 |
| 修改 | `linux/ui/src/App.vue` | 存储模式/托盘状态与系统服务文案 |
| 新建 | `linux/packaging/baiwu-helper.service` | systemd system unit |
| 新建 | `linux/packaging/baiwu.desktop` | 桌面入口 |
| 新建 | `linux/packaging/logrotate.conf` | 日志轮转 |
| 新建 | `linux/packaging/tmpfiles.conf` | setgid 日志目录（root:adm） |
| 新建 | `linux/packaging/deb/control.template` | deb 元数据 |
| 新建 | `linux/packaging/deb/postinst`、`prerm`、`postrm` | 安装/升级/卸载 |
| 新建 | `linux/build.sh` | EasyTier 下载、构建、deb 组装、校验 |
| 新建 | `linux/README.md` | 下载、安装、构建、排障 |
| 修改 | `README.md` | 下载表、架构、构建说明 |
| 修改 | `.github/workflows/ci.yml` | Linux 构建与测试 |
| 修改 | `.github/workflows/release.yml` | Linux amd64/arm64 产物与发布 |
| 修改 | `site/src/pages/download.astro`、`site/src/components/DownloadPanel.astro`、`site/src/data/site.ts` | 下载入口与 SHA-256 |
| 修改 | `site/src/pages/index.astro` | 平台徽标 |

约束：不修改 `windows/`、`mac/`、`server/` 的行为；Linux 端独立目录，共享契约靠复制与 golden vector 保证。

## T1: Go Helper 骨架与协议

**文件：** `linux/service/go.mod`、`protocol.go`、`profile.go`、`trust.go`
**依赖：** 无
**步骤：**
1. 建立 `baiwu-linux-service` 模块，Go 1.26.5。
2. 复制 Windows 的 `protocol.go`，把 `pipeName` 替换为 `/run/baiwu/helper.sock`，保留协议版本 2、请求上限 256 KiB、`connectWaitLimit=20`。
3. 复制 `profile.go`，校验版本、network、device ID、credential、peer、IPv4、MTU、过期时间、ready 地址。
4. 复制 `trust.go`，保持 origin 规范化、pin、mismatch、reset 与原子写。

**验证：** `cd linux/service && go test ./...` 通过；profile/trust 现有测试全部通过。

## T2: Linux Manager 与 EasyTier 进程

**文件：** `linux/service/manager_linux.go`
**依赖：** T1
**步骤：**
1. 实现 manager 结构与 connect/stop/status/reset-trust/dispatch。
2. `writeProfileConfig` 保持与 macOS/Windows 相同字段，`accept_dns=false`，文件 0600。
3. 启动前检查 `/dev/net/tun` 是否可打开，不可用时返回 `tun_unavailable`，不启动 core。
4. 启动 `easytier-core -c <config> -r 127.0.0.1:15889 --console-log-level warn --file-log-level warn`，`ET_CREDENTIAL` 仅放子进程环境。
5. 用 `Setpgid` 建立进程组，stop 先 SIGTERM，5 秒后 SIGKILL；ready 判定为接口地址匹配 + `ready_addr` TCP 探测。
6. core 退出时清理状态，不留下孤儿进程。

**验证：** 在 Linux 容器/CI 中运行 `go test ./...`，用 fake core 覆盖启动、ready 超时、崩溃、stop 清理和 `/dev/net/tun` 缺失；`grep -r ET_CREDENTIAL` 确认不落盘。macOS 上 manager/socket 文件按 linux build tag 排除，不参与本地编译。

## T3: Unix Socket 与调用者授权

**文件：** `linux/service/socket_linux.go`
**依赖：** T2
**步骤：**
1. `net.ListenUnix` 绑定 socket，chmod 0666，目录由 systemd RuntimeDirectory 创建。
2. 用 `unix.GetsockoptUcred` 读取 uid/pid；实现授权矩阵：root、`sudo`/`adm` 组、logind seat0 活动会话用户。
3. logind 查询通过 system bus（`org.freedesktop.login1`）完成，结果缓存 10 秒；D-Bus 不可用时退化为 root + `sudo`/`adm`。
4. 单连接读取一行 JSON，限制大小、45 秒 deadline，错误响应包含协议版本和 service version。
5. 拒绝未授权连接时不泄露内部状态。

**验证：** socket 测试覆盖允许/拒绝、超大请求、坏 JSON、协议版本不匹配、并发 connect。

## T4: Helper 入口与生命周期

**文件：** `linux/service/main_linux.go`、`logging.go`
**依赖：** T2、T3
**步骤：**
1. 解析 `--socket`、`--core`、`--config`、`--trust`、`--log`、`--helper-log`。
2. 启动时创建目录、打开日志、初始化 trust、监听 socket。
3. SIGTERM/SIGINT：停止 core、关闭 listener、删除 socket、退出 0。
4. 日志写入 `/var/log/baiwu/helper.log` 与 `core.log`，0640 root:adm；目录由 tmpfiles.d 以 setgid 创建，helper 不调用 chgrp；扫描路径不含 credential/token/私钥。

**验证：** 本地以临时路径启动 helper，`connect/status/stop` 正常；发送 SIGTERM 后 socket 被删除、core 无残留。

## T5: Go 测试与 Golden Vectors

**文件：** `linux/service/*_test.go`
**依赖：** T1–T4
**步骤：**
1. 用 macOS/Windows 相同的 profile JSON、Ed25519 签名做 golden vector。
2. 覆盖有效、过期、错签、设备不匹配、坏 IPv4/MTU/peer、trust mismatch、reset-trust。
3. 用 fake core 脚本测试 ready 成功/超时/崩溃/stop。
4. 测试 socket 授权矩阵、并发与超限。

**验证：** 在 Linux 容器/CI 中 `go test ./...` 全绿；`go vet ./...` 无告警。测试文件使用 `_linux_test.go`，macOS 上不参与编译。

## T6: Tauri UI 骨架与 Linux 配置

**文件：** `linux/ui/`（复制 `windows/ui` 的 `src`、`src-tauri/src`、`src-tauri/icons`、`src-tauri/capabilities`、`build.rs`、`index.html`、`vite.config.ts`、`tsconfig.json`、`package.json`、`package-lock.json`、`tauri.conf.json`、`Cargo.toml`，排除 `target/`、`node_modules/`、`dist/`）
**依赖：** 无
**步骤：**
1. 复制源码，包名改为 `baiwu-linux-ui`、`baiwu-linux`、`baiwu_linux_lib`，二进制名 `baiwu`。
2. `tauri.conf.json`：identifier `com.binhy.baiwu.linux`，`bundle.active=false`，保留窗口尺寸、单窗口和图标。
3. `Cargo.toml`：`keyring` features 改为 `["linux-native-sync-persistent", "crypto-rust"]`；移除 Windows 专属依赖。
4. 更新包名后运行 `npm install --package-lock-only` 重新生成 lockfile，再 `npm ci` 验证。
5. 记录构建依赖：`libdbus-1-dev`（keyring 同步后端），运行时 `libdbus-1-3`。

**验证：** `cd linux/ui && npm run build`（vue-tsc + vite）通过；`cargo metadata` 能解析依赖；Ubuntu CI 中 Tauri 构建通过。

## T7: 凭据存储（Secret Service + 文件回退）

**文件：** `linux/ui/src-tauri/src/credentials.rs`、`Cargo.toml`
**依赖：** T6
**步骤：**
1. 启动时探测 Secret Service：对 `BAIWU` 服务做一次读写探测，成功则 `StorageMode::SecretService`。
2. 失败时使用 `$XDG_DATA_HOME/baiwu/credentials/`，目录 0700、`device-key` 与 `session.json` 0600。
3. 读、写、删除 device-key/session/username/email，保持与 Windows 相同的键名。
4. 提供 `storage_mode()` 给 UI；探测与回退原因写日志但不含密钥。
5. Linux 单元测试使用临时 `XDG_DATA_HOME` 验证回退路径与权限。

**验证：** 无 D-Bus 环境下回退文件模式且权限 0600；有 keyring 环境往返成功；日志无密钥内容。

## T8: 身份、签名与 API 适配

**文件：** `linux/ui/src-tauri/src/identity.rs`、`signing.rs`、`api.rs`、`settings.rs`
**依赖：** T7
**步骤：**
1. 设备 ID 改为 `lnx-` + SHA256 公钥前 16 字节 hex。
2. 注册请求固定 `platform=linux`。
3. 签名消息与请求头保持 macOS/Windows 一致；加固定向量测试。
4. `settings.json` 改到 `$XDG_CONFIG_HOME/baiwu/`；后端切换语义不变。
5. 错误码映射为中文文案，401/设备禁用/网络不可用分别处理。

**验证：** Rust 单测校验签名向量与请求头；mock BFF 覆盖注册、profile、status、logout。

## T9: OIDC 与 Unix Socket 客户端

**文件：** `linux/ui/src-tauri/src/oidc.rs`、`unix.rs`、`commands.rs`
**依赖：** T8
**步骤：**
1. 删除 `pipe.rs`，新增 `unix.rs`：连接 `/run/baiwu/helper.sock`，发送一行 JSON，读取响应，45 秒超时。
2. OIDC 只绑定 `127.0.0.1:53682`，用 `open`（xdg-open）打开授权页；处理端口占用、取消、超时、state 错误。
3. 连接流程：signed `/api/profile` → `/api/profile/public-key` → socket `connect`。
4. 处理 `profile_trust_mismatch`，暴露“信任并重连”命令；10 秒 signed status 轮询，403 时 stop。
5. 退出应用、登出、切换后端时停止隧道。

**验证：** mock socket + mock BFF 集成测试覆盖登录、连接、撤销、trust mismatch、stop。

## T10: 托盘、单实例与窗口生命周期

**文件：** `linux/ui/src-tauri/src/tray.rs`、`lib.rs`、`tauri.conf.json`
**依赖：** T6、T9
**步骤：**
1. 创建 AppIndicator 托盘菜单：打开主窗口、连接、断开、刷新、退出；失败时记录并继续。
2. `tauri-plugin-single-instance` 必须最先注册，捕获二次启动并显示主窗口。
3. 关窗隐藏；托盘/菜单退出时先 stop 再退出；登出时 clear session + stop。
4. 托盘状态跟随未连接/连接中/已连接/异常。
5. 设置页保留“打开日志位置”入口；日志不可读时展示 `journalctl -u baiwu-helper` 指引。

**验证：** Ubuntu GNOME 无扩展时应用可用、二次启动唤起窗口；KDE/带 AppIndicator 的 GNOME 托盘菜单可用；退出后 helper status 为 not running。

## T11: Vue 文案与状态展示

**文件：** `linux/ui/src/App.vue`、`style.css`
**依赖：** T7、T10
**步骤：**
1. 把 “Windows Service/命名管道” 文案改为 “系统服务”。
2. 设置页展示只读状态：凭据存储模式（Secret Service/文件降级）、托盘是否可用、服务版本。
3. 文件降级时显示提示条；托盘不可用时不显示误导性的托盘提示。
4. 实现可复制的诊断摘要（服务版本、存储模式、托盘状态、最近错误），不包含 credential/token/私钥。
5. 保持与 Windows 相同的布局和设计 token。

**验证：** `npm run build` 通过；设置页显示三种状态；诊断摘要可复制且无敏感信息；不引入管理端 SPA。

## T12: systemd unit 与 deb 维护脚本

**文件：** `linux/packaging/baiwu-helper.service`、`baiwu.desktop`、`logrotate.conf`、`tmpfiles.conf`、`deb/control.template`、`deb/postinst`、`deb/prerm`、`deb/postrm`
**依赖：** T4
**步骤：**
1. 写 unit：`Type=simple`、`RuntimeDirectory=baiwu`、`StateDirectory=baiwu`、`WorkingDirectory=/var/lib/baiwu`、`UMask=0027`、`AmbientCapabilities=CAP_NET_ADMIN CAP_NET_RAW`、`CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_RAW`、`Restart=on-failure`；不使用 `LogsDirectory`。
2. 写 tmpfiles.d：`d /var/log/baiwu 2750 root adm -`；logrotate 使用 `su root adm` 和 `create 0640 root adm`。
3. `postinst configure`：`daemon-reload`、`enable`、`restart`；升级保留 `/var/lib/baiwu`。
4. `prerm upgrade` 停止服务；`prerm remove` 停止并 disable。
5. `postrm purge` 删除 `/var/lib/baiwu`、`/var/log/baiwu`；不处理用户级凭据。
6. deb Depends 写 WebKitGTK 4.1、GTK3、AppIndicator、`libdbus-1-3`；Recommends 写 keyring。

**验证：** `systemd-analyze verify`（Ubuntu）通过；`dpkg-deb --build` 后检查脚本可执行位、unit 路径和 tmpfiles 文件。

## T13: 构建脚本与 deb 组装

**文件：** `linux/build.sh`
**依赖：** T5、T11、T12
**步骤：**
1. 参数 `--arch x64|arm64`，映射 Go `amd64/arm64`、EasyTier `x86_64/aarch64`、deb `amd64/arm64`。
2. 下载 `easytier-linux-<arch>-v2.7.1.zip`，提取 `easytier-core`，缺失时立即失败。
3. `go test` + `go build` helper；`npm ci` + Vue build；`tauri build --no-bundle`；复制二进制到包根。
4. 版本取 `BINERP_VERSION`（默认 0.4.1），同步 Cargo/tauri/control 版本；组装 control/scripts/unit/tmpfiles/desktop/icons/logrotate。
5. 检查 `BINERP_BASE_URL` 存在且为 https，否则失败。
6. `dpkg-deb --root-owner-group --build`，生成 `BAIWU-Linux-x64.deb` 或 `BAIWU-Linux-arm64.deb` 与 `.sha256`。
7. 用 `readelf --version-info` 检查最高 `GLIBC_` 符号 ≤ 2.35；`dpkg-deb -f` 检查 Architecture。

**验证：** 在 `ubuntu:22.04` 容器或 22.04 环境中 `./linux/build.sh --arch x64` 产出 deb；`dpkg-deb -c` 包含所有文件；GLIBC 检查通过。

## T14: 安装、升级与卸载 Smoke

**文件：** 无（验证 T13 产物）
**依赖：** T13
**步骤：**
1. 干净 Ubuntu 22.04/24.04 上 `sudo dpkg -i` 安装，确认 `baiwu-helper.service` active、`/var/log/baiwu` 为 2750 root:adm。
2. 启动应用，确认主窗口、socket、日志目录、桌面入口存在。
3. 用新版本 deb 覆盖安装，确认服务重启、设备身份与会话保留。
4. `sudo dpkg -r baiwu` 与 `dpkg -P baiwu`，确认服务停止、系统级配置/日志清理、用户级凭据保留。

**验证：** `systemctl is-active`、`dpkg -s`、目录存在性检查；卸载后无孤儿 `easytier-core` 进程。

## T15: CI Linux Job

**文件：** `.github/workflows/ci.yml`
**依赖：** T1–T13
**步骤：**
1. 新增 `linux` job：`runs-on: ubuntu-24.04` + `container: ubuntu:22.04`；安装 `libwebkit2gtk-4.1-dev`、`libayatana-appindicator3-dev`、`librsvg2-dev`、`libxdo-dev`、`libssl-dev`、`libdbus-1-dev`、`pkg-config`、`build-essential`。
2. setup Go 1.26.5、Node 22、Rust stable（容器内）。
3. 运行 `go test ./...`（linux/service）、`npm ci && npm run build`、`cargo test`（src-tauri）。
4. 运行 `build.sh --arch x64`，检查 deb 内容、Architecture 与 GLIBC 上限。
5. 容器内不跑 systemd smoke；另设独立 `installation-smoke` job 在 `ubuntu-24.04` 上安装 deb 并检查服务，失败时输出 systemd 状态。

**验证：** CI 全绿；artifact 包含 deb 与 sha256；日志明确记录 GLIBC 检查结果。

## T16: Release Linux 产物

**文件：** `.github/workflows/release.yml`
**依赖：** T15
**步骤：**
1. 新增 `linux-amd64`（`ubuntu-24.04` + `container: ubuntu:22.04`）与 `linux-arm64`（`ubuntu-24.04-arm` + `container: ubuntu:22.04`）。
2. 使用 `BINERP_BASE_URL` 构建；上传 `BAIWU-Linux-x64.deb`、`BAIWU-Linux-arm64.deb` 及 `.sha256`。
3. `publish` job 的 `needs` 与 `files` 增加两个产物。
4. 发布前补 `.github/release-notes/<tag>.md`（release 工作流已有强制检查）。
5. 保持 `v*` tag 触发；不引入自动更新或 apt 仓库。

**验证：** 在测试分支触发工作流（需用户确认推送）或在 tag 发布后确认 GitHub Release 附件齐全、校验值可下载。

## T17: 文档

**文件：** `linux/README.md`、`README.md`
**依赖：** T13、T14
**步骤：**
1. `linux/README.md`：下载、SHA-256、`dpkg -i`、依赖、构建、运行结构、安全边界、已知限制。
2. 说明 AppIndicator/GNOME 扩展、Secret Service 回退、无自动更新、不覆盖 Fedora/RHEL/无头。
3. 根 README 下载表、架构图、构建说明、已知限制加入 Linux。
4. 不把未签名 deb 描述成已签名或自动更新。

**验证：** 链接无死链；命令可在 Ubuntu 22.04 复现。

## T18: 站点下载入口

**文件：** `site/src/pages/download.astro`、`site/src/components/DownloadPanel.astro`、`site/src/data/site.ts`、`site/src/pages/index.astro`
**依赖：** T16（链接可先用 latest 占位）
**步骤：**
1. 下载页新增 Linux 面板：x64/ARM64 deb、SHA-256、Ubuntu 22.04/24.04 要求。
2. 说明 `sudo dpkg -i`、AppIndicator 可选、未签名。
3. 首页平台徽标加入 Ubuntu。
4. 更新 `site.ts` 的 `site` 与 `fallbackRelease`：Linux x64/arm64 下载 URL、SHA-256 URL 和版本占位。

**验证：** `cd site && npm run check && npm run build` 通过；链接与文件名一致。

## T19: 端到端验收

**文件：** 全部
**依赖：** T1–T18
**步骤：**
1. Ubuntu 22.04/24.04 amd64 与 arm64 安装 deb。
2. yufu 登录、设备注册（`platform=linux`、`lnx-`）、连接 `binhynet`、互 ping。
3. 断开/退出/重启/关窗、托盘降级、单实例、升级保留身份。
4. 设备禁用/撤销/切换网络/修改 IP、trust mismatch、服务崩溃恢复。
5. 与 macOS、Windows 同时在线，检查服务端设备记录和日志脱敏。

**验证：** checklist.md 全部通过；记录真实设备、发行版、内核与桌面环境。

## 执行顺序

```text
T1 → T2 → T3 → T4 → T5
T6 → T7 → T8 → T9 → T10 → T11

T5,T11 → T12 → T13 → T14
T13 → T15
T15 → T16
T16 → T17 → T18
T14,T18 → T19
```
