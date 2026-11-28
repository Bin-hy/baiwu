# BinERP macOS Distribution & Update Plan

## 架构概览

本次新增一个独立的“分发与更新”子系统，不改变 OIDC、设备签名、profile 签名、Helper 隧道协议和 2.7 central credential API。

- **CI 分发层**：GitHub Actions 在 `v*` tag 时构建 universal App/Helper/EasyTier core，生成 `.pkg`，发布到公开 GitHub Release。
- **构建配置层**：构建脚本把 `BINERP_BASE_URL`、`BINERP_UPDATE_FEED` 注入 Info.plist；App 高级设置允许覆盖后端地址。
- **安装层**：pkg payload 安装 App、Helper、core 和 LaunchDaemon；postinstall 完成 root 安装与启动，不再固定某一后端的 profile 公钥。
- **运行时配置层**：App 从当前后端公开配置接口获取更新源等运行信息；OIDC authorize 地址仍由后端 `/api/auth/start` 返回。
- **信任层**：Helper 按后端 origin 保存 profile 公钥 pin；首次连接验证签名后 pin，后续不匹配必须显式重新信任。
- **更新层**：App 从后端指定的公开更新源查询最新版本，展示提示，下载 `.pkg` 并打开 macOS Installer；不静默安装。

数据流：

```text
GitHub tag vX.Y.Z
→ Actions 构建 universal App/Helper/core
→ 注入 BINERP_BASE_URL / BINERP_UPDATE_FEED
→ pkg（App + Helper + core + LaunchDaemon）
→ 公开 GitHub Release

新 Mac
→ 下载 pkg → 一次管理员授权
→ App 默认后端 → OIDC → 设备注册/连接
→ 首次连接从后端获取 profile 公钥并 pin

后续版本
→ App 查询后端 update feed → 发现新版本
→ 下载 pkg → 打开 Installer → 用户确认安装
```

## 核心数据结构

### BuildConfig（Info.plist）

```text
BinERPBaseURL          默认后端地址，CI 注入
BinERPUpdateFeed       更新源回退地址，CI 注入
BinERPUpdateAssetName  可选，默认 BinERP-macos-universal.pkg
CFBundleShortVersionString
```

运行时优先级：

```text
用户高级设置中的后端地址 > Info.plist BinERPBaseURL
```

更新源优先级：

```text
后端 /api/client/config 返回的 update_feed
  > Info.plist BinERPUpdateFeed
  > 静默跳过检查
```

### ClientConfig

后端公开接口 `GET /api/client/config`：

```json
{
  "product_name": "BinERP",
  "update_feed": "https://api.github.com/repos/<owner>/<repo>/releases/latest",
  "update_asset_name": "BinERP-macos-universal.pkg",
  "minimum_supported_version": "0.2.0"
}
```

不包含 secret。OIDC 不在此处下发 authorize URL；App 仍调用 `/api/auth/start` 获取每次登录的地址和 state。

### UpdateInfo

```swift
struct UpdateInfo {
    let version: String
    let downloadURL: URL
    let releaseURL: URL
    let notes: String?
}
```

### Helper 信任存储

Helper root 文件，例如 `/usr/local/etc/binerp/trust.json`：

```json
{
  "https://binerp.example.com": {
    "profile_public_key": "base64",
    "pinned_at": 1795870000
  }
}
```

- 文件 600 root:wheel。
- 按 backend origin 分键，支持切换回已信任后端。
- 只接受 https；本地开发允许 `http://127.0.0.1`、`http://localhost`。
- 旧版单文件 `profile_pubkey` 可作为迁移来源，但新逻辑以 trust.json 为准。

## 模块设计

### 1. GitHub Actions（`.github/workflows/release-macos.yml`）

**职责：** 从 tag 构建可发布 pkg。

**步骤：**

