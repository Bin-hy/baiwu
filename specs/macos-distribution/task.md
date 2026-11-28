# BinERP macOS Distribution & Update Tasks

## 文件清单

| 操作 | 文件 | 职责 |
|------|------|------|
| 新建 | `server/internal/httpapi/client_config.go` | 公开客户端配置接口 |
| 修改 | `server/internal/config/config.go` | 更新源/最低版本配置 |
| 修改 | `server/internal/httpapi/server.go` | 注册 `/api/client/config` |
| 新建 | `.github/workflows/release-macos.yml` | tag 发布 CI |
| 修改 | `mac/build.sh` | 版本/后端/更新源注入 |
| 新建 | `mac/Packaging/build-pkg.sh` | universal core + pkg + sha256 |
| 新建 | `mac/Packaging/distribution.xml` | pkg 元数据 |
| 新建 | `mac/Packaging/scripts/preinstall` | 停旧 Helper |
| 新建 | `mac/Packaging/scripts/postinstall` | 安装/启动 Helper |
| 新建 | `mac/Packaging/README.md` | 安装/Gatekeeper/回滚 |
| 新建 | `mac/Helper/trust.go` | profile 公钥 trust store |
| 修改 | `mac/Helper/main.go` | protocol 2、pin/reset 命令 |
| 新建 | `mac/Helper/trust_test.go` | trust store 单测 |
| 新建 | `mac/App/Sources/AppConfig.swift` | 读取 Info.plist 构建配置 |
| 新建 | `mac/App/Sources/UpdateService.swift` | ClientConfig + Releases 检查 |
| 新建 | `mac/App/Sources/UpdateViewModel.swift` | 更新提示/下载/稍后 |
| 修改 | `mac/App/Sources/HelperClient.swift` | protocol 2 + trust 字段 |
| 修改 | `mac/App/Sources/AppModel.swift` | 后端覆盖、公钥获取、更新状态 |
| 修改 | `mac/App/Sources/Views/LoginView.swift` | 默认后端/自建部署入口 |
| 修改 | `mac/App/Sources/Views/SettingsView.swift` | 后端切换/更新检查 |
| 修改 | `mac/App/Sources/Views/HomeView.swift` | 新版本提示 |
| 修改 | `mac/App/Sources/Views/MenuContent.swift` | 新版本菜单项 |
| 修改 | `mac/App/Sources/Views/Components/ServerAddressEditor.swift` | 高级自建后端文案/校验 |
| 修改 | `mac/App/Info.plist` | 构建配置占位键 |
| 修改 | `README.md` | 安装、更新、自建后端说明 |

## T1: 后端公开客户端配置

**文件：** `server/internal/config/config.go`、`server/internal/httpapi/client_config.go`、`server/internal/httpapi/server.go`
**依赖：** 无
**步骤：**
1. 增加服务端配置：
   - `CLIENT_UPDATE_FEED`
   - `CLIENT_UPDATE_ASSET_NAME`（默认 `BinERP-macos-universal.pkg`）
   - `CLIENT_MIN_VERSION`
2. 实现 `GET /api/client/config` 无认证响应，只返回这些公开字段。
3. 响应不包含 OIDC issuer/secret、profile public key、任何 token。
4. 若未配置更新源，返回空更新源而不是报错。
5. 注册路由；保持现有 API 中间件不影响该公开接口。

**验证：** `curl /api/client/config` 返回 200 和预期 JSON；服务端测试覆盖字段；无敏感字段扫描通过。

## T2: App 构建配置注入

**文件：** `mac/App/Info.plist`、`mac/build.sh`
**依赖：** 无
**步骤：**
1. Info.plist 增加占位键：
   - `BinERPBaseURL`
   - `BinERPUpdateFeed`
   - `BinERPUpdateAssetName`
   - `BinERPVersion`（或复用 CFBundleShortVersionString）
2. `build.sh` 接受环境变量：
   - `BINERP_BASE_URL`
   - `BINERP_UPDATE_FEED`
   - `BINERP_UPDATE_ASSET_NAME`
   - `BINERP_VERSION`
