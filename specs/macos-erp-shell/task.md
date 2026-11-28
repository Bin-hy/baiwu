# BinERP macOS ERP Shell Tasks

## 文件清单

| 操作 | 文件 | 职责 |
|------|------|------|
| 修改 | `mac/App/Info.plist` | 移除 `LSUIElement`，恢复 Dock 图标 |
| 修改 | `mac/build.sh` | 递归收集 Swift 文件，链接 AuthenticationServices |
| 新建 | `mac/App/Sources/Models/AppSection.swift` | `SessionPhase`、`AppSection` |
| 新建 | `mac/App/Sources/MainWindowBridge.swift` | 主窗口引用、显示/隐藏、关闭拦截、访问器 |
| 新建 | `mac/App/Sources/AppDelegate.swift` | 最后窗口关闭不退出、Dock 重开、退出放行 |
| 修改 | `mac/App/Sources/OIDCLogin.swift` | 系统应用内授权面板替代外部浏览器 |
| 修改 | `mac/App/Sources/AppModel.swift` | 会话阶段、邮箱、设备详情、Helper 版本、菜单请求 |
| 新建 | `mac/App/Sources/Views/Components/InfoBanner.swift` | 通用提示条 |
| 新建 | `mac/App/Sources/Views/Components/ConnectionStatusBadge.swift` | 连接状态徽标 |
| 新建 | `mac/App/Sources/Views/Components/MetricTile.swift` | 首页指标卡 |
| 新建 | `mac/App/Sources/Views/Components/DetailRow.swift` | 设备/账号信息行 |
| 新建 | `mac/App/Sources/Views/Components/ServerAddressEditor.swift` | 服务地址编辑与校验 |
| 新建 | `mac/App/Sources/Views/LoginView.swift` | 登录页 |
| 新建 | `mac/App/Sources/Views/HomeView.swift` | VPN 首页 |
| 新建 | `mac/App/Sources/Views/DeviceView.swift` | 当前设备只读详情 |
| 新建 | `mac/App/Sources/Views/AccountView.swift` | 账号与会话 |
| 新建 | `mac/App/Sources/Views/SettingsView.swift` | 主窗口内设置页 |
| 新建 | `mac/App/Sources/Views/MainShellView.swift` | ERP 侧边栏外壳 |
| 新建 | `mac/App/Sources/Views/RootView.swift` | 会话三态根视图 |
| 新建 | `mac/App/Sources/Views/MenuContent.swift` | 菜单栏快捷控制 |
| 删除 | `mac/App/Sources/SettingsView.swift` | 旧独立设置窗口 |
| 修改 | `mac/App/Sources/BinERPApp.swift` | 主窗口 + 菜单栏场景 |

## T1: 构建配置与 Dock 图标

**文件：** `mac/App/Info.plist`、`mac/build.sh`  
**依赖：** 无  
**步骤：**
1. 从 `Info.plist` 删除 `LSUIElement` 键。
2. 在 `build.sh` 中用 `find "$APP_SRC/Sources" -name '*.swift' | sort` 递归收集 Swift 文件，兼容路径空格。
3. 在两个架构的 `swiftc` 命令中加入 `-framework AuthenticationServices`。
4. 保持 App/Helper universal 构建、ad-hoc 签名和输出路径不变。

**验证：** `plutil -lint mac/App/Info.plist` 通过；`bash -n mac/build.sh` 通过；当前代码执行 `mac/build.sh` 仍可构建。

## T2: 会话与导航模型

**文件：** `mac/App/Sources/Models/AppSection.swift`  
**依赖：** 无  
**步骤：**
1. 定义 `SessionPhase`：`restoring`、`signedOut`、`signedIn`。
2. 定义 `AppSection: String, CaseIterable, Identifiable`：首页、设备、账号、设置。
3. 为每个 case 提供 `id`、标题和 SF Symbol 名称。
4. 不引入任何 ERP 业务模块。

**验证：** `swiftc -typecheck mac/App/Sources/Models/AppSection.swift` 通过。

## T3: 主窗口桥与访问器

