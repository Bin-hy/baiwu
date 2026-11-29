# 百务 Windows 客户端

## 下载

| 架构 | 安装包 | 校验 |
|------|--------|------|
| x64 | [BAIWU-Windows-x64.msi](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Windows-x64.msi) | [SHA-256](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Windows-x64.msi.sha256) |
| ARM64 | [BAIWU-Windows-arm64.msi](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Windows-arm64.msi) | [SHA-256](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Windows-arm64.msi.sha256) |

## 组成

- `ui/`：Tauri 2 + Vue 3 客户端与托盘
- `ui/src-tauri/`：Rust 安全/API/OIDC/Credential Manager 和 Service pipe client
- `service/`：Go Windows Service，验证 profile 并管理 Wintun/EasyTier core
- `installer/main.wxs`：Tauri MSI 中的服务安装 fragment
- `build.ps1`：下载 EasyTier Windows core、编译 Service、构建 x64/ARM64 MSI

## 前置条件

- Windows 10 22H2 / Windows 11
- Go 1.26.5
- Node.js 22
- Rust stable + MSVC target
- Tauri 2 CLI（`windows/ui` 内 `npm install`）
- EasyTier 2.7.1 Windows zip 和 WebView2 Runtime

## 构建

```powershell
# x64
.\windows\build.ps1 -Arch x64

# ARM64
.\windows\build.ps1 -Arch arm64
```

产物：`windows/dist/BAIWU-Windows-x64.msi` 或 `BAIWU-Windows-arm64.msi`。

## 运行结构

```text
BAIWU.exe（普通用户）
  ├─ Credential Manager：设备私钥 / session
  ├─ BFF：OIDC、设备注册、签名 profile/status
  └─ \\.\pipe\baiwu-service
        └─ BAIWU Service（LocalSystem）
              ├─ profile 验签 / trust pin
              └─ easytier-core.exe + wintun.dll
```

数据：

- Service 配置/trust/日志：`%ProgramData%\BAIWU`
- 用户非敏感设置：`%AppData%\BAIWU\settings.json`
- 设备密钥/会话：Windows Credential Manager

## 安全边界

- UI 不在 WebView 中持有 token 或设备私钥；API 和签名在 Rust Core 中完成。
- Service 只接收已签名 profile，不持有用户 token 或设备私钥。
- 日志不包含 credential、OIDC token、设备私钥或完整 profile。
- 一期 MSI 未做 Authenticode/EV 签名，SmartScreen 可能显示未知发布者。

## 已知限制

- 一期不做自动更新；升级用新 MSI 覆盖安装。
- 不做 ERP 工作台、全局默认路由、系统 DNS 修改或 Windows Server。
- 首次安装需要管理员授权；日常连接不需要 UAC。
