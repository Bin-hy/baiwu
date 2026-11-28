# BinERP macOS Distribution & Update Spec

## 背景

当前 BinERP macOS 客户端是：

- `mac/build.sh` 生成的 ad-hoc `.app`
- 需要单独执行 `install-helper.sh` 安装 root Helper
- 需要手动提供 EasyTier core 路径
- 服务地址需要在 App 内配置

这不适合分发给普通员工，也没有版本更新机制。

目标是把 Mac 客户端做成类似商业 Mac 应用的交付方式：GitHub CI 自动构建 universal 安装包，员工下载 `.pkg`、安装、OIDC 登录即可使用；App 能提示新版本并引导下载安装。

用户已接受：未签名/未公证版本首次安装需要手动在 macOS 系统设置中放行。普通员工默认不需要配置服务地址、EasyTier 网络、peer、secret、core 路径或 Helper；同时允许其他公司在客户端切换自建后端，而不用重新打包。

## 目标

- GitHub Actions 在 tag 发布时自动构建 universal macOS 安装包。
- 安装包内含 App、Helper、EasyTier core 和 Helper LaunchDaemon；不绑定某一后端的 profile 公钥。
- 安装时只需一次 macOS 管理员授权；安装后 Helper 自动运行。
- 构建时用环境变量写入默认控制面地址；App 支持运行时切换到其他自建后端。
- OIDC 授权地址、客户端运行配置、更新源和 profile 公钥由后端加载，不硬编码在 App。
- App 保持 OIDC 登录流程；登录后自动注册设备并连接。
- App 定期检查后端指定的公开更新源；发现新版本时提示并支持下载 `.pkg`，由用户确认安装。
- 支持后续发布新 tag 的平滑升级，不要求用户手工卸载或重新配置。
- 第一版不做静默自动安装，不引入 Sparkle、MDM 或 Developer ID 公证。

## 功能需求

- **F1 CI 自动构建安装包**
  推送符合约定格式的版本 tag（如 `v0.2.0`）时，GitHub Actions 在 macOS runner 上自动完成 Helper/App 构建，产出 universal（arm64 + x86_64）macOS `.pkg`，并上传到该 tag 对应的公开 GitHub Release。产物包含安装包和 SHA-256 校验值；失败时 Release 不产生或标记失败。

- **F2 安装包内容与无人值守安装**
  `.pkg` 安装 App 到 `/Applications`，安装 Helper、EasyTier core 到固定系统路径，安装 root LaunchDaemon 并启动 Helper。pkg 不写入固定后端的 profile 公钥。用户只需要一次管理员授权，不需要终端、脚本参数或手工复制文件。安装脚本可重复执行，升级时替换旧 Helper/daemon 并保持 App 可用。

- **F3 后端配置与零配置启动**
  构建时通过 `BINERP_BASE_URL` 写入默认控制面地址；构建时可提供 `BINERP_UPDATE_FEED` 作为更新源回退值。发布包默认直接使用这些值。App 在登录页/设置中提供高级的“自建部署”入口，允许修改后端地址；修改后清除当前会话、停止隧道并重新登录。OIDC 授权地址由后端 `/api/auth/start` 返回；客户端运行配置（更新源等）从后端公开配置接口加载；App 不硬编码这些地址。普通员工不需要打开高级配置。

- **F3.1 后端切换**
  用户切换后端地址时必须确认；切换后 Helper 已 pin 的 profile 公钥可能与新后端不一致。App 应提示重新信任新后端，只有在用户确认后才允许重置 Helper 的 pin。切回旧后端时可以使用已保存的信任记录或再次确认。

- **F4 OIDC 与连接**
  安装后首次打开 App 显示登录页；点击登录进入系统应用内 OIDC 授权面板；成功后自动注册设备并连接。OIDC issuer/authorize 信息由当前后端返回，App 不写死 IdP 地址。OIDC 回调、设备签名、Helper 协议和 profile 验签沿用现有实现。用户不需要知道 EasyTier 网络名、节点地址或 credential。

- **F4 OIDC 与连接**
  安装后首次打开 App 显示登录页；点击登录进入系统应用内 OIDC 授权面板；成功后自动注册设备并连接。OIDC 回调、设备签名、Helper 协议和 profile 验签沿用现有实现。用户不需要知道 EasyTier 网络名、节点地址或 credential。

- **F5 版本检查**
  当前后端的公开客户端配置提供更新源（默认是公开 GitHub Releases，其他部署可以指向自己的公开更新源；配置缺失时使用构建期 `BINERP_UPDATE_FEED`）。App 启动后及之后每 24 小时检查最新版本（无需 GitHub Token）。只比较符合语义版本的版本号；当前版本不落后时不打扰用户。发现新版本时在主窗口和菜单栏显示明确提示，包含当前版本、最新版本和“下载更新”入口。更新源不可用时静默降级，不阻断主功能。

- **F6 更新下载与安装**
  用户点击“下载更新”后，App 通过 HTTPS 下载对应 `.pkg` 到 Downloads 或临时目录，并打开 macOS Installer。App 不静默执行 pkg、不自行提权、不跳过 Installer 的管理员确认。下载失败、网络不可用、Asset 不存在时显示可读错误并保留重试入口。用户可以选择“稍后”，同一版本在同一安装周期内不重复弹窗。

