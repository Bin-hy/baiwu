# 百务 Linux 客户端

## 下载

| 架构 | 安装包 | 校验 |
|------|--------|------|
| x64 | [BAIWU-Linux-x64.deb](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Linux-x64.deb) | [SHA-256](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Linux-x64.deb.sha256) |
| ARM64 | [BAIWU-Linux-arm64.deb](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Linux-arm64.deb) | [SHA-256](https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Linux-arm64.deb.sha256) |

支持 Ubuntu 22.04 与 24.04 LTS。amd64 与 arm64 包不能混装。

## 安装

```bash
sha256sum BAIWU-Linux-x64.deb
sudo apt install ./BAIWU-Linux-x64.deb
```

安装会创建并启动 `baiwu-helper.service`（systemd system unit）。日常登录和连接不需要 `sudo`。

数据位置：

- `/usr/bin/baiwu`：Tauri 客户端
- `/usr/lib/baiwu/`：Go Helper 与 EasyTier core
- `/run/baiwu/helper.sock`：UI 与 Helper 的 Unix socket
- `/var/lib/baiwu/`：profile 配置与 trust store
- `/var/log/baiwu/`：`helper.log` 与 `core.log`（0640 root:adm）
- `~/.config/baiwu/settings.json`：非敏感设置
- Secret Service 或 `~/.local/share/baiwu/credentials/`：设备密钥与会话

## 组成

- `ui/`：Tauri 2 + Vue 3 客户端
- `ui/src-tauri/`：Rust 安全/API/OIDC/凭据存储与 Unix socket 客户端
- `service/`：Go Helper，验签 profile、管理 trust 与 EasyTier core/TUN
- `packaging/`：systemd unit、tmpfiles、logrotate、deb 维护脚本
- `build.sh`：下载 EasyTier core、构建 Helper/UI、组装 deb

## 构建

前置条件：

- Ubuntu 22.04/24.04（或在 `ubuntu:22.04` 容器中构建，保证 glibc 2.35 基线）
- Go 1.26.5
- Node.js 22
- Rust stable
- Tauri 2 依赖：`libwebkit2gtk-4.1-dev`、`libayatana-appindicator3-dev`、`librsvg2-dev`、`libxdo-dev`、`libssl-dev`、`libdbus-1-dev`
- `dpkg-dev`、`unzip`、`readelf`、`python3`

```bash
./linux/build.sh --arch x64
# 或
./linux/build.sh --arch arm64
```

产物：

```text
linux/dist/BAIWU-Linux-x64.deb
linux/dist/BAIWU-Linux-x64.deb.sha256
```

构建脚本会检查：

- `BINERP_BASE_URL` 必须为 https；
- 版本由 `BINERP_VERSION` 注入；未提供时读取 `tauri.conf.json`；
- deb Architecture 与目标架构一致；
- UI 的最高 `GLIBC_` 符号不超过 2.35；
- deb 内包含 Helper、EasyTier core 和 systemd unit。

## 运行结构

```text
baiwu（普通用户）
  ├─ Secret Service / 0600 文件：设备密钥 / session
  ├─ BFF：OIDC、设备注册、签名 profile/status
  └─ /run/baiwu/helper.sock
        └─ baiwu-helper（systemd, root）
              ├─ profile 验签 / trust pin
              └─ easytier-core + TUN
```

## 安全边界

- UI 不在 WebView 中持有 token 或设备私钥；API 调用和签名在 Rust Core 完成。
- Helper 只接收已签名 profile，不持有用户 token 或设备私钥。
- socket 文件为 0666，但服务用 `SO_PEERCRED` 校验调用者：仅 root、`sudo`/`adm` 组和当前桌面会话用户可执行命令。
- credential 只通过子进程环境 `ET_CREDENTIAL` 传递，不写入 TOML、日志或磁盘。
- systemd 服务使用 `CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_RAW`，日志目录由 tmpfiles 以 setgid 方式创建。
- 日志不包含 credential、OIDC token、设备私钥或完整 profile。

## 已知限制

- 不在 apt 仓库分发；应用内检查更新，下载 deb 并校验 SHA-256 后交给软件中心/包管理器，dpkg 原地升级并保留 `/var/lib/baiwu`。
- 不做 ERP 工作台、无头 CLI、服务器/SSH 登录、Fedora/RHEL/Arch、AppImage/Flatpak/Snap。
- 不做全局默认路由接管、系统 DNS 修改或全局代理。
- GNOME 默认不显示托盘，需要 AppIndicator 扩展；没有托盘时主窗口和单实例仍可用。
- 没有 Secret Service 时会回退到 0600 文件存储，应用会提示降级。
- deb 未做包签名，首次安装请校验 SHA-256。
- 卸载清理系统级服务、配置和日志；用户级设备密钥与会话保留，登出会清除会话。
