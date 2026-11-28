# BinERP macOS ERP Shell Plan

## 架构概览

本次只改 macOS 客户端，不碰服务端、Helper 协议和 Web 管理端。

应用从“MenuBarExtra 单一场景”调整为“单主窗口 + 菜单栏快捷入口”：

- **App 场景层**：单个 `Window` 作为 ERP 主窗口，`MenuBarExtra` 作为快捷控制入口；`AppDelegate` 负责关闭窗口不退出、Dock 重开和退出应用。
- **窗口协调层**：`MainWindowBridge` 持有主窗口引用，统一处理显示、隐藏、最小尺寸和关闭拦截，供菜单栏、Dock 和登录流程使用。
- **会话层**：`AppModel` 增加会话阶段（恢复中/未登录/已登录）、邮箱、设备详情和 Helper 版本；登录成功后与原设备注册、连接逻辑衔接。
- **认证层**：`OIDCLogin` 保留原 loopback 回调服务器，但把外部浏览器替换为 `ASWebAuthenticationSession` 系统应用内授权面板。
- **界面层**：根视图根据会话阶段显示登录页或 ERP 外壳；已登录外壳采用 `NavigationSplitView`，首版包含首页、设备、账号、设置。
- **菜单栏层**：保留连接/断开、状态、登录、打开主窗口、设置和退出；与主窗口共享同一个 `AppModel` 和窗口桥。

数据流：

```text
App 启动
→ AppModel 读取 Keychain 会话
→ 恢复中
→ 有 token：签名请求 /api/device/status
   ├─ 成功/网络失败 → 已登录（离线时保留会话）
   └─ 401 → 清理会话 → 未登录
→ RootView 显示登录页或 ERP 外壳

登录
→ 主窗口登录页
→ OIDCLogin 启动 loopback listener
→ ASWebAuthenticationSession 展示 IdP
→ IdP 回调 127.0.0.1:53682
→ 交换 token + 设备注册
→ 关闭授权面板 → 已登录 → 首页 → 自动连接
```

## 核心数据结构

### SessionPhase

```swift
enum SessionPhase {
    case restoring
    case signedOut
    case signedIn
}
```

用于根视图三态切换，避免启动时先闪登录页再进入主界面。

### AppSection

```swift
enum AppSection: String, CaseIterable, Identifiable {
    case home
    case device
    case account
    case settings
}
```

侧边栏数据源。后续 ERP 模块只需新增 case 和对应视图分支。

### AppModel 新增状态

```swift
@Published var sessionPhase: SessionPhase
@Published var email: String
@Published var deviceName: String
@Published var credentialID: String?
@Published var credentialExpiresAt: Int64?
@Published var lastSeenAt: Int64?
@Published var lastNetworkID: String?
@Published var helperVersion: String?
@Published var requestedSection: AppSection?
```

保留现有 `running/ready/busy/message/loggedIn/userName/serverURL/...`。其中 `loggedIn` 继续表示 token 是否存在，`sessionPhase` 负责界面呈现。

### AuthSession

```swift
struct AuthSession {
    let token: String
    let username: String
    let email: String
}
```

登录成功后 token/username/email 写入 Keychain。

### MainWindowBridge

```swift
@MainActor
final class MainWindowBridge {
    static let shared = MainWindowBridge()
    weak var window: NSWindow?
    var isVisible: Bool { get }
    func install(_ window: NSWindow)
    func show()
    func hide()
    func toggle()
    func currentPresentationAnchor() -> NSWindow?
}
```

窗口桥同时实现：

- `NSWindowDelegate.windowShouldClose`：隐藏窗口并返回 `false`，避免销毁主窗口。
- 最小尺寸 `960×640`，默认 `1180×760`。
- `NSApplicationDelegate.applicationShouldHandleReopen`：Dock 点击时显示主窗口。
- 应用退出时放行窗口关闭。

### OIDCLogin

