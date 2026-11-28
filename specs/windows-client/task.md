# 百务 Windows 核心客户端 Tasks

## 文件清单

| 操作 | 文件 | 职责 |
|------|------|------|
| 新建 | `windows/service/go.mod` | Go Service 模块 |
| 新建 | `windows/service/main.go` | Windows Service 入口 |
| 新建 | `windows/service/service.go` | svc.Handler 生命周期 |
| 新建 | `windows/service/protocol.go` | 命名管道 JSON 协议 v2 |
| 新建 | `windows/service/pipe.go` | pipe server + ACL/调用者校验 |
| 新建 | `windows/service/trust.go` | 后端 origin pin store |
| 新建 | `windows/service/profile.go` | profile 解析与校验 |
| 新建 | `windows/service/core.go` | EasyTier core 进程、Job Object |
| 新建 | `windows/service/paths.go` | ProgramData 路径与 ACL |
| 新建 | `windows/service/logging.go` | 服务日志 |
| 新建 | `windows/service/*_test.go` | profile、trust、协议、core 生命周期测试 |
| 新建 | `windows/ui/` | Tauri 2 + Vue 3 项目 |
| 新建 | `windows/ui/src-tauri/src/identity.rs` | P-256 设备身份 |
| 新建 | `windows/ui/src-tauri/src/credentials.rs` | Credential Manager |
| 新建 | `windows/ui/src-tauri/src/signing.rs` | BFF 请求签名 |
| 新建 | `windows/ui/src-tauri/src/api.rs` | BFF API client |
| 新建 | `windows/ui/src-tauri/src/oidc.rs` | 系统浏览器 + loopback |
| 新建 | `windows/ui/src-tauri/src/pipe.rs` | Service pipe client |
| 新建 | `windows/ui/src-tauri/src/settings.rs` | 后端 override/非敏感设置 |
| 新建 | `windows/ui/src-tauri/src/commands.rs` | Tauri commands/事件 |
| 新建 | `windows/ui/src-tauri/src/tray.rs` | 托盘与窗口生命周期 |
| 新建 | `windows/ui/src/` | Vue 登录/首页/设置 |
| 新建 | `windows/installer/service.wxs` | MSI 服务安装 fragment |
| 新建 | `windows/build.ps1` | 打包 x64/ARM64 MSI |
| 新建 | `windows/README.md` | 构建、安装、排障 |
| 新建 | `.github/workflows/windows.yml` | Windows CI 构建/测试 |
| 修改 | `README.md` | Windows 客户端入口与能力 |
| 修改 | `site/` | 下载页增加 Windows MSI（发布后） |

## T1: Go Service 骨架与协议

**文件：** `windows/service/go.mod`、`main.go`、`protocol.go`
**依赖：** 无
**步骤：**
1. 建立 `github.com/binhy/binerp/windows/service` 模块。
2. 定义 protocol/request/response/profile 数据结构，协议版本 2。
3. 定义 `connect/status/stop/reset-trust` 命令分派。
4. 建立 service 入口但先用 fake manager。

**验证：** `GOOS=windows GOARCH=amd64 go build ./...` 通过。

## T2: Trust Store

**文件：** `windows/service/trust.go`、`trust_test.go`
**依赖：** T1
**步骤：**
1. 实现 backend origin 规范化（https 或 loopback http）。
2. 实现 origin → profile public key pin，原子写 JSON。
3. 实现首次 pin、匹配、mismatch、reset-trust。
4. 使用 `%ProgramData%\BAIWU\trust.json`，文件 0600 等价 ACL。

**验证：** `go test ./...` 覆盖 pin/mismatch/reset/权限。

## T3: Profile 校验

**文件：** `windows/service/profile.go`、`profile_test.go`
**依赖：** T1
**步骤：**
1. 校验 profile version、device ID、network、peer URL、IPv4、MTU、ready_addr、expires_at。
2. 校验 Ed25519 签名（同 macOS profile contract）。
3. 校验后端 public key 格式和 trust pin。
4. 使用 golden vectors 验证与 macOS 产物一致。

