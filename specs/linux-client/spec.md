# 百务 Linux 核心客户端 Spec

## 背景

百务已有 macOS 客户端（SwiftUI + Go Helper + LaunchDaemon）、Windows 客户端（Tauri 2 + Vue + Go Windows Service + MSI）、Web 管理端、Go 控制面、yufu OIDC 和 EasyTier 2.7.1 数据面。

服务端契约已经平台中立：设备注册接受 `platform` 字段（缺省 `macos`，无枚举校验），profile、credential 和设备状态 API 没有平台分支。Linux 端缺少的是客户端适配层，不是服务端能力。

Linux 客户端不能直接复用 macOS 的 SwiftUI/Helper，但可以复用 Windows 的 Tauri + Vue UI 与 Go 特权层协议语义。平台差异集中在：

- TUN 依赖 `/dev/net/tun` 和 `CAP_NET_ADMIN`；
- 特权层没有 Windows Service，对应 systemd system unit；
- IPC 从命名管道变为 Unix domain socket，身份校验依赖 `SO_PEERCRED`；
- 没有统一凭据管理器，需要 Secret Service 与文件回退；
- 桌面环境碎片化：GNOME 默认无托盘，WebKitGTK 版本与 X11/Wayland 行为不同；
- 安装包从 MSI 变为 `.deb`，覆盖升级依赖 `dpkg`。

本轮实现可日常使用的 Ubuntu 桌面核心客户端，不做 ERP 工作台，不做服务器/无头形态，不做自动更新。

## 已锁定的技术方案

| 决策点 | 选择 |
|--------|------|
| 一期范围 | 核心客户端：登录、连接、状态、托盘、设置、诊断 |
| 发行版 | Ubuntu 22.04 / 24.04 LTS |
| 架构 | amd64 与 arm64 分别提供 `.deb` |
| UI | Tauri 2 + Vue 3 + TypeScript（复用 `windows/ui`） |
| 特权层 | systemd system service（root）+ Unix domain socket + `SO_PEERCRED` |
| 数据面 | EasyTier 2.7.1 Linux core + 系统 TUN |
| 登录 | 系统默认浏览器（`xdg-open`）+ loopback 回调 |
| 密钥/会话 | Secret Service（GNOME Keyring/KWallet）优先，0600 文件回退 |
| 窗口形态 | 主窗口为主；AppIndicator 托盘尽力而为；单实例；关窗隐藏后台 |
| 安装包 | Ubuntu LTS `.deb`，amd64/arm64 各自独立 |
| 自动更新 | 一期不做，新 `.deb` 覆盖安装 |

## 目标

- 员工在 Ubuntu 22.04/24.04 桌面上安装 `.deb` 后，使用 yufu OIDC 登录并连接 `binhynet`。
- 主窗口承载登录、连接状态、虚拟 IP、设备信息和设置；托盘可用时提供连接/断开/打开/刷新/退出。
- systemd 服务以 root 管理 TUN、EasyTier core、profile 验签和后端信任，UI 以普通用户运行。
- 日常连接、断开不输入 `sudo`；只有安装、卸载和显式服务操作需要管理员授权。
- 复用现有 BFF API、profile 格式、credential 生命周期和 EasyTier 网络，不改变服务端领域模型。
- 同一版本覆盖 amd64 与 arm64，兼容 Ubuntu 22.04/24.04，GNOME 与 KDE 桌面。

## 功能需求

- **F1 deb 安装、升级与卸载**
  提供 per-machine `.deb`，包含 Tauri UI、systemd 服务、EasyTier core 和运行依赖声明。安装时一次 `sudo` 授权，安装器注册并启动服务；覆盖安装新版本后服务重启且设备身份与会话保留；卸载时停止并移除服务、应用、系统级配置和日志，不留下无法启动的半安装状态。amd64 与 arm64 包分别构建，不能混装。

- **F2 OIDC 登录**
  UI 通过系统默认浏览器打开 yufu 授权页，使用 `http://127.0.0.1:53682/callback` loopback 回调（与现有 OIDC 客户端登记一致），校验 state/nonce；授权码交给百务 BFF 换取用户会话。登录失败、取消、超时、回调端口被占用或没有可用浏览器都有可读提示与重试。

- **F3 设备身份与凭据存储**
  首次登录前生成 P-256 设备密钥；设备 ID 使用 `lnx-` 前缀，注册请求显式提交 `platform=linux`、公钥和设备名。私钥与会话优先写入 Secret Service；检测不到 Secret Service 时回退到 `~/.local/share/baiwu/` 下 0600 文件，并在 UI 明确提示存储降级。登出清除会话但保留设备注册；设备私钥不得写入日志或普通明文文件，也不得通过 WebView 暴露。