1. Trigger：`push tags: ['v*']`，可选 `workflow_dispatch`。
2. Runner：`macos-14`（arm64）。
3. Checkout、Go 1.26、Node 22（web 不影响 Mac 包，但版本锁定）、Xcode/Swift SDK。
4. 读取 tag 得到 `VERSION`，注入 `CFBundleShortVersionString` / `CFBundleVersion`。
5. 下载固定 EasyTier 2.7.1 macOS aarch64 + x86_64 release assets，`lipo` 成 universal core。
6. 执行 `mac/Packaging/build-pkg.sh`，传入：
   - `BINERP_BASE_URL`（repository variable）
   - `BINERP_UPDATE_FEED`（repository variable，缺省 `https://api.github.com/repos/${GITHUB_REPOSITORY}/releases/latest`）
   - `BINERP_UPDATE_ASSET_NAME`
7. 生成 `BinERP-macos-universal.pkg` 和 `.sha256`。
8. 用 `softprops/action-gh-release` 上传到公开 Release。
9. 不签名/不公证；CI 只做 ad-hoc codesign，保持第一版 Gatekeeper 手动放行。

**验证：** workflow `act` 不支持 macOS 环境时，至少通过 `actionlint`；真实 runner 产出 pkg。

### 2. Universal 构建（`mac/build.sh`）

**职责：** 保持现有 App/Helper universal 构建，并支持构建期配置注入。

**变更：**

- 新增环境变量：
  - `BINERP_BASE_URL`
  - `BINERP_UPDATE_FEED`
  - `BINERP_UPDATE_ASSET_NAME`
  - `BINERP_VERSION`
- 构建 App 后对 `Info.plist` 执行 `PlistBuddy`/`plutil` 注入这些值。
- 继续构建 universal Helper；App/Helper 均 ad-hoc 签名。
- 新增可选 `BINERP_CORE_PATH`，由 Packaging 脚本负责 universal core。
- 不把 server/web 产物塞进 Mac 包。

**验证：** 本地 `BINERP_BASE_URL=http://127.0.0.1:18082 BINERP_VERSION=0.2.0 ./mac/build.sh`，`plutil -p Info.plist` 值正确。

### 3. pkg 打包（`mac/Packaging/build-pkg.sh`）

**职责：** 生成安装包。

**payload：**

```text
/Applications/BinERP.app
/usr/local/libexec/binerp/easytier-helper
/usr/local/libexec/binerp/easytier-core
/Library/LaunchDaemons/com.binhy.binerp.helper.plist
```

**不包含：**

- profile 公钥（由 App 首次连接时获取并 pin）
- network_secret、credential secret、OIDC secret
- 用户配置或 Keychain

**脚本：**

- `scripts/preinstall`：
  - 停止旧 `com.binhy.binerp.helper`。
  - 停止进程路径精确匹配的旧 EasyTier core。
  - 清理 socket。
- `scripts/postinstall`：
  - 确保目录和权限。
  - 安装 LaunchDaemon，`launchctl bootstrap system`。
  - 等待 socket，设置 root:staff 660。
  - 不访问网络、不下载 pubkey。
  - 可重复执行；失败返回非零。
- `distribution.xml`：pkg 标题、版本、安装位置 `/`，不加入签名步骤。
- 产物名固定 `BinERP-macos-universal.pkg`，供 App 更新检查匹配。

**验证：** `pkgutil --payload-files` 检查、`pkgutil --expand` 检查脚本、`installer -pkg` 本地安装/覆盖安装。

### 4. 后端公开配置（`GET /api/client/config`）

**职责：** 为 App 提供无 secret 的运行时配置。

**响应：**

```json
{
  "product_name": "BinERP",
  "update_feed": "...",
  "update_asset_name": "BinERP-macos-universal.pkg",
  "minimum_supported_version": "0.2.0"
}
```

- 来源：服务端环境变量 `CLIENT_UPDATE_FEED`、`CLIENT_UPDATE_ASSET_NAME`、`CLIENT_MIN_VERSION`；默认值为构建/部署配置。
- 不包含 OIDC issuer、client secret 或 profile 公钥；OIDC 仍走 `/api/auth/start`，profile 公钥走 `/api/profile/public-key`。
- 无认证、无敏感头、可缓存短时间；失败时 App 使用 Info.plist 回退。
- 不记录 secret。