3. 构建 App 后用 PlistBuddy/plutil 写入值；未提供时保留开发默认值。
4. 不把 secret 写入 Info.plist 或构建产物。
5. 保持 universal App/Helper 构建。

**验证：** 使用 `BINERP_BASE_URL=... BINERP_VERSION=0.2.0 ./mac/build.sh` 后 `plutil -p` 值正确；无 secret。

## T3: AppConfig 与后端覆盖

**文件：** `mac/App/Sources/AppConfig.swift`、`mac/App/Sources/AppModel.swift`、`mac/App/Sources/Views/LoginView.swift`、`mac/App/Sources/Views/SettingsView.swift`、`mac/App/Sources/Views/Components/ServerAddressEditor.swift`
**依赖：** T2
**步骤：**
1. `AppConfig` 读取 Info.plist 的 base URL、update feed、asset name、版本。
2. AppModel 初始化优先级：
   - UserDefaults 中的后端覆盖
   - Info.plist `BinERPBaseURL`
   - 开发 fallback
3. 登录页默认显示后端只读；提供“自建部署”高级入口。
4. 设置页允许修改后端；修改后停止隧道、清会话、重建 APIClient。
5. 验证 URL：生产 https；只允许 http loopback 作为开发例外。
6. 普通员工不打开高级入口时不需要任何后端配置。

**验证：** 默认构建启动登录页没有必填服务地址；修改后端后回到登录页；不输入地址也能完成默认登录流程。

## T4: Helper profile 信任存储

**文件：** `mac/Helper/trust.go`、`mac/Helper/trust_test.go`、`mac/Helper/main.go`
**依赖：** 无
**步骤：**
1. 定义 `trust.json`：origin → `{profile_public_key, pinned_at}`；600 root:wheel。
2. 校验 origin：https，或 loopback http。
3. 增加命令/字段：
   - `connect` 请求增加 `backend_origin`、`profile_public_key`、`protocol=2`
   - `reset-trust` 命令，按 origin 清除 pin
4. connect 流程：
   - 无 pin：验证 profile 签名，成功后 pin。
   - pin 匹配：正常验签。
   - pin 不匹配：返回 `profile_trust_mismatch`，不写 pin、不启动 core。
5. 旧单文件 `profile_pubkey` 作为一次性迁移来源；不覆盖已有 trust.json 的不同 origin。
6. 日志不输出完整公钥/secret。

**验证：** `go test ./...` 覆盖首次 pin、匹配、不匹配、reset、origin 校验、旧文件迁移；手工 `nc` 检查错误码。

## T5: App 获取公钥并传递信任上下文

**文件：** `mac/App/Sources/HelperClient.swift`、`mac/App/Sources/AppModel.swift`
**依赖：** T3、T4
**步骤：**
1. APIClient 增加 `GET /api/profile/public-key`（无 token）。
2. 连接前获取当前后端公钥；失败停止连接并显示可读错误。
3. Helper 连接请求携带 `protocol=2`、`backend_origin`、`profile_public_key`、profile envelope。
4. 处理 `profile_trust_mismatch`：
   - 显示“后端公钥已变化，需要重新信任”。
   - 提供明确的重新信任操作，调用 `reset-trust` 后重试。
   - 不自动重置。
5. 后端切换时停止隧道/清会话；不静默覆盖已有 pin。

**验证：** 首次连接成功 pin；模拟不同公钥返回 mismatch；确认 reset 后可重新连接；切换后端不会静默信任。

## T6: 更新检查服务

**文件：** `mac/App/Sources/UpdateService.swift`、`mac/App/Sources/UpdateViewModel.swift`
**依赖：** T1、T3
**步骤：**
1. 获取当前后端 `/api/client/config`；失败用 Info.plist feed。
2. 支持公开 GitHub Releases API；解析 tag/body/assets。
3. 按 `BINERPUpdateAssetName` 选择 pkg，fallback 任意 `.pkg`。
4. 版本比较去掉 `v`，数字段比较；只提示更高版本。
5. 记录 `lastUpdateCheckAt`、`skippedVersion`；启动 + 24h 检查；离线/404/限流静默。
6. 不携带用户 token/设备签名。
7. 单元测试使用 JSON fixture。

