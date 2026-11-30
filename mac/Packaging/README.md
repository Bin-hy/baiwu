# 百务 BAIWU macOS Packaging

## 构建

发布包需要本机或 CI 提供 App/Helper/core：

```bash
BINERP_VERSION=0.2.0 \
BINERP_BASE_URL=https://baiwu.gataccay.com \
BINERP_UPDATE_FEED=https://api.github.com/repos/Bin-hy/baiwu/releases/latest \
BINERP_CORE_ARM64=/path/to/macos-aarch64/easytier-core \
BINERP_CORE_X86_64=/path/to/macos-x86_64/easytier-core \
./mac/Packaging/build-pkg.sh
```

产物：

```text
mac/build/BinERP-macos-universal.pkg
mac/build/BinERP-macos-universal.pkg.sha256
```

pkg 包含：

```text
/Applications/百务.app
/usr/local/libexec/binerp/easytier-helper
/usr/local/libexec/binerp/easytier-core
/Library/LaunchDaemons/com.binhy.binerp.helper.plist
```

不包含 profile 公钥、credential/network secret 或用户配置。

App 图标由 `assets/brand/baiwu-app-icon.svg` 生成：`mac/Branding/make-icns.sh` 使用 macOS 自带的 `sips` 和 `iconutil` 创建 `AppIcon.icns`，再由 `mac/build.sh` 放入 App bundle。

## 安装

```bash
sudo installer -pkg BinERP-macos-universal.pkg -target /
```

或双击 pkg。安装器会请求一次管理员授权，随后自动安装并启动 Helper。

第一版未签名/未公证，首次打开/安装可能需要在“系统设置 → 隐私与安全性”中放行。

## 升级

直接安装新 pkg。preinstall 会停止旧 Helper，清理 `/Applications` 下已知历史 bundle（`BinERP.app`、`BAIWU.app`），postinstall 会替换 LaunchDaemon、启动新 Helper 并刷新 LaunchServices；当前 `/Applications/百务.app` 由 pkg 原地覆盖，已有 `/usr/local/etc/binerp/trust.json` 会保留。安装失败时当前 App 不会被预先删除。

## 卸载

安装器不提供自动卸载。手工卸载：

```bash
sudo launchctl bootout system/com.binhy.binerp.helper
sudo rm -f /Library/LaunchDaemons/com.binhy.binerp.helper.plist
sudo rm -rf /usr/local/libexec/binerp /usr/local/etc/binerp
sudo rm -f /var/run/binerp-helper.sock /var/log/binerp-helper.log /var/log/binerp-core.log
sudo rm -rf /Applications/百务.app
```

用户 Keychain 中的会话/设备密钥仍保留；登出 App 会清除会话，设备密钥保留用于重新注册。

## GitHub Actions

`.github/workflows/release.yml` 在 `v*` tag 时同时构建后端镜像和 macOS pkg：

- GitHub Environment `production` 的 variable `BINERP_BASE_URL` 必填，必须是 https
- GitHub Environment variable `BINERP_UPDATE_FEED` 可选，默认当前仓库的 GitHub latest release API
- `.github/release-notes/<tag>.md` 必填，Release notes 从该文件读取
- 固定 EasyTier core v2.7.1，lipo 成 universal
- pkg 与 SHA-256 上传到公开 Release；后端镜像推送 GHCR

## 更新行为

App 从当前后端的 `/api/client/config` 获取更新源；失败时使用构建期 `BinERPUpdateFeed`。后端按平台下发 `update_assets`，macOS 选择 `macos` 资产。发现新版本后：

1. 主窗口/设置/菜单栏提示
2. 用户点击下载
3. pkg 与 `.sha256` 下载到 `~/Downloads`，校验通过后才继续
4. 打开 macOS Installer
5. 用户确认安装
6. App 检测到安装目录版本高于运行版本，提示“已更新，重启应用”

不会静默安装或绕过管理员授权。开发目录构建的 App 不参与安装版版本比较。

## 自建后端

构建默认后端来自 `BINERP_BASE_URL`；安装后可在 App 的“自建部署”中切换。OIDC 授权地址由当前后端的 `/api/auth/start` 返回。

切换后端会清除会话和隧道；首次连接新后端时，Helper 会获取该后端的 profile 公钥并 pin。若后端公钥与已 pin 的不一致，必须显式点击“信任并重连”，不会静默覆盖。