### 5. App 构建配置与后端切换

**职责：** 提供默认后端，并允许自建后端覆盖。

**实现：**

- `AppConfig` 读取 Info.plist：
  - `BinERPBaseURL`、`BinERPUpdateFeed`、`BinERPUpdateAssetName`、版本号。
- AppModel 初始化：
  - 优先读取 UserDefaults 后端覆盖；否则使用 `BinERPBaseURL`。
  - 没有覆盖时登录页隐藏“服务地址”编辑入口，只显示当前后端。
  - 设置页“自建部署”展开服务地址编辑。
- `updateServerURL`：
  - 校验 http/https；生产要求 https，本地 loopback 可 http。
  - 停止隧道、清会话、重建 APIClient。
  - 不自动重置 Helper pin；下次连接如 key 不匹配，进入显式信任流程。
- 登录页/设置显示当前后端，并提示切换后端会断开当前会话。
- 普通员工不需要改后端；其他公司可用高级设置指向自己的后端。

**验证：** 默认构建无需输入后端；修改后端后必须重新 OIDC 登录；切换回默认地址可恢复。

### 6. Profile 公钥首次 pin（Helper）

**职责：** 支持同一个 pkg 连接不同公司后端。

**协议：**

```json
{
  "protocol": 2,
  "cmd": "connect",
  "backend_origin": "https://binerp.example.com",
  "profile_public_key": "base64",
  "profile": "...",
  "signature": "..."
}
```

**流程：**

1. App 从当前后端 `GET /api/profile/public-key` 获取公钥。
2. App 将 `backend_origin`、`profile_public_key`、profile envelope 发给 Helper。
3. Helper：
   - 校验 origin：https，或 loopback http。
   - 无 pin：用公钥验 profile 签名；成功后写入 trust.json 并 pin。
   - 有 pin 且匹配：正常验签。
   - 有 pin 不匹配：返回 `profile_trust_mismatch`，不写文件、不启动 core。
4. App 收到 mismatch：
   - 展示旧/新后端、公钥指纹、风险确认。
   - 用户确认后发送 `reset-trust`，再重新获取公钥/连接。
5. `reset-trust` 只清除指定 origin，不影响其他后端。
6. 旧版 profile_pubkey 文件作为一次性迁移输入；迁移后 trust.json 优先。
7. 不在日志/错误中输出完整公钥或 secret。

**验证：** Helper 单元测试覆盖首次 pin、匹配、不匹配、reset、origin 校验、旧文件迁移。

### 7. 更新检查器

**职责：** 检查版本并触发下载。

**实现：**

- 启动后及每 24 小时检查；UserDefaults 记录 `lastUpdateCheckAt`、`skippedVersion`。
- 从当前后端获取 ClientConfig；失败时使用 Info.plist feed。
- `feed_url` 支持公开 GitHub Releases API（默认）。解析 `tag_name`、`body`、assets。
- 选择 asset 名等于 `update_asset_name`；否则选择任意 `.pkg`。
- 版本比较：去掉 `v`，按数字段比较；只有新版本才提示。
- 发现新版本：
  - `@Published updateInfo`。
  - 首页横幅、设置页、菜单栏项显示“发现新版本 vX”。
  - “稍后”写入 skippedVersion，当前版本不再重复提示。
- 下载：
  - URLSession 下载到 `~/Downloads/BinERP-<version>.pkg`（同名文件加后缀）。
  - 完成后 `NSWorkspace.shared.open` 打开 Installer。
  - 失败显示错误，可重试；不阻塞登录/连接。
- 不做静默安装、不自动提权、不绕过 Installer。
- 更新检查不携带 token/设备签名。

**验证：** fixture 测试版本比较、asset 选择、skip、离线、404、限流。

### 8. UI 接入

- 登录页：默认后端只读；高级入口可切换；切换后回登录页。
- 首页/设置：显示更新横幅/检查按钮；下载 pkg 打开 Installer。
- 菜单栏：显示“有新版本”，点击打开主窗口或下载。
- 不改变现有侧边栏四页和连接状态。