- **F4 设备与网络分配**
  复用 `/api/devices/register`、`/api/profile`、`/api/device/status`。服务端按现有逻辑分配网络、CIDR/IP 和短期 credential；UI 不需要知道 EasyTier 网络名、peer、secret 或 core 路径。设备被禁用、撤销、切换网络、清空 credential 或修改 IP 后，客户端在下一次状态轮询时停止隧道并提示，不自动重连。

- **F5 主窗口、托盘与单实例**
  主窗口包含登录页、连接状态、虚拟 IP、设备信息和设置。托盘通过 AppIndicator/StatusNotifierItem 尽力创建；托盘不可用时不阻塞主流程，关闭窗口隐藏到后台，再次从应用菜单启动会唤起已有窗口而不是创建第二个实例。托盘可用时提供打开主窗口、连接、断开、刷新和退出，并显示未连接/连接中/已连接/异常状态。退出应用或登出会停止隧道。

- **F6 systemd 服务与 Unix socket**
  systemd system unit 以 root 运行，负责 TUN、EasyTier core 子进程、profile 验签、后端公钥 pin、配置写入和日志。UI 通过受权限保护的 Unix domain socket 以版本化 JSON 行协议调用 connect/status/stop/reset-trust；socket 权限限制为 root 与控制台用户，服务用调用者凭据校验身份，日常操作不要求 UI 提权。

- **F7 Profile 与凭据**
  服务校验 Ed25519 profile 签名、版本、设备 ID、网络、IPv4、MTU、到期时间和后端公钥 pin。首次连接某后端时获取并 pin 公钥；公钥变化必须明确提示并等待用户确认，不能静默替换。credential 只通过子进程环境传递，不写入 TOML、日志或磁盘。

- **F8 网络连接与 Split Tunnel**
  服务创建系统 TUN 设备，启动 EasyTier core 接入当前网络；只导入该企业网络需要的路由，不接管默认路由，不修改系统 DNS，不安装全局代理。连接状态由 TUN 地址和 ready 探测共同判断；无 `/dev/net/tun`、缺少网络权限、core 退出或 ready 超时都有明确错误。

- **F9 后端与信任切换**
  设置中允许切换自建后端；切换前必须确认，切换后清除会话、停止隧道并重新登录。切换不得自动重置服务已 pin 的 profile 公钥；不匹配时提供“信任新后端并重连”，用户确认后才重置。

- **F10 生命周期**
  服务随系统启动但默认不自动建立隧道；只有用户在 UI 发起连接后才启动 core。应用重启后可以从服务查询仍在运行的隧道。关闭窗口不停止隧道；退出 UI 或登出应停止隧道。服务停止、升级或卸载时清理 core 进程和 socket，不留下孤儿进程。

- **F11 权限边界**
  `.deb` 安装、升级和卸载需要管理员权限；应用运行时以普通用户启动。socket 只允许 root、管理员组和当前桌面会话用户访问；服务验证调用者身份，不接受任意本地进程的 connect 请求，也不接受通过 socket 修改后端信任以外的特权操作。

- **F12 诊断与错误**
  记录连接阶段、core 退出码、TUN 状态、profile 校验失败和后端错误；日志不包含 credential、OIDC token、设备私钥或完整请求体。UI 提供“打开日志位置”和可复制的诊断摘要，并说明 Secret Service 是否可用、托盘是否可用、服务版本。

## 非功能需求

- **N1 安全**
  OIDC 使用系统浏览器与 loopback，不使用隐式流；设备私钥、会话、credential 和 OIDC token 不进入日志或普通明文文件。服务以 root 最小职责运行，socket 使用文件权限与 `SO_PEERCRED` 双重校验，profile 必须验签后才能写入配置。

- **N2 平台兼容**
  Ubuntu 22.04 与 24.04 LTS；amd64 与 arm64 各自提供 `.deb`。依赖系统 WebKitGTK 4.1、AppIndicator（可选）、`/dev/net/tun`、systemd 和 EasyTier 对应架构产物。GNOME 与 KDE、X11 与 Wayland 下主窗口和登录流程可用；托盘缺失时以主窗口为准。

- **N3 协议兼容**
  不改变 BFF API、profile 格式、设备签名、credential API 和 EasyTier 网络。Linux 只实现同一契约的客户端适配层；服务端可继续同时服务 macOS、Windows 和 Linux。

- **N4 可用性**
  日常连接/断开不需要 `sudo`；服务异常退出后由 systemd 自动重启；UI 重启后能查询当前隧道状态。网络失败、core 崩溃和服务不可用要可恢复，不让 UI 静默显示“已连接”。

- **N5 性能**
  登录后到开始连接的操作反馈 < 200ms；连接状态轮询 10 秒级；不引入常驻 Node 进程，不把管理端 Vue SPA 打包进客户端。

