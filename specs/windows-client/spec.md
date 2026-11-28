# 百务 Windows 核心客户端 Spec

## 背景

百务目前有 macOS 客户端、Web 管理端、Go 控制面、yufu OIDC 和 EasyTier 2.7.1 数据面。服务端的 OIDC 回调、设备注册、profile/状态 API 和设备 `platform` 字段已经具备平台中立性，但 Windows 端还没有实现。

Windows 客户端不能直接复用 macOS 的 SwiftUI/Helper：

- UI 需要 Windows 桌面形态；
- TUN 需要 Wintun；
- 特权操作需要 Windows Service；
- 密钥、会话和命名管道需要 Windows 的安全存储与 ACL；
- 安装/升级需要 MSI 和 Windows 服务生命周期。

本轮实现可日常使用的 Windows 核心客户端，不做完整 ERP 工作台，也不做静默自动更新。

## 已锁定的技术方案

| 决策点 | 选择 |
|--------|------|
| 一期范围 | 核心客户端：登录、连接、状态、托盘、安装 |
| UI | Tauri 2 + Vue 3 + TypeScript |
| 特权层 | Go Windows Service + ACL 命名管道 + Wintun |
| 数据面 | EasyTier 2.7.1 Windows core + Wintun |
| 登录 | 系统默认浏览器 + loopback 回调 |
| 密钥/会话 | Windows Credential Manager / DPAPI |
| 窗口形态 | 托盘 + 紧凑主窗口 |
| 安装包 | x64 与 ARM64 分别提供 per-machine MSI |
| 自动更新 | 一期不做，通过新 MSI 覆盖升级 |

## 目标

- 员工安装 x64 或 ARM64 MSI 后，使用 yufu OIDC 登录并连接 `binhynet`。
- 托盘常驻显示连接状态，紧凑主窗口承载登录、设备信息、状态和设置。
- Windows Service 以 LocalSystem 管理 Wintun、EasyTier core、profile 验签和后端信任。
- 日常连接不弹 UAC；只有安装/卸载/服务操作需要管理员权限。
- 复用现有 BFF API、profile 格式、credential 生命周期和 EasyTier 网络；不改变服务端领域模型。
- 兼容 Windows 10 22H2、Windows 11，首发 x64 和 ARM64。

## 功能需求

- **F1 Windows 安装与卸载**
  提供 per-machine MSI，包含 Tauri UI、Windows Service、EasyTier core、Wintun 和必要运行库。安装时一次管理员授权，自动注册并启动服务；卸载时停止并移除服务、应用、配置和日志，不留下无法启动的半安装状态。安装包区分 x64 与 ARM64，不能混装。

- **F2 OIDC 登录**
  UI 通过系统默认浏览器打开 yufu 授权页，使用 `http://127.0.0.1:53682/callback` loopback 回调（与现有 OIDC 客户端登记一致），校验 state/nonce；授权码交给百务 BFF 换取用户会话。登录失败、取消、超时和回调端口不可用都有可读提示与重试。

- **F3 设备身份**
  首次登录前生成 P-256 设备密钥；私钥和用户会话由 Tauri UI 存储在 Windows Credential Manager/DPAPI，按 Windows 用户隔离；Windows Service 只验证 profile，不保存设备私钥或用户会话。设备注册时提交公钥、设备名和 `platform=windows`。登出清除会话但保留设备注册；设备密钥不得写入日志、配置文件或普通明文文件。

- **F4 设备与网络分配**
  复用 `/api/devices/register`、`/api/profile`、`/api/device/status`。服务端按现有逻辑分配网络、CIDR/IP 和短期 credential；Windows UI 不需要知道 EasyTier 网络名、peer、secret 或 core 路径。设备被禁用、撤销、切换网络或修改 IP 后，客户端在下一次状态轮询时停止隧道并提示。

- **F5 托盘与主窗口**
  托盘常驻，显示未连接/连接中/已连接/异常状态，提供打开主窗口、连接、断开、刷新和退出。紧凑主窗口包含登录页、连接状态、虚拟 IP、设备信息和设置；关闭窗口隐藏到托盘而不是退出应用。退出应用或登出会停止隧道。

- **F6 Windows Service 与命名管道**
  LocalSystem Windows Service 负责 Wintun、easytier-core 子进程、profile 验签、后端公钥 pin、配置写入和日志。UI 通过受 ACL 保护的命名管道以版本化 JSON 协议调用 connect/status/stop/reset-trust；日常操作不要求 UI 提权。

- **F7 Profile 与凭据**
  Service 校验 Ed25519 profile 签名、版本、设备 ID、网络、IPv4、MTU、到期时间和后端公钥 pin。首次连接某后端时获取并 pin 公钥；公钥变化必须明确提示并等待用户确认，不能静默替换。credential 只通过子进程环境传递，不写入 TOML、日志或磁盘。

- **F8 网络连接与 Split Tunnel**
  Service 创建 Wintun 适配器，启动 EasyTier core，接入当前网络；只导入该企业网络需要的路由，不接管默认路由，不修改系统 DNS。连接状态由 TUN 地址和 ready 探测共同判断；无网络、core 退出、Wintun 创建失败或 ready 超时都有明确错误。

- **F9 后端与信任切换**
  设置中允许切换自建后端；切换前必须确认，切换后清除会话、停止隧道并重新登录。切换不得自动重置 Helper/Service 已 pin 的 profile 公钥；不匹配时提供“信任新后端并重连”，用户确认后才重置。