```swift
final class OIDCLogin: NSObject, ASWebAuthenticationPresentationContextProviding {
    init(
        baseURL: String,
        presentationAnchor: @escaping () -> NSWindow?,
        completion: @escaping (Result<AuthSession, Error>) -> Void
    )
    func start()
    func cancel()
}
```

内部组成：

- 现有 `NWListener` loopback 服务器，端口 `127.0.0.1:53682`。
- `ASWebAuthenticationSession` 系统应用内授权面板。
- 超时、用户取消、IdP 错误、state 不匹配统一通过 completion 返回。
- 登录交换成功后先 `finish(.success)`，再 `authSession.cancel()` 关闭面板。

## 模块设计

### App 场景层（`BinERPApp.swift`）

**职责：** 声明主窗口、菜单栏场景和全局环境对象。

**实现：**

- `@NSApplicationDelegateAdaptor(AppDelegate.self)` 接入 AppDelegate。
- 主窗口：

```swift
Window("BinERP", id: "main") {
    RootView()
        .environmentObject(model)
        .background(MainWindowAccessor())
}
.defaultSize(width: 1180, height: 760)
.windowResizability(.contentMinSize)
```

- 保留 `MenuBarExtra`，菜单内容复用 `MenuContent`。
- 删除旧的独立 `Window("BinERP 设置", id: "settings")`。
- Info.plist 移除 `LSUIElement=true`，让 App 拥有 Dock 图标。

### AppDelegate

**职责：** 管理应用生命周期与 macOS 默认行为差异。

**实现：**

- `applicationShouldTerminateAfterLastWindowClosed` 返回 `false`。
- `applicationShouldHandleReopen` 调用 `MainWindowBridge.shared.show()`。
- `applicationWillTerminate` 标记退出中，允许主窗口真正关闭。

### 窗口访问与协调（`MainWindowBridge.swift`）

**职责：** 让 SwiftUI 和 AppKit 都能可靠地显示/隐藏主窗口。

**实现：**

- `MainWindowAccessor: NSViewRepresentable` 在视图挂载后取得 `view.window`，调用 `MainWindowBridge.shared.install(window)`。
- `MainWindowBridge` 设置窗口代理、最小尺寸、`isReleasedWhenClosed = false`。
- 关闭按钮拦截为隐藏；菜单栏和 Dock 共用 `show()`。
- 登录前若窗口不可见，先 `show()` 再启动系统授权面板。

### 会话与连接模型（`AppModel.swift`）

**职责：** 保持现有登录、设备注册、连接、状态轮询和 Helper 集成，同时增加 UI 所需状态。

**实现：**

- 初始化：
  - 读取 `serverURL`、token、username、email。
  - 有 token 时 `sessionPhase = .restoring`，无 token 时 `.signedOut`。
  - 加载设备密钥、启动 2 秒 Helper 刷新和 10 秒状态检查。
- `bootstrap()`：
  - 刷新 Helper。
  - 有 token 时请求设备状态。
  - 401 清会话并进入 `.signedOut`。
  - 成功、设备禁用、网络失败均进入 `.signedIn`，由具体页面展示离线/禁用状态。
- `login()`：
  - 校验服务地址。
  - 使用 `MainWindowBridge.shared.currentPresentationAnchor()` 构造 `OIDCLogin`。
  - 成功后保存 Keychain、`sessionPhase = .signedIn`、自动注册并连接。
  - 失败后保持 `.signedOut`，`message` 提供可读错误。
- `logout()`：
  - 停止隧道、调用 `/api/logout`、清 Keychain。
  - `sessionPhase = .signedOut`，清空设备详情。
- `updateServerURL()`：
  - 校验 http/https。
  - 更新 `APIClient`。
  - 已登录时停止隧道、清会话并回到登录页。
- `checkDeviceStatus()` 扩展：把 `networkID`、`credentialID`、`credentialExpiresAt`、`lastSeenAt` 写入 published 状态，供设备页和首页展示。
- `refreshHelper()` 扩展：保存 `helperVersion`。
- 所有状态变更保持 MainActor 隔离。