**验证：** `go test ./...` 覆盖有效/过期/错签/设备不匹配/坏 URL。

## T4: 命名管道与访问控制

**文件：** `windows/service/pipe.go`、`pipe_test.go`
**依赖：** T1–T3
**步骤：**
1. 使用 `go-winio` 创建 `\\.\pipe\baiwu-service`。
2. ACL 限制 SYSTEM、Administrators、当前交互用户。
3. 校验调用者身份；限制单行 JSON 大小和超时。
4. 并发请求串行化 connect/stop/reset-trust。

**验证：** Windows CI 上用 test client 连接；非允许 token 被拒绝。

## T5: Core 生命周期

**文件：** `windows/service/core.go`、`paths.go`、`logging.go`、`core_test.go`
**依赖：** T1–T3
**步骤：**
1. 写 `client.toml` 到 ProgramData，禁止写入 credential。
2. 启动 `easytier-core.exe`，设置 `ET_CREDENTIAL`，隐藏窗口。
3. 用 Job Object 管理进程树，stop 时终止并清理。
4. 检测虚拟 IP/ready_addr；记录 core 退出码和日志。
5. 用 fake core 测试启动、ready 超时、崩溃和 stop。

**验证：** Windows 单元测试通过；日志扫描无 credential/token。

## T6: Service host 与安装生命周期

**文件：** `windows/service/service.go`、`main.go`
**依赖：** T4–T5
**步骤：**
1. 实现 Start/Stop/Execute，注册/启动服务。
2. 服务启动时打开 pipe，停止时关闭 pipe、停止 core。
3. 处理服务升级/重启，不留下孤儿 core。
4. 用测试脚本验证 service start/stop/restart。

**验证：** Windows CI/service smoke 显示 running，stop 后无 core/pipe。

## T7: Tauri 项目骨架与品牌

**文件：** `windows/ui/package.json`、`vite.config.ts`、`src-tauri/tauri.conf.json`、`index.html`
**依赖：** 无
**步骤：**
1. 初始化 Tauri 2 + Vue 3 + TypeScript。
2. 使用百务色板、字体和品牌标记。
3. 配置单窗口、最小尺寸、WebView2、应用 identifier。
4. 接入前端 `npm run check/build` 和 cargo check。

**验证：** Mac 上 Vue build 通过；Windows CI Tauri build 通过。

## T8: Rust 设备身份与 Credential Manager

**文件：** `windows/ui/src-tauri/src/identity.rs`、`credentials.rs`、`signing.rs`、`Cargo.toml`
**依赖：** T7
**步骤：**
1. 生成/读取 P-256 私钥，导出 SEC1 公钥。
2. 计算 `win-` + SHA256 公钥前缀设备 ID。
3. 将私钥/session 存入 Windows Credential Manager。
4. 实现同一消息格式的 ECDSA ASN.1 签名。
5. 抽象 credential store，提供内存实现用于 Mac/单测。

**验证：** Rust 单测签名向量与 server 校验一致；无明文 key 文件。

## T9: Rust API Client 与错误模型

**文件：** `windows/ui/src-tauri/src/api.rs`、`settings.rs`
**依赖：** T8
**步骤：**
1. 封装 start/callback/register/profile/public-key/status/logout。
2. 所有 signed request 使用 X-Device-* 头。
3. 将 BFF 错误 code 映射为中文 UI 错误。
4. 构建期默认后端 + 用户 override；切换清 session。
5. 会话恢复/401/设备禁用处理。

**验证：** Mock BFF 单测；错误码和签名头断言。

## T10: OIDC Loopback

**文件：** `windows/ui/src-tauri/src/oidc.rs`、`commands.rs`
**依赖：** T9
**步骤：**
1. 绑定 `127.0.0.1:53682`，生成一次性回调监听。
2. 从 `/api/auth/start` 打开默认浏览器。
3. 校验 state、超时、取消和端口占用。
4. 提交 code/state 到 BFF，写 session 到 Credential Manager。

