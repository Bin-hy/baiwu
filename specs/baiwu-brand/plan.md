# 百务 BAIWU 品牌与官网 Plan

## 架构概览

本次由四个相互独立但共享品牌资产的模块组成：

- **品牌资产层**：一套 SVG 源文件和设计 token，供官网、Mac App 图标和管理端共用。
- **客户端品牌层**：只替换 macOS App、Helper 提示和管理端的用户可见品牌字符串，并接入新 App 图标；保留全部内部标识。
- **官网**：新增独立 `site/` Astro 静态站，部署到 Cloudflare Pages 的 `www.baiwu.gataccay.com`，不依赖控制面运行时。
- **发布与文档**：更新 README、Release 标题、品牌说明和 CI；Release asset 名与更新协议保持不变。

官网和客户端都不修改 API、数据库、Helper、EasyTier central/proxy 或服务器目录。品牌升级可以在不影响现有 v0.2.4 安装的情况下发布。

## 核心数据结构

### BrandTokens

```ts
interface BrandTokens {
  nameZh: string        // 百务
  nameEn: string        // BAIWU
  slogan: string        // 百务归一，经营有序。
  description: string   // 企业网络与业务工作台
  colors: {
    ink: string
    teal: string
    tealDark: string
    mint: string
    paper: string
    line: string
  }
}
```

### ReleaseInfo

```ts
interface ReleaseInfo {
  version: string
  tag: string
  publishedAt: string
  releaseURL: string
  pkgURL: string
  shaURL: string
  notes: string[]
  source: 'github' | 'fallback'
}
```

官网下载页先渲染 fallback，再尝试 GitHub API 获取最新 Release；失败时继续使用稳定的 latest download 链接。

### SiteNavItem / Feature / Solution

```ts
interface SiteNavItem { label: string; href: string }
interface Feature { title: string; summary: string; icon: string }
interface Solution { audience: string; problem: string; outcome: string }
```

内容放在 `site/src/data/`，页面只负责布局和组合，避免营销文案散落在组件内。

### BaseLayoutProps

```ts
interface BaseLayoutProps {
  title: string
  description: string
  canonicalPath: string
  ogImage?: string
  noindex?: boolean
}
```

### IconBuildSpec

```ts
interface IconBuildSpec {
  source: string        // assets/brand/baiwu-app-icon.svg
  output: string        // mac/App/Resources/AppIcon.icns
  sizes: number[]       // 16, 32, 64, 128, 256, 512, 1024
}
```

## 模块设计

### 1. 品牌资产

**职责：** 提供唯一 Logo 源和颜色、间距、使用规则。

**输出：**

```text
assets/brand/
├── baiwu-mark.svg          — 独立图形，用于 favicon、头像
├── baiwu-mark-mono.svg     — 单色版
├── baiwu-lockup.svg        — 图形 + 百务 + BAIWU
├── baiwu-app-icon.svg      — 1024px App 图标源
└── README.md               — 颜色、留白、最小尺寸、禁止用法
```

“归一印”图形使用圆角方形印章轮廓，内部用向中心汇聚的线条构成“百”的抽象结构；主色为深青绿与墨色，小面积薄荷色作为网络连接高光。图形不依赖复杂滤镜，保证 `sips` 能稳定转成 PNG。

**依赖：** 无。

### 2. macOS App 品牌与图标

**职责：** 只改变用户可见名称和图标，不改变运行时标识。

**改动：**

- `mac/App/Info.plist`：
  - `CFBundleDisplayName` → `百务`
  - `CFBundleName` → `百务`
  - 新增 `CFBundleIconFile` → `AppIcon`
  - 保留 `CFBundleIdentifier`、`CFBundleExecutable`、`BinERPBaseURL`、`BinERPUpdateFeed`、`BinERPUpdateAssetName`
- `mac/App/Sources/` 的公开文案：
  - 菜单栏、主窗口标题、登录页、设置页、帮助提示、更新提示、OIDC 文案统一为“百务”。
  - 登录页副标题改为“企业网络与业务工作台”。
  - 保留 `BinERP.MainWindow`、`binerp:*` 等内部标识。
- 下载文件名从 `BinERP-<version>.pkg` 改为 `BAIWU-<version>.pkg`，不影响安装。
- 新增 `mac/Branding/make-icns.sh`：
  - 读取 `assets/brand/baiwu-app-icon.svg`
  - 用 macOS 自带 `sips` 生成 16–1024 的 PNG
  - 用 `iconutil` 生成 `AppIcon.icns`
- `mac/build.sh` 在签名前调用图标脚本，把 `AppIcon.icns` 放入 `Contents/Resources/`。
- 保留 pkg 内 App 路径 `Applications/BinERP.app`、pkg 名 `BinERP-macos-universal.pkg` 和 Helper 路径，确保已有安装可覆盖升级。