- **N6 可测试性**
  服务的 socket 协议、profile 校验、trust pin 和进程生命周期可在无真实网络时测试；UI 可 mock 服务与 BFF；CI 在 Ubuntu Runner 上构建/测试 amd64/arm64 产物与 `.deb` 内容。

- **N7 分发**
  一期不建立 apt 仓库、不做包签名体系；`.deb` 通过 Release 下载并提供 SHA-256，安装说明给出 `dpkg` 放行步骤。以后接入签名 apt 仓库时不需要改业务代码。

- **N8 不使用自动更新**
  本轮不实现自动更新、后台静默升级或服务自更新；升级通过新 `.deb` 覆盖安装完成。

- **N9 不改变服务端**
  不新增 Linux 专用 API，不改变数据库 schema；platform 使用现有字段。必要时只做兼容性修复。

## 不做的事

- 不做 ERP 业务模块、完整工作台首页、设备/账号管理页。
- 不做 Fedora、RHEL、Debian 12、Arch、openSUSE 的独立包。
- 不做 AppImage、Flatpak、Snap、MSIX 或容器镜像形态。
- 不做无头 CLI、服务器节点、SSH 远程登录或设备码登录流程（留作后续独立项目）。
- 不做自动更新、apt 仓库、增量更新或服务自更新。
- 不做 i386、RISC-V；不支持 Ubuntu 20.04 及更早版本。
- 不做全局默认路由接管、系统 DNS 修改、全局代理或 EDR 集成。
- 不在 systemd 服务中运行 Web 管理端。
- 不实现新的 VPN 协议、不 fork EasyTier、不改 EasyTier 网络/credential 语义。
- 不改 macOS/Windows 客户端行为；不复用 macOS Helper 二进制或 SwiftUI 代码。
- 不做开机自动连接、系统级代理设置或企业策略下发。

## 验收标准

- **AC1（F1/F11）** 在干净的 Ubuntu 24.04 amd64 上安装 `.deb`，一次管理员授权后 UI、服务、core 就位；服务为 active，应用可启动；非 `sudo` 用户无法安装/卸载。
- **AC2（F2/F3）** 点击登录打开系统浏览器 yufu 授权页，成功后完成设备注册；设备记录 `platform=linux`，设备 ID 以 `lnx-` 开头，会话可在应用重启后恢复，日志中没有 token 或私钥。
- **AC3（F5/F10）** 关闭主窗口后应用仍在后台；托盘可用时能连接/断开/打开窗口/退出，托盘不可用时从应用菜单再次启动能唤起已有窗口；退出应用或登出后隧道停止。
- **AC4（F6/F7）** UI 通过 socket 调用服务，服务创建 TUN 并启动 EasyTier core；profile 验签、设备 ID、到期时间或 trust pin 校验失败时拒绝连接。
- **AC5（F8）** 连接后获得分配的企业虚拟 IP，能访问 `binhynet` 内目标；默认路由和系统 DNS 不被接管。
- **AC6（F7/F9）** 已 pin 后端公钥变化时拒绝连接，UI 提示“信任并重连”；用户确认后才更新 pin；切换后端会退出旧会话并停止隧道。
- **AC7（N2/N6）** 同一版本在 amd64 和 arm64 Ubuntu 上分别安装、启动和连接；WebKitGTK、AppIndicator 和 core 架构匹配，GNOME 与 KDE 下主窗口可用。
- **AC8（F4）** 服务端禁用/撤销设备、切换网络或修改 IP 后，Linux 在下一次状态轮询中停止旧隧道并显示原因。
- **AC9（N4）** 服务重启、core 崩溃、网络断开或 BFF 不可用时，UI 不显示虚假“已连接”，提供明确错误和恢复路径。
- **AC10（F1）** 卸载 `.deb` 后服务、应用、配置和日志被清理；重新安装可以恢复干净状态。
- **AC11（N1/F11）** 其他本地用户无法通过 socket 发起 connect/stop；只允许授权用户执行特权操作。
- **AC12（N3）** macOS、Windows 和 Linux 同时使用同一 BFF、同一 yufu OIDC 和同一 `binhynet`，各自设备记录正确，服务端 API 无 Linux 专用分支。
- **AC13（F1/N8）** 使用新版本 `.deb` 覆盖安装后服务正常重启，设备身份与会话保留，无需重新登录即可连接。
- **AC14（F3/N1）** 没有 Secret Service 的环境中回退到 0600 文件，UI 明确提示存储降级；卸载清理系统级服务、配置与日志，用户级设备密钥与会话保留，登出清除会话。
- **AC15（F12）** 连接失败时 UI 显示可读错误和诊断摘要，摘要包含服务版本与存储/托盘状态，且不泄露 credential、token 或私钥。