**文件：** `mac/App/Sources/MainWindowBridge.swift`  
**依赖：** T1  
**步骤：**
1. 定义 `@MainActor final class MainWindowBridge`，单例、弱引用 `NSWindow`。
2. 实现 `install`：保存窗口、设置最小尺寸 960×640、`isReleasedWhenClosed = false`。
3. 设置窗口代理：`windowShouldClose` 隐藏窗口并返回 `false`；应用退出中放行。
4. 实现 `show`、`hide`、`toggle`、`currentPresentationAnchor`。
5. 定义 `MainWindowAccessor: NSViewRepresentable`，视图挂载后把 `view.window` 注册到桥。

**验证：** `swiftc -typecheck` 该文件（AppKit/SwiftUI SDK）通过；不含编译警告级错误。

## T4: 应用生命周期

**文件：** `mac/App/Sources/AppDelegate.swift`  
**依赖：** T3  
**步骤：**
1. 定义 `AppDelegate: NSObject, NSApplicationDelegate`。
2. `applicationShouldTerminateAfterLastWindowClosed` 返回 `false`。
3. `applicationShouldHandleReopen` 调用 `MainWindowBridge.shared.show()` 并返回 `true`。
4. `applicationWillTerminate` 标记退出，允许主窗口真正关闭。
5. 保持应用退出只通过菜单“退出”触发。

**验证：** `swiftc -typecheck AppDelegate.swift MainWindowBridge.swift` 通过。

## T5: 系统应用内 OIDC

**文件：** `mac/App/Sources/OIDCLogin.swift`  
**依赖：** T1、T2  
**步骤：**
1. 导入 `AuthenticationServices`；类改为继承 `NSObject` 并实现 `ASWebAuthenticationPresentationContextProviding`。
2. 构造参数增加 `presentationAnchor: () -> NSWindow?`。
3. 保留 `/api/auth/start` 请求和 `127.0.0.1:53682` 的 `NWListener`。
4. listener ready 后创建并持有 `ASWebAuthenticationSession`，`callbackURLScheme` 传 `nil`，`prefersEphemeralWebBrowserSession = false`。
5. 本地收到 code 后校验 state、交换 token、响应成功页，先完成登录再 `authSession.cancel()`。
6. 用户关闭面板、超时、IdP error、交换失败、无可展示窗口都产生可读错误。
7. `finish` 幂等，清理 listener、timeout、authorization session。
8. 删除所有 `NSWorkspace.shared.open` 调用。

**验证：** `swiftc -typecheck` OIDCLogin + APIClient + DeviceIdentity + Keychain 通过；代码中无外部浏览器调用。

## T6: AppModel 会话与设备状态

**文件：** `mac/App/Sources/AppModel.swift`  
**依赖：** T2、T3、T5  
**步骤：**
1. 增加 `@Published sessionPhase`、`email`、`deviceName`、`credentialID`、`credentialExpiresAt`、`lastSeenAt`、`lastNetworkID`、`helperVersion`、`requestedSection`。
2. 初始化读取 Keychain `email`；有 token 时 `.restoring`，否则 `.signedOut`。
3. `bootstrap`：刷新 Helper；有 token 时检查设备状态；401 清会话；成功/网络失败进入 `.signedIn`。
4. `login`：确保主窗口可见，构造带 presentationAnchor 的 `OIDCLogin`；成功后保存 token/username/email，进入 `.signedIn` 并注册连接。
5. `logout`/`clearLocalSession`：停止隧道、清 Keychain、清设备展示字段、进入 `.signedOut`。
6. `checkDeviceStatus`：把 networkId、credentialId、expiresAt、lastSeenAt 写入 published 字段。
7. `refreshHelper`：保存 Helper 版本。
8. 所有状态修改保持 `@MainActor`。

**验证：** `swiftc -typecheck` AppModel + 所有支撑文件（不含 Views）通过；无新增 UserDefaults 存储 token/邮箱。

## T7: 共享 UI 组件

**文件：** `mac/App/Sources/Views/Components/*.swift`  
**依赖：** T2、T6  
**步骤：**
1. `InfoBanner`：info/warning/error/success 四种样式。
2. `ConnectionStatusBadge`：根据 `SessionPhase`、设备状态、running/ready/busy/helper 展示统一状态。
3. `MetricTile`：标题、值、辅助说明、SF Symbol。
4. `DetailRow`：标签、值、可选等宽样式。
5. `ServerAddressEditor`：绑定 URL、校验 http/https、保存回调、错误展示。
6. 全部使用原生 macOS 控件和系统颜色，不引入自定义图片资源。

