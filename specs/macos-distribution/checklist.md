# BinERP macOS Distribution & Update Checklist

> 每一项通过运行、观察或对比输出验证，不逐行读代码。

## CI 与发布物
- [ ] 推送 `v*` tag 后 Actions 运行并成功产出 universal `.pkg`（验证：Actions 日志、`lipo -info`）
- [ ] 公开 Release 无需登录即可下载 pkg（验证：匿名浏览器/curl）
- [ ] Release 同时提供 SHA-256（验证：下载后重新计算一致）
- [ ] 构建失败时不产生不完整 Release 资产（验证：模拟失败/查看 workflow 条件）
- [ ] pkg 未签名/未公证符合第一阶段约束（验证：`pkgutil --check-signature`、Gatekeeper 行为）
- [ ] pkg 文件名稳定为 `BinERP-macos-universal.pkg`（验证：Release 资产名）

## 构建时配置
- [ ] `BINERP_BASE_URL` 被写入 App 默认后端（验证：`plutil -p` / 首次启动显示该地址）
- [ ] `BINERP_UPDATE_FEED` 被写入 App 回退更新源（验证：后端配置不可用时仍可读取）
- [ ] `BINERP_VERSION`/tag 与 `CFBundleShortVersionString` 一致（验证：About 与 Release 对比）
- [ ] App/Helper 构建仍为 arm64 + x86_64（验证：`lipo -info`）
- [ ] EasyTier core 为包内固定版本，不依赖用户机器上的旧版本（验证：pkg 内容/`--version`）
- [ ] Info.plist、App 资源、构建日志中无 secret（验证：扫描）

## 安装与升级
- [ ] 在未安装 Mac 上双击 pkg，只需一次管理员授权（验证：安装流程）
- [ ] 安装后 App 在 `/Applications`，Helper/core/daemon 在固定路径（验证：文件检查）
- [ ] 安装后 Helper 自动运行，socket 为 root:staff 660（验证：launchctl/socket）
- [ ] pkg 不包含 profile 公钥、network_secret、credential secret（验证：payload 扫描）
- [ ] 在已有旧安装上覆盖安装新 pkg，Helper/daemon 被替换，App 正常启动（验证：升级）
- [ ] 升级保留现有用户会话、设备注册和 Helper trust（验证：升级后无需重新登录/信任）
- [ ] postinstall 可重复执行，不产生重复 LaunchDaemon 或残留 socket（验证：连续安装两次）
- [ ] 安装失败时返回非零，不会留下半安装状态（验证：模拟脚本失败）

## 默认后端与自建后端
- [ ] 全新安装首次打开无需输入服务地址（验证：登录页）
- [ ] 登录页/设置提供自建后端入口，但普通流程不强制使用（验证：观察）
- [ ] 修改后端后停止隧道、清除会话并要求重新 OIDC 登录（验证：切换）
- [ ] 非法 URL（非 http/https、空值）被拒绝（验证：输入校验）
- [ ] 切回原后端可以使用已有信任记录，不重复提示（验证：切换往返）
- [ ] OIDC authorize 地址来自当前后端，不依赖 App 内写死 IdP（验证：切换两个后端）
- [ ] 后端不可达时显示可读错误，不静默切换回旧后端（验证：错误地址）

## OIDC 与连接
- [ ] 默认后端下完成系统应用内 OIDC 登录（验证：授权面板，不打开外部浏览器）
- [ ] 登录后自动注册设备并连接（验证：控制面设备记录、首页）
- [ ] Helper 首次连接从后端获取 profile 公钥并 pin（验证：trust.json / 首次连接成功）
- [ ] 同一后端后续连接复用 pin（验证：第二次连接不重复信任）
- [ ] 使用不同 profile 公钥的后端时返回明确 mismatch（验证：错误提示）
- [ ] mismatch 后不自动重置、不启动 core（验证：trust.json 不变、进程检查）
- [ ] 用户显式确认重新信任后，连接成功并更新 pin（验证：trust.json、首页）
- [ ] 切换回已信任后端不误报 mismatch（验证：往返切换）
- [ ] 错误 origin（非 https 且非 loopback）被 Helper 拒绝（验证：协议请求）