**依赖：** 品牌资产。

### 3. 管理端品牌

**职责：** 将 Web 管理端的公开品牌改为百务，不改变路由和 API。

**改动：**

- `web/index.html`：标题改为“百务网络控制台”，favicon 指向新标记。
- `web/src/router.ts`：默认 document title 改为“百务”。
- `web/src/components/Layout.vue`：侧边栏品牌改为百务。
- `web/src/views/Login.vue`：登录 eyebrow 改为“百务 · 企业网络”。
- `web/public/favicon.svg`：替换为归一印简化版。
- `server/internal/httpapi/client_config.go`：`product_name` 改为 `百务`，其余字段不变。
- 更新对应测试期望。

**依赖：** 品牌资产。

### 4. 官网基础架构

**职责：** 提供静态、可部署到 Cloudflare Pages 的品牌官网。

**技术：**

- Astro 静态输出，`site/` 独立 npm 项目。
- 纯 Astro 组件 + CSS 自定义属性；不引入 React/Vue 运行时。
- 使用 Astro scoped CSS、全局 token 和少量客户端脚本。
- `@astrojs/sitemap` 生成 sitemap；自写 `BaseLayout` 处理 SEO。
- 图片优先使用 SVG 和 CSS 构图；不使用未授权图库。
- 站点 canonical：`https://www.baiwu.gataccay.com`。

**页面：**

```text
/                 首页
/product/         产品能力
/solutions/       行业与场景方案
/security/        安全与架构
/download/        下载
/start/           快速开始
/changelog/       更新日志
/about/           关于百务
/404              404
```

**依赖：** 品牌资产。

### 5. 官网视觉与内容组件

**职责：** 把品牌语言落成可复用的页面模块。

**组件：**

- `SiteHeader` / `MobileNav` / `SiteFooter`
- `BrandSymbol` / `BrandLockup`
- `Hero`、`SectionHeading`、`FeatureGrid`、`BentoCard`
- `ArchitectureFlow`：展示 Mac App → BFF → EasyTier central → proxy 节点
- `SecurityPillars`
- `DownloadPanel`
- `ReleaseList`
- `Reveal`：滚动进入动画，尊重 reduced-motion

**首页结构：**

1. 品牌首屏：Logo、Slogan、产品定位、下载 CTA
2. 三个核心价值：统一入口、设备可信、网络可控
3. 架构流程图
4. 能力矩阵（OIDC、设备密钥、短期凭据、Split Tunnel、审计、自动更新）
5. VPN 与 ERP 扩展路线
6. 安全说明
7. 下载 CTA
8. 页脚

不使用虚构客户 logo、虚构成功案例或未交付的 ERP 模块。

### 6. 下载与更新日志

**职责：** 让下载页始终指向最新 Release，同时在 GitHub API 不可用时仍能下载。

**下载页：**

- 静态 fallback：当前 `v0.2.4`、macOS 13+、Apple Silicon + Intel。
- 主按钮使用稳定地址：
  `https://github.com/Bin-hy/baiwu/releases/latest/download/BinERP-macos-universal.pkg`
- SHA 按钮使用同名 `.sha256`。
- 页面加载后请求 GitHub latest release，更新版本、发布日期、notes 和校验链接。
- API 失败、限流、断网时保留 fallback，不阻塞页面。
- 明确 Gatekeeper 未签名/未公证的放行说明。

**更新日志页：**

- 静态展示最近版本的摘要和 GitHub 链接。
- 页面加载后可补充最新 release；失败时保留静态内容。
- Release asset 名保持 `BinERP-macos-universal.pkg`，避免破坏 App 更新。

### 7. SEO、可访问性与 Cloudflare

**职责：** 让官网可索引、可分享、可访问，并可稳定部署。

**实现：**

- 每页独立 title/description/canonical/OG。
- 生成 `sitemap-index.xml`、`robots.txt` 和 1200×630 OG 图。
- `site/public/_headers`：安全头、静态资源缓存。
- `site/public/_redirects`：无尾斜杠路径和旧入口的轻量跳转。
- `site/README.md`：Cloudflare Pages 构建命令、输出目录、Node 版本、www 域名绑定方式。
- 不在站点中放 Cloudflare token、GitHub token 或其他密钥。
- 首页和关键 CTA 在无 JS 时仍可导航和下载。

### 8. 发布与文档

**职责：** 统一对外品牌，同时保留升级兼容。

**实现：**