### 认证层（`OIDCLogin.swift`）

**职责：** 用系统应用内授权面板完成 OIDC，不再调用 `NSWorkspace.open`。

**实现：**

1. 请求 `/api/auth/start` 获取 `authorize_url` 和 `state`。
2. 启动 `127.0.0.1:53682` loopback listener。
3. 监听器 ready 后创建 `ASWebAuthenticationSession`：
   - `url` 为 authorize URL。
   - `callbackURLScheme: nil`，由 loopback 服务器接收回调，App 主动 cancel 面板。
   - `prefersEphemeralWebBrowserSession = false`，复用企业 SSO Cookie。
   - `presentationContextProvider = self`，返回主窗口。
4. IdP 回调命中本地 listener：
   - 校验 state。
   - POST `/api/auth/callback` 交换 token。
   - 响应用户一个简短成功页。
   - 完成登录并关闭授权面板。
5. 用户关闭面板、超时、IdP 返回 error、服务端交换失败都产生明确错误。
6. `finish` 幂等，统一清理 listener、超时任务和授权面板。

### 登录页（`LoginView.swift`）

**职责：** 未登录时的完整应用内入口。

**布局：**

- 居中品牌区：App 图标、BinERP、说明文字“使用公司账号登录”。
- 当前服务地址展示 + “修改”展开 `ServerAddressEditor`。
- 主按钮“登录公司账号”；进行中显示 ProgressView。
- 错误条、Helper 未安装提示。
- 底部说明：员工账号由公司统一身份提供。

**行为：**

- 登录按钮调用 `model.login()`。
- 服务地址保存后立即重建 API client；若地址变化且存在残留会话，则回登录态。
- 禁止重复点击；登录失败可原地重试。

### ERP 外壳（`MainShellView.swift`）

**职责：** 已登录后的主界面框架。

**实现：**

- `NavigationSplitView`：
  - Sidebar：品牌、账号、四个 `AppSection` 条目，使用 SF Symbols。
  - Detail：根据 selection 切换首页、设备、账号、设置。
- 最小宽度 960。
- 工具栏展示当前连接状态和“刷新”按钮。
- 监听 `model.requestedSection`：菜单栏点击“设置”时切换 selection 并清空请求。
- 登录成功或会话恢复后默认选择首页。
- 侧边栏可折叠，全屏时保持可用。

### 首页（`HomeView.swift`）

**职责：** VPN 主操作与关键状态。

**内容：**

- 顶部连接卡：
  - 状态徽标（已连接/同步中/未连接/已禁用/已撤销/Helper 缺失）。
  - 网络名、虚拟 IP。
  - 主按钮连接/断开；busy 时禁用。
  - 最近错误或 `controlNotice` 横幅。
- 指标网格：网络、虚拟 IP、凭据到期、最近在线。
- Helper 状态条：已安装版本或安装引导。
- 设备禁用/撤销时按钮禁用，展示管理员操作提示。

### 设备页（`DeviceView.swift`）

**职责：** 当前 Mac 的只读设备信息。

**字段：**

- 设备名称、设备 ID、平台。
- 状态、所属网络、虚拟 IP。
- 凭据 ID、凭据到期时间。
- 最近在线。
- 注册状态说明。

**边界：** 不提供切网、改 IP、轮换、撤销、禁用等管理员操作。

### 账号页（`AccountView.swift`）

**职责：** OIDC 身份与会话。

**字段：**

- 用户名、邮箱。
- 登录状态、设备状态。
- 退出登录按钮；退出时二次确认（隧道会断开）。

**边界：** 不显示 token、Cookie、公钥以外的敏感信息。

### 设置页（`SettingsView.swift`）

**职责：** 应用级配置，替代旧独立设置窗口。

**内容：**

- 服务地址：`ServerAddressEditor`，保存即生效。
- Helper：安装状态、版本、socket 路径、重新检测按钮、安装说明。
- 应用版本。
- 退出登录。