**验证：** 测试版本、asset、skip、离线/404/限流；App 无网络仍正常。

## T7: 更新 UI 与下载

**文件：** `mac/App/Sources/Views/HomeView.swift`、`SettingsView.swift`、`MenuContent.swift`、`AppModel.swift`
**依赖：** T6
**步骤：**
1. 首页/设置显示“发现新版本 vX”和下载按钮。
2. 菜单栏增加更新提示项，点击打开主窗口。
3. 下载到 `~/Downloads/BinERP-<version>.pkg`，同名文件加后缀。
4. 下载完成后 `NSWorkspace.shared.open` 打开 Installer。
5. 下载失败显示错误/重试；“稍后”记录 skippedVersion。
6. 不静默执行 pkg、不自行提权。

**验证：** 模拟新版本提示/下载/失败/稍后；打开 pkg 进入 Installer；主功能不被更新检查阻塞。

## T8: pkg 打包与安装脚本

**文件：** `mac/Packaging/build-pkg.sh`、`distribution.xml`、`scripts/preinstall`、`scripts/postinstall`、`mac/Packaging/README.md`
**依赖：** T2、T4
**步骤：**
1. payload：
   - `/Applications/BinERP.app`
   - `/usr/local/libexec/binerp/easytier-helper`
   - `/usr/local/libexec/binerp/easytier-core`
   - `/Library/LaunchDaemons/com.binhy.binerp.helper.plist`
2. 不包含 profile 公钥、secret、用户配置。
3. `preinstall` 停止旧 Helper/core、删 socket；`postinstall` 安装 LaunchDaemon、bootstrap、等待 socket、设置 root:staff 660。
4. 脚本幂等，失败非零；保留升级前 trust.json。
5. `build-pkg.sh`：
   - 复制 app/helper/core
   - lipo 双架构 core
   - pkgbuild/productbuild
   - 生成 `.pkg` 和 `.sha256`
6. 文档 Gatekeeper 放行、升级、回滚。

**验证：** `pkgutil --payload-files` 无 pubkey/secret；`pkgutil --expand` 脚本正确；本地安装和覆盖安装成功。

## T9: GitHub Actions 发布

**文件：** `.github/workflows/release-macos.yml`
**依赖：** T8
**步骤：**
1. 触发 `push tags: v*`，可选 workflow_dispatch。
2. macOS runner 固定版本；安装 Go/Node/工具链。
3. tag 生成 VERSION，注入 `CFBundleShortVersionString`。
4. 下载 EasyTier 2.7.1 macOS arm64/x86_64 release assets，lipo universal core。
5. 调用 `mac/Packaging/build-pkg.sh`，传 `BINERP_BASE_URL`、`BINERP_UPDATE_FEED`、asset 名、版本。
6. ad-hoc codesign；不做签名/公证。
7. 上传 pkg + sha256 到公开 Release。
8. 失败时不上传不完整资产。

**验证：** `actionlint` 通过；真实 tag 运行产出 universal pkg 和公开下载链接。

## T10: 回归、文档与验收

**文件：** `README.md`、`mac/Packaging/README.md`、测试
**依赖：** T1–T9
**步骤：**
1. 更新 README：安装/更新/默认后端/自建后端/Gatekeeper/回滚。
2. 运行 `go test ./...`、`go vet`、Helper `go test`、`./mac/build.sh`。
3. 检查 pkg、App、Helper、core 的 `lipo -info`。
4. 敏感值扫描：pkg、Info.plist、日志、Release 说明。
5. 端到端验收：
   - 新 Mac pkg 安装 → OIDC → 连接
   - 旧 pkg 覆盖升级
   - 模拟旧版本更新提示/下载
   - 切换不同 profile key 后端并首次 pin

**验证：** checklist 全项通过，记录未覆盖项。

## 执行顺序

```text
T1 ─┐
T2 ─┼→ T3 → T5 ─┐
T4 ─┘           ├→ T8 → T9 → T10
T6 → T7 ────────┘
```