**验证：** 对所有 Components 执行 `swiftc -typecheck` 通过；`ServerAddressEditor` 同时可被登录页和设置页引用。

## T8: 登录页

**文件：** `mac/App/Sources/Views/LoginView.swift`  
**依赖：** T6、T7  
**步骤：**
1. 居中品牌区：App 图标、BinERP、说明“使用公司账号登录”。
2. 显示当前服务地址，可展开 `ServerAddressEditor` 修改。
3. 主按钮调用 `model.login()`；登录中显示 ProgressView 并禁用重复点击。
4. 显示 `model.message` 错误、Helper 未安装提示、重试入口。
5. 无本地密码输入框。
6. 使用系统背景/材质和 SF Symbols，保持原生视觉。

**验证：** 单独 typecheck LoginView + Components + AppModel 通过；界面无外部浏览器按钮。

## T9: 首页

**文件：** `mac/App/Sources/Views/HomeView.swift`  
**依赖：** T6、T7  
**步骤：**
1. 顶部连接卡展示状态徽标、网络名、虚拟 IP、主连接/断开按钮。
2. busy 时禁用按钮；设备禁用/撤销时展示原因并禁用连接。
3. 指标网格：网络、虚拟 IP、凭据到期、最近在线。
4. 展示 `message` / `controlNotice` 信息条。
5. Helper 未安装时展示设置页引导。
6. 不出现管理员操作。

**验证：** typecheck 通过；用 mock 数据预览检查已连接、未连接、禁用、Helper 缺失四种状态。

## T10: 设备页

**文件：** `mac/App/Sources/Views/DeviceView.swift`  
**依赖：** T6、T7  
**步骤：**
1. 展示设备名称、设备 ID、平台、状态、所属网络、虚拟 IP。
2. 展示凭据 ID、凭据到期时间、最近在线。
3. 网络名称缺失时显示网络 ID 或“未分配”，不伪造名称。
4. 仅读展示，不加入切网、改 IP、轮换、撤销按钮。
5. 加载中/字段缺失有占位文案。

**验证：** typecheck 通过；页面不包含任何管理员操作调用。

## T11: 账号页

**文件：** `mac/App/Sources/Views/AccountView.swift`  
**依赖：** T6、T7  
**步骤：**
1. 展示用户名、邮箱、登录状态、设备状态。
2. 提供退出登录按钮，点击前二次确认并说明会断开隧道。
3. 不展示 token、Cookie、设备私钥。
4. 邮箱缺失时显示“未知”，不伪造。

**验证：** typecheck 通过；退出按钮调用现有 `model.logout()`。

## T12: 主窗口内设置页

**文件：** `mac/App/Sources/Views/SettingsView.swift`（新建）、`mac/App/Sources/SettingsView.swift`（稍后删除）  
**依赖：** T6、T7  
**步骤：**
1. 新建主窗口版设置页：服务地址、Helper 状态/版本/socket、应用版本、退出登录。
2. 服务地址使用 `ServerAddressEditor`；保存调用 `model.updateServerURL`。
3. 提供 Helper 重新检测按钮，调用 `model.refreshNow()`。
4. Helper 未安装时展示安装说明和终端命令。
5. 不实现开机自启或自动更新。
6. 暂不删除旧根目录 `SettingsView.swift`，避免此任务阶段破坏旧场景；在 T16 删除。

**验证：** typecheck 新 SettingsView + Components + AppModel 通过；页面不依赖独立 `Window` 场景。

## T13: ERP 外壳与侧边栏

**文件：** `mac/App/Sources/Views/MainShellView.swift`  
**依赖：** T8–T12  
**步骤：**
1. 使用 `NavigationSplitView`，Sidebar 展示品牌、账号和四个 `AppSection`。
2. Detail 根据 selection 切换 Home/Device/Account/Settings。
3. 工具栏展示连接状态和刷新按钮。
4. 监听 `model.requestedSection`：切换 selection 后清空请求。
5. 侧边栏可折叠；默认选择首页；保持最小窗口尺寸可用。
6. 使用旧版 `onChange(of:perform:)` 兼容 macOS 13。

**验证：** typecheck MainShell + 四个页面通过；切换 selection 正确更新 Detail。

## T14: 根视图