**验证：** Mock IdP/BFF 完成登录；取消/超时/state 错误可恢复。

## T11: Service Pipe Client 与连接流

**文件：** `windows/ui/src-tauri/src/pipe.rs`、`commands.rs`
**依赖：** T5、T8、T9
**步骤：**
1. 实现命名管道 connect/status/stop/reset-trust。
2. Rust 获取 profile/public key 后调用 Service connect。
3. 处理 `profile_trust_mismatch`，暴露信任确认命令。
4. 连接后每 10 秒 signed status；设备撤销/网络变化时 stop。
5. 退出应用/logout 停止隧道。

**验证：** Mock pipe + mock BFF 集成测试；trust mismatch 流程。

## T12: 托盘与窗口生命周期

**文件：** `windows/ui/src-tauri/src/tray.rs`、`main.rs`、`tauri.conf.json`
**依赖：** T7、T11
**步骤：**
1. 托盘菜单：打开主窗口、连接、断开、刷新、退出。
2. 关闭窗口隐藏；单实例防重复。
3. 退出时先 stop 再退出。
4. 托盘状态跟随 connected/connecting/error。

**验证：** Windows 手动检查窗口/托盘/退出行为。

## T13: Vue 登录、首页与设置

**文件：** `windows/ui/src/App.vue`、`views/`、`stores/`
**依赖：** T9–T11
**步骤：**
1. 登录页：品牌、登录按钮、错误/重试。
2. 首页：状态、虚拟 IP、网络、设备、最近在线、连接/断开。
3. 设置：后端地址、Service 版本、信任状态、日志入口、退出登录。
4. 关闭窗口/托盘状态同步。

**验证：** Vue typecheck/build；窄屏/窗口缩放；无管理端/官网 UI 回归。

## T14: MSI 与安装器

**文件：** `windows/installer/service.wxs`、`windows/build.ps1`、`windows/README.md`
**依赖：** T6、T7、T12
**步骤：**
1. 组装 UI、service、EasyTier core、wintun/Packet/WinDivert。
2. WiX 安装 BAIWU Service，LocalSystem，自动启动。
3. WebView2 bootstrapper 检测。
4. 生成 x64/ARM64 MSI；卸载停止/删除服务并清理 ProgramData。
5. 写 SmartScreen/安装说明。

**验证：** Windows CI 安装/卸载 smoke；PE 架构正确；无 secret 文件。

## T15: Windows CI

**文件：** `.github/workflows/windows.yml`
**依赖：** T1–T14
**步骤：**
1. x64 Windows Runner 跑 Go tests、Cargo tests、Vue build、Tauri MSI。
2. ARM64 构建（windows-11-arm 或 cross target）。
3. 下载对应 EasyTier Windows zip。
4. 上传两个 MSI artifact。
5. 检查 MSI 内 service/core/wintun 和架构。

**验证：** CI 全绿；artifact 可下载。

## T16: 文档与发布入口

**文件：** `README.md`、`windows/README.md`、`site/` 下载页
**依赖：** T14、T15
**步骤：**
1. README 增加 Windows 客户端能力、安装方式、限制。
2. 下载页增加 Windows MSI 入口；未发布时显示“即将提供”。
3. 文档说明 yufu OIDC、Windows Service、UAC、SmartScreen。
4. 不把未签名包写成已签名。

**验证：** 链接无死链；官网构建通过。

## T17: 验收与联调

**文件：** 全部
**依赖：** T1–T16
**步骤：**
1. Windows x64/ARM64 安装 MSI。
2. yufu 登录、设备注册、连接、互 ping、断开。
3. 禁用/撤销/切换网络、trust mismatch、退出/重启。
4. 卸载/重装和日志/secret 扫描。

**验证：** checklist 全部通过；真实 Windows 端到端记录。

## 执行顺序

```text
T1 → T2 → T3 → T4 → T5 → T6
T7 → T8 → T9 → T10 → T11 → T12
T6,T11 → T13
T6,T7 → T14 → T15
T15,T14 → T16
T1–T16 → T17
```