### 菜单栏（`MenuContent.swift`）

**职责：** 常驻快捷控制。

**菜单项：**

- 状态、网络/IP、账号。
- 打开主窗口。
- 登录公司账号（显示主窗口登录页）。
- 退出登录。
- 连接/断开。
- 刷新状态。
- 设置…（显示主窗口并切到设置页）。
- 退出应用。

### 共享组件

- `ServerAddressEditor`：服务地址输入、校验、保存，登录页和设置页复用。
- `ConnectionStatusBadge`：统一状态颜色/文案。
- `MetricTile`：首页指标卡。
- `DetailRow`：设备/账号信息行。
- `InfoBanner`：错误、警告、成功提示。

## 模块交互

### 启动恢复

```text
BinERPApp 创建 AppModel
→ AppModel 读取 Keychain
→ RootView 显示 restoring
→ bootstrap 刷新 Helper
→ 有 token 时 checkDeviceStatus
→ 成功/网络错误：signedIn
→ 401/设备不可用：清理或 signedOut
→ RootView 显示 MainShellView 或 LoginView
```

### 登录

```text
LoginView 登录按钮
→ AppModel.login
→ MainWindowBridge 确保主窗口可见
→ OIDCLogin 启动 loopback + ASWebAuthenticationSession
→ IdP 回调
→ 交换 token
→ Keychain 保存会话与邮箱
→ register + connect
→ sessionPhase = signedIn
→ MainShell 首页
```

### 菜单栏

```text
MenuBarExtra 状态
→ model.running / statusText
→ “打开主窗口” → MainWindowBridge.show
→ “设置” → requestedSection = settings + show
→ “连接” → model.connect
→ “登录” → MainWindowBridge.show（RootView 显示登录页）
```

### 创建/关闭/重开窗口

```text
WindowAccessor 取得 NSWindow
→ MainWindowBridge.install
→ 关闭按钮 → hide()
→ Dock 重开 → AppDelegate.applicationShouldHandleReopen → show()
→ 菜单栏 → show()
→ 真正退出 → applicationWillTerminate → 放行关闭
```

## 文件组织

```text
mac/App/
├── Info.plist                          — 移除 LSUIElement
└── Sources/
    ├── BinERPApp.swift                 — Window + MenuBarExtra 场景
    ├── AppDelegate.swift               — 退出/重开策略
    ├── AppModel.swift                  — 会话、连接、设备状态
    ├── MainWindowBridge.swift          — NSWindow 协调与访问器
    ├── OIDCLogin.swift                 — loopback + ASWebAuthenticationSession
    ├── APIClient.swift                 — 复用，新增邮箱字段透传
    ├── DeviceIdentity.swift            — 不变
    ├── HelperClient.swift              — 不变
    ├── Keychain.swift                  — 不变
    ├── AppSection.swift                — 导航枚举
    ├── Views/
    │   ├── RootView.swift
    │   ├── LoginView.swift
    │   ├── MainShellView.swift
    │   ├── HomeView.swift
    │   ├── DeviceView.swift
    │   ├── AccountView.swift
    │   ├── SettingsView.swift
    │   ├── MenuContent.swift
    │   └── Components/
    │       ├── ServerAddressEditor.swift
    │       ├── ConnectionStatusBadge.swift
    │       ├── MetricTile.swift
    │       ├── DetailRow.swift
    │       └── InfoBanner.swift
    └── ...
```

`mac/build.sh` 改为递归收集 `Sources/**/*.swift`，并链接 `AuthenticationServices`：

```bash
find "$APP_SRC/Sources" -name '*.swift' -print | sort
-framework AuthenticationServices
```

## 技术决策