## 更新检查
- [ ] App 启动后检查最新版本（验证：日志/状态）
- [ ] 24 小时内不重复检查（验证：UserDefaults 时间戳/请求次数）
- [ ] 当前已是最新版本时不显示提示（验证：观察）
- [ ] 发现新版本时显示当前版本、最新版本和下载入口（验证：模拟旧版本）
- [ ] 选择“稍后”后同一版本不再重复提示（验证：重启 App）
- [ ] 更高版本仍会提示（验证：提高 feed 版本）
- [ ] 后端配置返回自定义 update feed 时使用该源（验证：两个 feed）
- [ ] feed 缺失时使用构建期回退值或静默跳过（验证：删除配置）
- [ ] 离线、404、GitHub 限流不阻塞登录/连接/主窗口（验证：断网/坏 feed）
- [ ] 更新检查不携带 token、设备签名或 GitHub Token（验证：代理/日志）

## 更新下载与安装
- [ ] 点击“下载更新”下载对应 pkg（验证：文件出现在 Downloads/临时目录）
- [ ] 下载完成后打开 macOS Installer（验证：Installer 窗口）
- [ ] 下载失败显示可读错误并允许重试（验证：坏 URL/断网）
- [ ] 不静默安装、不自行提权、不绕过 Installer（验证：行为检查）
- [ ] 更新 pkg 安装后版本号提升，Helper/core 被替换（验证：安装后版本）
- [ ] 更新后原设备会话和 trust 仍有效（验证：无需重新登录/信任）

## Gatekeeper 与失败提示
- [ ] 未签名 pkg 首次安装的 Gatekeeper 放行步骤可执行（验证：按文档操作）
- [ ] 未签名 App 首次打开的放行步骤可执行（验证：按文档操作）
- [ ] App 内对 Gatekeeper 限制有简短提示（验证：首次启动/安装说明）
- [ ] 安装失败、Helper 启动失败、更新失败均有明确错误（验证：构造失败）
- [ ] 后端切换/公钥变化不会静默信任或静默连接（验证：观察）

## 安全与回归
- [ ] pkg、App、Helper、core、Release asset 中无 credential/network/OIDC/SSH/profile 私钥（验证：扫描）
- [ ] trust.json 600 root，按 origin 保存（验证：权限/内容）
- [ ] Helper 日志不输出完整公钥、secret、profile（验证：日志扫描）
- [ ] `go test ./...`、`go vet ./...`、Helper `go test` 通过（验证：命令）
- [ ] App universal 构建、pkg 本地安装通过（验证：构建/安装）
- [ ] 现有 OIDC、设备签名、profile、2.7 central credential API 无回归（验证：已有测试 + 手工连接）
- [ ] 原有手动 ad-hoc 安装可通过 pkg 覆盖，无需卸载（验证：升级）

## 端到端场景
- [ ] 场景 1：push tag → public Release → 匿名下载 pkg → 新 Mac 安装 → 一次授权 → 默认后端 OIDC → 设备注册 → 连接 → 访问内网
- [ ] 场景 2：旧版 App → 发现新版本 → 下载 pkg → Installer → 升级 → 版本提升 → 连接保持/可重连
- [ ] 场景 3：同一 pkg 切换第二后端（不同 profile key）→ mismatch → 显式信任 → 新 OIDC 登录 → 连接
- [ ] 场景 4：断网/坏 feed/404 → 登录连接正常 → 更新提示静默失败
- [ ] 场景 5：已有手动安装/旧 pkg → 新 pkg 覆盖 → 会话、设备、trust 保留
- [ ] 场景 6：非 https 自建后端 → 拒绝；loopback http 开发后端 → 允许

## 边界确认
- [ ] 无静默 pkg 安装、无 Sparkle、无 MDM、无 App Store（验证：代码/行为）
- [ ] 无 Developer ID/公证/stapling（验证：产物）
- [ ] 不在 pkg 内打包 server、数据库或 EasyTier 管理节点（验证：payload）
- [ ] 不共享 profile 私钥；不同后端通过首次 pin 共存（验证：信任测试）
- [ ] 不改变 OIDC、设备签名、profile 格式和 2.7 credential API（验证：回归）