- **F10 Windows 生命周期**
  服务随系统启动但默认不自动建立隧道；只有用户在 UI 发起连接后才启动 core。应用重启后可以从 Service 查询仍在运行的隧道；退出 UI 应停止隧道。服务停止、卸载或升级时清理 core 进程和命名管道，不留下孤儿进程。

- **F11 安装包与服务权限**
  MSI 需要管理员权限安装服务和 Wintun；应用运行时以普通用户启动。命名管道只允许当前控制台用户、管理员组和 LocalSystem 访问；Service 验证调用者身份，不接受任意本地进程的 connect 请求。

- **F12 诊断与错误**
  记录连接阶段、core 退出码、Wintun 状态、profile 校验失败和后端错误；日志不包含 credential、OIDC token、设备私钥或完整请求体。UI 提供“打开日志位置”和可复制的诊断摘要。

## 非功能需求

- **N1 安全**
  OIDC 使用系统浏览器与 loopback，不使用隐式流；设备私钥、会话、credential 和 OIDC token 不进入普通文件、日志或 Windows Registry 明文。Service 以最小权限运行，命名管道使用 ACL，profile 必须验签后才能写入 root 配置。

- **N2 平台兼容**
  Windows 10 22H2 和 Windows 11；x64 与 ARM64 各自提供 MSI。依赖 WebView2 Evergreen Runtime，安装器必须检测/引导安装。Wintun 和 EasyTier core 使用与架构匹配的 2.7.1 产物。

- **N3 协议兼容**
  不改变 BFF API、profile 格式、设备签名、credential API 和 EasyTier 网络。Windows 只实现同一契约的客户端适配层；服务端可继续同时服务 macOS 和 Windows。

- **N4 可用性**
  日常连接/断开不需要 UAC；服务异常退出后可由服务管理器重启；UI 重启后能查询当前隧道状态。网络失败、core 崩溃和服务不可用要可恢复，不让 UI 静默显示“已连接”。

- **N5 性能**
  登录后到开始连接的操作反馈 < 200ms；连接状态轮询 10 秒级；不引入常驻 Node 进程，不把管理端 Vue SPA 打包进客户端。

- **N6 可测试性**
  Service 的 pipe 协议、profile 校验、trust pin 和进程生命周期可在无真实网络时测试；UI 可 mock Service 与 BFF；CI 在 Windows Runner 上构建/测试 x64/ARM64 产物。

- **N7 分发**
  第一版不做 Authenticode/EV 代码签名，Windows SmartScreen 可能提示未知发布者；运行说明必须给出可执行的放行步骤。以后具备代码签名证书时不需要改业务代码。

- **N8 不使用静默安装/自动更新**
  本轮不实现自动更新、后台静默升级或服务自更新；升级通过新 MSI 覆盖安装完成。

- **N9 不改变服务端**
  不新增 Windows 专用 API，不改变数据库 schema；platform 使用现有字段。必要时只做兼容性修复。

## 不做的事

- 不做 ERP 业务模块、完整工作台首页、设备/账号管理页。
- 不做自动更新、后台静默升级、增量更新或 MSI 自更新。
- 不做 MSIX、Microsoft Store、SCCM/Intune 专用封装。
- 不做 Windows Server、i686 或 Windows 10 21H2 及更早版本。
- 不做 Network Extension、全局默认路由接管、系统 DNS 修改或 EDR 集成。
- 不在 Windows Service 中运行 Web 管理端。
- 不实现新的 VPN 协议、不 fork EasyTier、不改 EasyTier 网络/credential 语义。
- 不改 macOS 客户端行为；不复用 Mac Keychain/Helper 二进制。

## 验收标准

- **AC1（F1/F11）** 在干净的 Windows 11 x64 上双击 MSI，一次管理员授权后安装 UI、Service、core 和 Wintun；服务为 running，应用可启动。
- **AC2（F2/F3）** 点击登录打开系统浏览器 yufu 授权页，成功后完成设备注册；设备记录 `platform=windows`，会话可在应用重启后恢复，日志中没有 token 或私钥。
- **AC3（F5/F10）** 关闭主窗口后应用仍在托盘；托盘可连接/断开/打开窗口；退出应用或登出后隧道停止。
- **AC4（F6/F7）** UI 通过命名管道连接，LocalSystem 服务创建 Wintun 并启动 EasyTier core；profile 验签、设备 ID 和到期时间校验失败时拒绝连接。
- **AC5（F8）** 连接后 Windows 获得分配的企业虚拟 IP，能访问 `binhynet` 内目标；默认路由和系统 DNS 不被接管。
- **AC6（F7/F9）** 已 pin 后端公钥变化时拒绝连接，UI 提示“信任并重连”；用户确认后才更新 pin；切换后端会退出旧会话并停止隧道。
- **AC7（N2/N6）** 同一版本在 x64 和 ARM64 Windows 上分别安装、启动和连接；WebView2、Wintun 和 core 架构匹配。
- **AC8（F4）** 服务端禁用/撤销设备或切换网络后，Windows 在下一次状态轮询中停止旧隧道并显示原因。
- **AC9（N4）** 服务重启、core 崩溃、网络断开或 BFF 不可用时，UI 不显示虚假“已连接”，提供明确错误和恢复路径。
- **AC10（F1）** 卸载 MSI 后服务、应用、配置和日志被清理；重新安装可以恢复干净状态。
- **AC11（N1）** 普通本地进程无法通过命名管道发起 connect/stop；非管理员用户无法安装/卸载服务。
- **AC12（N3）** macOS 和 Windows 同时使用同一 BFF、同一 yufu OIDC 和同一 `binhynet`，各自设备记录正确，服务端 API 无 Windows 专用分支。
