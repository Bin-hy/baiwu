# 百务 BAIWU 品牌与官网 Spec

## 背景

当前产品对外仍使用 BinERP：

- GitHub 仓库已使用 `Bin-hy/baiwu`。
- 生产后端为 `https://baiwu.gataccay.com`，对外提供 OIDC 登录、设备注册、profile 签发和管理端。
- macOS 客户端已有 universal pkg、自动更新和 GHCR 后端镜像。
- 当前没有官网，根域名由控制面使用，产品视觉仍为默认系统样式。

产品正式采用：

- 中文名：百务
- 英文名：BAIWU
- Slogan：百务归一，经营有序。
- 定位：企业网络与业务工作台；当前聚焦统一网络接入，未来扩展为 ERP 业务平台。

本次只做品牌层升级，不改内部协议、路径和已部署标识，避免破坏已安装客户端和 EasyTier 服务。

## 目标

- 对外统一使用“百务 / BAIWU”品牌和“百务归一，经营有序。”标语。
- 设计“归一印”品牌图形，输出可用于 Mac App 的 SVG 和图标资源。
- 使用 Astro 构建完整品牌官网，部署目标为 Cloudflare Pages，绑定 `www.baiwu.gataccay.com`。
- 官网提供产品介绍、方案、安全架构、下载、快速开始、更新日志和关于页面。
- 保持现有 `binerp` 内部标识、Bundle ID、Helper 路径、API、数据库和更新机制不变。

## 功能需求

- **F1 品牌层改名**
  macOS App、菜单栏、登录页、设置页、管理端和公开文档中的用户可见名称统一为“百务”；英文标题使用 `BAIWU`。保留内部 `binerp` 标识，包括 Bundle ID、Helper/daemon/socket 路径、环境变量、API 路径、数据库文件名和 pkg asset 名。

- **F2 品牌文案**
  统一品牌名称、Slogan、产品定位和页面标题。官网介绍当前能力时只描述已实现的 OIDC、设备信任、EasyTier 网络、短期 credential、管理端和自动更新；ERP 定位明确写为后续方向，不宣称已完成完整 ERP。

- **F3 归一印 Logo**
  提供以“汇聚归一”为核心的品牌图形：用汇聚线条/网格构成“百”或归一意象，深青绿与墨色为主，适配深色和浅色背景。输出主组合标、独立图形、单色版和 1024px App 图标源 SVG。

- **F4 Mac 图标**
  以 SVG 为源生成 macOS 图标集和 `.icns`，加入 App bundle，并在打包流程中保留。图标无文字、具备安全边距，在小尺寸下仍可辨识。

- **F5 官网信息架构**
  官网至少包含：首页、产品能力、解决方案、安全与架构、下载、快速开始、更新日志、关于、404。导航、页脚、移动端菜单和页面间 CTA 完整可用。

- **F6 下载页**
  下载页展示 macOS 版本、系统要求、Apple Silicon/Intel 支持、最新版本、发布说明和 SHA-256 入口。主下载按钮指向最新 GitHub Release 的 pkg；无法读取 Release 信息时提供稳定的 `releases/latest` 回退链接和 Gatekeeper 放行说明。

- **F7 官网内容与视觉**
  首页突出 Slogan、统一网络入口、设备信任、管理可见性和未来 ERP 方向。使用产品截图/界面示意、能力卡片、架构流程和清晰的下载 CTA，不使用虚构客户、虚假数据或未实现功能。

- **F8 Cloudflare Pages 交付**
  提供 Astro 静态构建、Cloudflare Pages 构建命令/输出目录、`www.baiwu.gataccay.com` 绑定说明和基础缓存/安全头配置。官网不依赖 Node 服务端或数据库。

- **F9 SEO 与分享**
  每个页面有独立 title、description、canonical、Open Graph 和社交分享图；提供 sitemap、robots.txt 和结构化组织/产品信息。

- **F10 品牌应用**
  App 和管理端的使用可见品牌字符串、README、Release 标题和官网使用 BAIWU；Release asset 名保持现有 `BinERP-macos-universal.pkg`，避免破坏自动更新。

## 非功能需求

- **N1 不影响现有安装与更新**
  不修改 Bundle ID、Helper 协议、daemon label、socket、配置路径、数据库、API 路径、环境变量前缀和 pkg asset 名；已有客户端仍可覆盖升级。

- **N2 静态优先**
  官网默认输出静态 HTML/CSS/JS，不依赖后端常驻服务；下载元数据不可用时不影响页面其余内容。

- **N3 性能**
  移动端和桌面端首屏体验良好；图片使用合适尺寸和现代格式；避免为营销页引入不必要的大型运行时。

- **N4 可访问性**
  导航可用键盘操作，文本对比度满足 WCAG AA，图片有替代文本，动画尊重 `prefers-reduced-motion`。

- **N5 安全**
  官网不包含 OIDC secret、credential、profile 私钥或管理员凭据；外链使用 HTTPS；下载链接指向公开 Release。

- **N6 可维护性**
  内容与布局分离，功能、方案、更新日志等可由 Markdown/MDX 或结构化数据维护；品牌颜色和字体使用统一设计 token。

- **N7 中文优先**
  第一期官网以简体中文为主，品牌英文仅用于标识；不制作完整英文站。

## 不做的事

- 不把 Go module、Bundle ID、Helper 路径、systemd unit、`/opt` 目录、环境变量前缀和数据库文件名改成 `baiwu`。
- 不更换控制面域名，不把官网放到 `baiwu.gataccay.com` 根路径。
- 不自动部署 Cloudflare Pages，不创建 Cloudflare 账号或 DNS 记录。
- 不做博客、客户案例、团队页、完整文档中心和站内 CMS。
- 不做英文站、多语言切换、在线支付、注册试用或销售线索系统。
- 不修改 EasyTier 2.7 central/proxy 服务，不移动 `/opt/binerp-et-*`。
- 不重新设计 macOS 主窗口布局，不做 Developer ID 签名或公证。
- 不修改现有更新源、Release asset 命名和 profile/credential 协议。

## 验收标准

- **AC1（F1/F10）** App、菜单栏、登录页、设置页、管理端和 README 的公开品牌均为“百务 / BAIWU”，内部 Bundle ID、Helper 路径、API 和 asset 名保持不变。
- **AC2（F3/F4）** 仓库中存在归一印 SVG 源文件和生成的 `.icns`；App 打包后显示新图标；图标在 16px、64px、1024px 下可辨识。
- **AC3（F5）** 官网所有列出的页面可访问，导航、页脚、移动端菜单和 CTA 正常，无死链。
- **AC4（F6）** 下载页能跳转到最新 pkg；Release API 不可用时仍能通过 `releases/latest` 下载，并展示系统要求和 Gatekeeper 说明。
- **AC5（F7/F9）** 首页与产品页准确描述当前已实现能力和 ERP 后续方向；每页有 title、description、OG 和 canonical。
- **AC6（F8/N2）** `npm run build` 产出静态站点；Cloudflare Pages 使用该产物可构建成功；不依赖后端服务即可浏览。
- **AC7（N4）** 桌面与移动端布局正常；键盘可完成主要导航；对比度和 reduced-motion 检查通过。
- **AC8（N5）** 官网、SVG、构建产物中不包含密钥、管理员凭据、credential 或私有 profile key。
- **AC9（AC1/N1）** 旧版已安装客户端安装新 pkg 后仍可登录、连接和检查更新；Helper 与后端协议不变。
- **AC10（F2/F7）** 官网、App 和 Release 文案统一使用“百务归一，经营有序。”，没有把未来 ERP 能力写成当前已交付事实。
