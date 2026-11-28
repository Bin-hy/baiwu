# 百务 Windows 核心客户端 Checklist

> 每一项通过运行代码、安装 MSI 或观察 Windows 行为验证。

## 实现完整性

- [ ] Go Service 在 Windows x64/ARM64 可编译（验证：`GOOS=windows GOARCH=amd64/arm64 go build`）
- [ ] 命名管道只接受允许的调用者（验证：允许用户成功、非授权进程被拒绝）
- [ ] Service 能验证 profile 签名和 trust pin（验证：golden vectors + 错误签名/错 key 被拒绝）
- [ ] Service 能启动/停止 `easytier-core.exe` 并清理 Job Object（验证：fake core 和真实 core 生命周期）
- [ ] Tauri UI 在 Windows 构建并启动（验证：cargo/Tauri build + MSI 安装）
- [ ] Vue 登录、首页、设置可操作（验证：窗口内完成登录、连接、断开、设置）
- [ ] 托盘可打开主窗口、连接、断开、退出（验证：Windows 托盘菜单）
- [ ] 关闭主窗口隐藏到托盘，退出应用停止隧道（验证：任务管理器和 Service 状态）
- [ ] x64/ARM64 MSI 均包含 UI、Service、core、Wintun（验证：MSI 内容检查）
- [ ] 安装时一次 UAC；日常连接不弹 UAC（验证：安装和连接各一次）
- [ ] 服务随系统启动但不自动建立隧道（验证：重启后无 core，登录后手动连接）
- [ ] 干净 Windows 10 安装时能检测/引导 WebView2 Runtime（验证：MSI 安装日志）

## 身份与 API

- [ ] 点击登录打开系统浏览器 yufu（验证：默认浏览器授权页）
- [ ] OIDC loopback state 校验通过（验证：正常回调登录成功）
- [ ] 设备注册为 `platform=windows`（验证：管理端设备平台字段）
- [ ] 设备 ID 使用 `win-` 前缀（验证：管理端设备列表）
- [ ] 设备 P-256 签名请求通过 BFF 校验（验证：profile/status 返回 200）
- [ ] token 和设备私钥只在 Credential Manager/Rust 内存（验证：日志/文件扫描）
- [ ] 关闭并重开 UI 可恢复已登录会话（验证：重新打开后进入首页）
- [ ] 登出清除 session，但保留设备注册（验证：登录页 + 管理端设备记录）

## 隧道与网络

- [ ] 连接后 Windows 获得企业虚拟 IP（验证：`ipconfig` 与 UI 一致）
- [ ] 能访问 `binhynet` 内目标（验证：ping/HTTP 到测试目标）
- [ ] 默认路由未被接管（验证：`route print` 默认路由不变）
- [ ] 系统 DNS 未被修改（验证：DNS 设置不变）
- [ ] 断开后 TUN/IP/路由清理（验证：`ipconfig`/`route print`）
- [ ] core 退出或 ready 超时，UI 不显示虚假“已连接”（验证：杀 core 后 UI 状态）
- [ ] 服务重启后 UI 能查询/恢复当前隧道状态（验证：重启 service）
- [ ] 退出 UI 后隧道停止，无孤儿 core（验证：任务管理器）

## 安全与信任

- [ ] profile 签名错误、设备 ID 不匹配、过期 profile 均被 Service 拒绝
- [ ] 首次连接 pin 后端公钥；相同后端后续正常连接
- [ ] 后端公钥变化返回 `profile_trust_mismatch`，不能静默替换
- [ ] 用户确认“信任并重连”后才更新 pin
- [ ] 切换后端会停止隧道、清除 session 并重新登录
- [ ] 命名管道不能由普通非授权进程调用 connect/stop
- [ ] 日志不包含 credential、OIDC token、设备私钥或完整 profile
- [ ] UI 设置能打开日志位置并展示可复制的诊断摘要
- [ ] 卸载后 Service、应用、ProgramData 配置和日志被清理（验证：卸载 smoke）
- [ ] 卸载/升级不删除用户 Credential Manager 中的设备密钥

## 服务端集成

- [ ] Windows 与 macOS 同时使用同一 BFF、yufu 和 `binhynet`
- [ ] 两端设备 IP 不同且设备记录正确
- [ ] 管理端显示 Windows 平台、最后在线和凭据状态
- [ ] 无 Windows 专用 API、数据库 schema 或服务端行为变化

## 编译与测试

- [ ] `go test ./...` 通过（service）
- [ ] Rust `cargo test` 通过（identity/API/oidc/pipe）
- [ ] Vue `npm run check && npm run build` 通过
- [ ] Tauri Windows build 通过
- [ ] x64/ARM64 MSI 在 Windows CI 构建成功
- [ ] MSI 安装/卸载 smoke 通过
- [ ] CI 产物通过架构检查
- [ ] 日志/安装包/源码无 secret

## 端到端场景

- [ ] 场景 1：干净 Windows 11 x64 → 安装 MSI → yufu 登录 → 连接 → 访问内网 → 断开
- [ ] 场景 2：Windows 10 22H2 → 同样完成登录、连接、状态轮询和退出
- [ ] 场景 3：Windows ARM64 安装 ARM64 MSI → 登录、连接、访问内网
- [ ] 场景 4：管理员禁用设备 → Windows 10 秒内停止隧道并显示原因
- [ ] 场景 5：后端公钥变化 → 显示信任不匹配 → 确认后重连
- [ ] 场景 6：卸载后重装 → 服务和隧道可恢复，设备身份仍可用
- [ ] 场景 7：core 崩溃/Service 重启/BFF 断网 → UI 不虚假已连接，可恢复
- [ ] 场景 8：Windows 与 mac 同时在线 → 两端互相 ping/访问