| 决策点 | 选择 | 理由 |
|--------|------|------|
| 登录呈现 | ASWebAuthenticationSession + 现有 loopback | 满足应用内体验，不把 OIDC token 交给 WebView/App 自己渲染；不改变服务端 redirect 配置 |
| 应用内浏览器回调 | `callbackURLScheme=nil`，本地 listener 收到 code 后主动 cancel | 现有 IdP 只允许 loopback HTTP，不引入自定义 scheme 注册 |
| 主窗口数量 | 单 `Window` | ERP 主界面不应产生多窗口歧义 |
| 关闭行为 | 隐藏窗口、不退出 | VPN 需要继续运行，菜单栏和 Dock 可重开 |
| 设置位置 | 主窗口内 | 用户要求完整 ERP 界面，去掉独立小窗 |
| 导航 | NavigationSplitView + AppSection enum | 原生 macOS，未来扩展只需加 case |
| 视觉 | 原生 macOS 控件与材质 | 用户选择原生风格，减少自绘 |
| 状态源 | 单 AppModel | 主窗口、登录页、菜单栏共享同一状态 |
| 邮箱存储 | Keychain | 会话关联信息，避免 UserDefaults |
| 服务端/Helper | 不改 | 本次只重构客户端壳层，控制风险 |

## 风险与验证

| 风险 | 处理 |
|------|------|
| ASWebAuthenticationSession 对 loopback HTTP 回调不会自动 dismiss | 本地 listener 收到 code 后由 App 主动 `cancel()`；手工验证 IdP 登录 |
| 企业 IdP 禁止系统授权面板或要求特殊 SSO | 登录失败必须可读并保留重试；不静默降级到外部浏览器 |
| 关闭窗口拦截影响 Cmd+Q | `applicationWillTerminate` 标记退出，允许真正关闭 |
| SwiftUI `Window` 场景启动时未显示 | 使用 AppDelegate/Dock/菜单桥兜底，并在首次启动检查窗口可见性 |
| 主窗口和菜单栏并发操作 | 所有状态修改 MainActor；busy/statusCheckInFlight 防重入 |
| ad-hoc 重建后 Keychain 提示 | 已知限制；开发阶段允许重新授权，正式分发前做稳定签名 |

## 测试策略

- `mac/build.sh` universal 构建通过。
- App 启动后出现 Dock 图标、主窗口和菜单栏图标。
- 登录页保存服务地址、点击登录、系统授权面板出现、无外部浏览器跳转。
- 登录成功后进入首页，设备注册/连接沿用既有链路。
- 关闭主窗口后进程仍在，Dock/菜单栏可重开；全屏/退出全屏状态正常。
- 退出登录后回到登录页，隧道停止，Keychain 会话清除。
- 菜单栏连接/断开、打开设置与主窗口状态一致。
- Helper 未安装/已安装、设备禁用/撤销、网络不可达的提示可读。
- 现有 Helper `go test`、服务端测试和 macOS 构建保持通过。

## 实现调整（2026-11-28）

实际实现将主窗口从 SwiftUI `Window`/`WindowGroup` 场景改为 `AppDelegate + MainWindowController` 直接管理单个 `NSWindow`：

- 原因：`Window` 不会在启动时稳定自动出现；`WindowGroup` 在关闭/重开后可能创建第二个窗口，并受状态恢复影响。
- 结果：`BinERPApp` 只保留 `MenuBarExtra` 场景；`AppDelegate` 在启动时创建唯一主窗口，`MainWindowBridge` 负责关闭隐藏、Dock/菜单重开、全屏和最小尺寸。
- `RootView` 仍由 `NSHostingController` 承载，所有 SwiftUI 页面、AppModel 和 Helper 逻辑保持不变。
- `MainWindowAccessor` 不再需要，已移除。
- Helper 的 EasyTier core 使用独立本地端口：监听 `127.0.0.1:13020`、RPC `127.0.0.1:15889`，避免与 root 运行的 POC EasyTier 端口冲突。
- 连接成功后重置 App 的 credential/network/IP 比较基线，避免把本次签发误判为管理员轮换。

该调整只影响窗口创建方式，不改变 spec 的单窗口、关闭不退出、Dock/菜单栏重开和全屏行为。