- README、`mac/Packaging/README.md`、`deploy/README.md` 和版本说明更新品牌名。
- Release workflow 的 Release 标题改为“百务 BAIWU <tag>”；workflow 文件名和 asset 名不变。
- `.github/release-notes/` 后续版本使用百务品牌；已发布的 v0.2.4 不改历史 Release。
- CI 增加官网构建检查，不自动部署 Cloudflare。

## 模块交互

### 客户端构建

```text
assets/brand/baiwu-app-icon.svg
  → mac/Branding/make-icns.sh
  → mac/App/Resources/AppIcon.icns
  → mac/build.sh 复制到 Contents/Resources
  → codesign
  → build-pkg.sh
  → universal pkg
```

名称、图标和公开文案改变，但 Bundle ID、Helper、profile、API、asset 名不变，所以旧版本可以覆盖升级。

### 官网上线

```text
Astro site
  → npm run build
  → site/dist
  → Cloudflare Pages (www.baiwu.gataccay.com)
```

官网只读 GitHub Release API 和公开下载地址；不访问控制面 API，不持有服务端凭据。

### 下载页数据

```text
静态 HTML (fallback v0.2.4)
  → 可选 fetch GitHub releases/latest
  → 成功：更新版本、日期、notes、SHA
  → 失败：保留 latest/download 稳定链接
```

### 后端品牌

```text
GET /api/client/config
  product_name: 百务
  update_feed: 不变
  update_asset_name: BinERP-macos-universal.pkg
```

## 文件组织

```text
assets/brand/
├── baiwu-mark.svg
├── baiwu-mark-mono.svg
├── baiwu-lockup.svg
├── baiwu-app-icon.svg
└── README.md

mac/
├── Branding/make-icns.sh
├── App/Resources/AppIcon.icns        (generated, optionally committed)
├── App/Info.plist                    (display name + icon key)
└── build.sh                          (icon generation + copy)

web/
├── index.html
├── public/favicon.svg
└── src/{router.ts,components/Layout.vue,views/Login.vue}

server/internal/httpapi/client_config.go

site/
├── package.json
├── astro.config.mjs
├── tsconfig.json
├── public/{favicon.svg,og/baiwu-og.png,_headers,_redirects,robots.txt}
├── src/
│   ├── layouts/BaseLayout.astro
│   ├── components/{SiteHeader,SiteFooter,BrandSymbol,Hero,FeatureGrid,ArchitectureFlow,DownloadPanel,ReleaseList}.astro
│   ├── data/{site.ts,product.ts,releases.ts}
│   ├── scripts/download.ts
│   ├── styles/global.css
│   └── pages/{index,product,solutions,security,download,start,changelog,about,404}.astro
└── README.md

.github/workflows/ci.yml               (增加 site build/check)
README.md
```

## 技术决策

| 决策点 | 选择 | 理由 |
|--------|------|------|
| 改名范围 | 品牌层改名 | 避免破坏 v0.2.4 客户端、Helper 和 EasyTier 部署 |
| 官网框架 | Astro 静态输出 | 内容型官网、SEO/性能好，Cloudflare Pages 零服务端依赖 |
| 官网域名 | `www.baiwu.gataccay.com` | 不动现有 API 根域名，CNAME 即可上线 |
| 样式方案 | CSS token + Astro scoped CSS | 无 UI 框架运行时，视觉可控、体积小 |
| 下载数据 | 静态 fallback + GitHub API 渐进增强 | 限流/断网仍可下载，新 Release 无需重建站点 |
| 下载资产 | 保持 `BinERP-macos-universal.pkg` | 兼容现有 App 更新和 Release 历史 |
| 图标生成 | SVG → `sips` → `iconutil` | 只用 macOS 自带工具，CI 可重复生成 |
| 官网部署 | Cloudflare Pages，用户配置 | 不占 cloudsh，不修改 Caddy |
| ERP 文案 | 标注“规划中” | 不把未来能力写成当前已交付 |
| 内部标识 | 全部保留 | Bundle ID、Helper、API、数据库和部署无需迁移 |

## 验证策略

- Logo：检查 SVG 源、16/32/64/128/256/512/1024 导出和 `.icns` 生成。
- App：构建 universal bundle，确认新图标、显示名和旧 Bundle ID 同时存在；本地安装后检查 Helper 和更新链路。
- 管理端：`npm run check` 和 `npm run build`；登录页、标题、favicon 品牌更新。
- 官网：`astro check` + `npm run build`；本地预览检查所有路由、移动端、下载 fallback、GitHub API 成功和失败两种状态。
- SEO：检查每页 canonical、OG、sitemap、robots 和 JSON-LD。
- Cloudflare：按 README 用 `npm ci && npm run build`、输出 `dist`，确认不依赖后端服务。
- 兼容性：用旧版安装基础验证新 pkg 可覆盖安装，Bundle ID、Helper 协议、asset 名未变。