## 文件组织

```text
.github/workflows/release-macos.yml

mac/
├── build.sh                       — 版本/配置注入，保留 universal 构建
├── Packaging/
│   ├── build-pkg.sh               — pkgbuild/productbuild，生成 sha256
│   ├── distribution.xml
│   ├── scripts/
│   │   ├── preinstall
│   │   └── postinstall
│   └── README.md                  — Gatekeeper/安装/升级说明
├── Helper/
│   ├── main.go                    — protocol 2、trust 请求
│   └── trust.go                   — trust.json、origin 校验、pin/reset
└── App/Sources/
    ├── AppConfig.swift             — Info.plist 构建配置
    ├── UpdateService.swift         — GitHub Releases/ClientConfig 检查
    ├── UpdateViewModel.swift       — 展示/下载/稍后状态
    ├── HelperClient.swift          — 新协议字段
    ├── AppModel.swift              — 后端切换、profile key 获取
    └── Views/...                   — 更新横幅、设置/切换后端

server/internal/httpapi/client_config.go
server/internal/config/config.go   — CLIENT_UPDATE_FEED 等
```

## 技术决策

| 决策点 | 选择 | 理由 |
|--------|------|------|
| 安装包 | `.pkg` | Helper/LaunchDaemon 需要 root 安装，不能只拖 App |
| 更新 | GitHub Releases 检查 + 下载 pkg | 第一版不引入 Sparkle，兼容未签名和 root Helper |
| 签名 | ad-hoc/未签名 | 已接受 Gatekeeper 手动放行；未来可替换为 Developer ID |
| 默认后端 | `BINERP_BASE_URL` 构建注入 | 普通员工零配置 |
| 自建后端 | 高级设置覆盖 | 其他公司无需重新打包即可指向自己的后端 |
| 运行时配置 | 后端 `/api/client/config` | 更新源等地址可部署时修改，不硬编码 |
| OIDC | `/api/auth/start` 动态返回 | 不在 App 写死 IdP 地址，支持不同后端 |
| profile 信任 | 后端下发 + 首次 pin | 同一 pkg 支持不同公司的签名密钥 |
| 更新安装 | 打开 Installer | 不静默替换 root Helper，不绕过系统授权 |
| 版本 | tag + Info.plist | CI 和 App 检查使用同一版本号 |

## 风险与验证

| 风险 | 处理 |
|------|------|
| 未签名 pkg 被 Gatekeeper 拦截 | 文档化右键/系统设置放行；后续 Developer ID/公证无需改代码 |
| Helper 首次 pin 被恶意后端利用 | 只允许 https/loopback、用户显式确认、不静默替换 pin |
| pkg postinstall 半安装 | preinstall 停旧服务；postinstall 失败非零；保留旧 App 可重新安装 |
| CI runner 无 Xcode/universal core | 固定 macos-14、lipo 双架构 core；构建脚本校验 `lipo -info` |
| GitHub API 限流/离线 | 24h 检查、静默失败、Info.plist 回退 |
| 版本/Asset 名不一致 | 固定 `BinERP-macos-universal.pkg`，CI 和 App 共用常量 |
| 现有手动安装升级 | pkg 覆盖、保留会话/设备；Helper 协议版本兼容校验 |
| 后端切换后旧 pin | 显式 mismatch + reset-trust，不静默信任新 key |

## 测试策略

- `actionlint` / workflow 语法检查。
- `go test ./...`、`swiftc`/build 校验。
- Helper trust 单元测试。
- ClientConfig/更新解析 fixture 测试。
- 本地 `pkgbuild/productbuild` 生成并 `pkgutil --expand` 检查。
- 在一台未安装 Mac 上安装 pkg，完成 OIDC 登录和连接。
- 旧 pkg 覆盖新 pkg，检查 Helper 替换、会话保留。
- 模拟旧版本启动，检查更新提示、跳过、下载失败。
- 切换第二后端（不同 profile key），检查首次 pin/显式重新信任。