- **F7 版本、兼容性与 profile 信任**
  发布 tag、`CFBundleShortVersionString`、Release 标题和更新提示保持一致。安装包内 App/Helper 协议版本匹配；不兼容的旧 Helper 必须在安装时替换。App 最低 macOS 13；安装包同时支持 Apple Silicon 和 Intel。EasyTier core 版本固定并在安装包内提供，不依赖用户机器上已有版本。Helper 首次连接某个后端时，从该后端 HTTPS 地址获取 profile 公钥并 pin；后续 profile 必须匹配 pin。pin 不匹配时拒绝连接并要求显式重新信任，不允许静默替换。不同公司可以使用同一个 pkg 和不同后端签名密钥。

- **F8 安装、升级与信任失败处理**
  Helper 安装失败、LaunchDaemon 无法启动、App 复制失败、旧 Helper 停止失败时，安装器返回明确失败；不留下无法启动的半安装状态。升级失败时已有 App/Helper 应保持原版本可用，或提供明确的重新安装路径。后端切换导致 profile 公钥不匹配时，App 显示“后端已变更，需要重新信任”，在用户确认前不重置 pin、不连接。

- **F9 发布物安全**
  发布包不包含 credential secret、network_secret、OIDC client_secret、SSH 私钥或 profile 私钥。profile 公钥、App 版本、默认控制面地址和更新源可以公开。Release asset 通过 HTTPS 分发，提供 SHA-256；第一版不做静默替换。

- **F10 Gatekeeper 与用户提示**
  第一版安装包为未签名/未公证或 ad-hoc 签名。安装/首次打开被 Gatekeeper 拦截时，运行说明必须给出可执行的人工放行步骤；App 内也要有简短提示。用户已接受这一限制，但后续具备 Developer ID 时应无需改代码即可切换签名/公证流程。

## 非功能需求

- **N1** CI 构建必须可重复：固定 EasyTier core 版本、Go/Node/Swift 工具链版本和依赖锁文件，不在开发者本机生成发布包。
- **N2** universal 二进制：App、Helper 必须同时包含 arm64 和 x86_64；EasyTier core 由两个架构 lipo 成 universal，或打包双架构可执行文件。
- **N3** 安装包和 App 不依赖本地用户已有的 EasyTier/GUI/配置；不与 POC 安装争用端口或 socket。
- **N4** 更新检查必须容忍离线、GitHub 限流、Release 缺失和网络错误；不能阻塞登录、连接或主窗口。
- **N5** 更新检查只读后端指定的公开更新源，不携带 GitHub Token、OIDC token、设备密钥或用户身份。
- **N6** 普通员工安装后无需终端；所有系统权限操作由 Installer 一次完成。
- **N7** 安装包体积和构建时间合理；不在 CI 中把无关的 server/web 产物塞进 Mac 包。
- **N8** 现有 ad-hoc/手动安装用户可以通过 pkg 覆盖安装，不需要先卸载。

## 不做的事

- 不做静默自动安装 pkg、静默替换 root Helper 或绕过 macOS Installer。
- 不引入 Sparkle appcast；第一版使用 GitHub Releases API 检查 + 下载 pkg。
- 不做 Developer ID 签名、公证、stapling 或 App Store 分发。
- 不做 MDM/Intune/Jamf 推送配置。
- 不做自动回滚、增量更新、差分升级或后台静默更新。
- 不在 pkg 中打包控制面/数据库/EasyTier 管理节点服务。
- 不改变 OIDC 登录协议、设备签名、profile 格式或 2.7 central credential API。
- 不强制所有部署使用同一个后端；默认地址固定，但支持高级自建后端切换。
- 不在不同部署间共享 profile 签名私钥；通过首次 pin 的后端公钥实现多后端兼容。
- 不自动安装或升级第三方 EasyTier GUI。

## 验收标准

- **AC1（F1）** 推送 `v0.2.0` tag 后，Actions 成功产出 universal `.pkg` 并发布到公开 Release；下载链接无需登录。
- **AC2（F2/F3/F4）** 在一台没有安装过 BinERP 的 Mac 上双击 pkg，授权一次管理员密码，打开 App 后使用构建默认后端，无需任何终端/服务地址/网络配置，完成 OIDC 登录并连接。
- **AC3（F2/F7）** pkg 安装后 Helper 为 running，EasyTier core 为包内版本；App、Helper、core 架构均为 universal。
- **AC4（F8）** 在已有旧版安装的 Mac 上安装新 pkg，旧 Helper/daemon 被替换，App 与 Helper 版本匹配，连接正常。
- **AC5（F5/F6）** 修改一台 Mac 上的 App 版本为旧版后启动，App 检测到最新 Release，显示版本提示；点击下载能打开新 pkg；离线时无阻塞且无崩溃。
- **AC6（F5/F6）** 用户选择“稍后”后同一版本不在本轮重复打扰；新的更高版本仍会提示。
- **AC7（F9）** 对 pkg 内容、App 配置、日志和 Release asset 做扫描，未发现 credential/network secret、OIDC secret、SSH 私钥或 profile 私钥。
- **AC8（F10）** 未签名 pkg 的 Gatekeeper 放行步骤可执行；执行后安装/登录/连接可用。
- **AC9（N4/N5）** 断网、GitHub 限流、Release 无 pkg asset 时 App 仍可启动、登录和连接，更新检查失败不阻断主功能。
- **AC10（N8）** 当前 ad-hoc/手动安装用户安装 pkg 后不需要卸载或重新登录（现有会话/设备注册仍有效）。
- **AC11（F3/F3.1/F7）** 同一个 pkg 在高级设置中切换到另一个自建后端，首次连接提示信任新后端并获取新的 profile 公钥；确认后 OIDC 登录、设备和连接正常。切回原后端或切换未确认时，不会静默覆盖已有 pin。
- **AC12（F5）** 后端配置返回自定义公开更新源时，App 使用该源检查版本；更新源缺失时回退到构建默认值或静默跳过。