**文件：** `mac/App/Sources/Views/RootView.swift`  
**依赖：** T8、T13  
**步骤：**
1. `.restoring` 显示加载态（品牌 + ProgressView）。
2. `.signedOut` 显示 LoginView。
3. `.signedIn` 显示 MainShellView。
4. 根视图挂载时由 App 层附加 `MainWindowAccessor`（在 T16 接入）。
5. 不缓存旧会话内容。

**验证：** typecheck RootView + LoginView + MainShell 通过；三种会话阶段映射正确。

## T15: 菜单栏内容

**文件：** `mac/App/Sources/Views/MenuContent.swift`  
**依赖：** T6、T13  
**步骤：**
1. 展示状态、网络/IP、账号、Helper 状态。
2. 增加“打开主窗口”，调用 `MainWindowBridge.shared.show()`。
3. “登录公司账号”打开主窗口登录页，不直接启动授权面板。
4. “设置…”设置 `model.requestedSection = .settings` 并显示主窗口。
5. 保留退出登录、连接/断开、刷新、退出应用。
6. 不再使用 `openWindow` 或独立设置窗口。

**验证：** typecheck MenuContent + AppModel + MainWindowBridge 通过；无 `openWindow(id: "settings")`。

## T16: 场景整合

**文件：** `mac/App/Sources/BinERPApp.swift`、删除 `mac/App/Sources/SettingsView.swift`  
**依赖：** T14、T15  
**步骤：**
1. 添加 `@NSApplicationDelegateAdaptor(AppDelegate.self)`。
2. 移除 `MenuContent` 结构体定义，改为引用 Views 中的新文件。
3. 主场景改为单个 `Window("BinERP", id: "main")`，内容为 `RootView`，附加 `MainWindowAccessor`，设置默认尺寸和 `.contentMinSize`。
4. 保留 `MenuBarExtra`，使用新 MenuContent。
5. 删除旧 `Window("BinERP 设置", id: "settings")`。
6. 删除根目录旧 `SettingsView.swift`。
7. 确认 Info.plist 不再隐藏 Dock 图标。

**验证：** `mac/build.sh` 完整构建通过；产物包含 Dock 图标、主窗口和菜单栏场景。

## T17: 构建与窗口验收

**文件：** 无新增  
**依赖：** T16  
**步骤：**
1. 执行 `mac/build.sh`，确认 arm64 + x86_64 产物通过。
2. 启动 App，确认 Dock 图标、主窗口、菜单栏图标同时存在。
3. 关闭主窗口，确认进程和 Helper 状态仍在；通过 Dock 和菜单栏重开。
4. 进入全屏、退出全屏、调整窗口尺寸。
5. 未登录时确认登录页、服务地址编辑和错误提示。
6. 已登录时确认四个侧边栏页面可切换。

**验证：** 上述行为可观察通过；App 无崩溃、无重复窗口。

## T18: 登录与状态回归

**文件：** 无新增  
**依赖：** T17  
**步骤：**
1. 点击登录，确认出现系统应用内 OIDC 面板，不打开外部浏览器。
2. 完成或取消登录，确认返回 App 且状态正确。
3. 已登录后重启 App，确认会话恢复。
4. 管理员禁用/撤销/切网，确认 10 秒内状态提示。
5. 退出登录，确认回登录页、隧道停止、Keychain 会话清除。
6. 运行 `cd mac/Helper && go test ./...`、`go vet ./...`。

**验证：** 上述行为通过；Helper 测试通过；日志中无 token/邮箱/设备私钥。

## 执行顺序

```text
T1 → T2 → T3 → T4
        ↘ T5 → T6 → T7
                      ├→ T8  ┐
                      ├→ T9  │
                      ├→ T10 ├→ T13 → T14
                      ├→ T11 │
                      └→ T12 ┘
T13/T14 → T15 → T16 → T17 → T18
```

## 实现调整（2026-11-28）

- T3/T4/T16 的窗口实现改为 `AppDelegate + MainWindowController` 创建单个 `NSWindow`，不再使用 SwiftUI `Window`/`WindowGroup`。
- `BinERPApp` 只保留 `MenuBarExtra`；`RootView` 通过 `NSHostingController` 承载。
- `MainWindowAccessor` 已删除。
- 该调整解决启动不显示窗口和重开后出现第二个窗口的问题，任务验收目标不变。
