# 百务 BAIWU 品牌与官网 Tasks

## 文件清单

| 操作 | 文件 | 职责 |
|------|------|------|
| 新建 | `assets/brand/*.svg` | 归一印、字标、单色版、App 图标源 |
| 新建 | `assets/brand/README.md` | 品牌颜色与使用规则 |
| 新建 | `mac/Branding/make-icns.sh` | SVG → PNG → ICNS |
| 修改 | `mac/App/Info.plist` | 显示名、App 图标声明 |
| 修改 | `mac/build.sh` | 构建时生成并复制 AppIcon.icns |
| 修改 | `mac/App/Sources/` | 用户可见文案改为百务 |
| 修改 | `web/index.html`、`web/src/**` | 管理端品牌 |
| 修改 | `web/public/favicon.svg` | 管理端 favicon |
| 修改 | `server/internal/httpapi/client_config.go`、测试 | 公开 product_name |
| 新建 | `site/` | Astro 官网 |
| 修改 | `.gitignore`、`.github/workflows/ci.yml` | 官网依赖/构建检查 |
| 修改 | `README.md`、发布文档 | 品牌说明 |

## T1: 品牌 SVG 源

**文件：** `assets/brand/baiwu-mark.svg`、`baiwu-mark-mono.svg`、`baiwu-lockup.svg`、`baiwu-app-icon.svg`、`README.md`
**依赖：** 无
**步骤：**
1. 用圆角印章和汇聚线条构成抽象“百”。
2. 建立深青绿/墨色/薄荷色 token。
3. 输出主图标、单色、横版组合和 1024 App 图标。
4. 写最小尺寸、留白和禁止用法。

**验证：** SVG 可由浏览器和 `sips` 打开；1024 图标在 16px 仍可辨识。

## T2: Mac 图标管线

**文件：** `mac/Branding/make-icns.sh`、`mac/App/Info.plist`、`mac/build.sh`
**依赖：** T1
**步骤：**
1. 用 `sips` 从 SVG 生成完整 iconset。
2. 用 `iconutil` 生成 `AppIcon.icns`。
3. `build.sh` 在签名前生成并复制到 `Contents/Resources`。
4. Info.plist 增加 `CFBundleIconFile=AppIcon`。

**验证：** 构建后的 App bundle 存在 `.icns`，`iconutil` 能解包，App 可启动。

## T3: Mac 公开品牌文案

**文件：** `mac/App/Sources/*.swift`
**依赖：** 无
**步骤：**
1. 替换菜单栏、窗口、登录、设置、设备页、更新和 OIDC 文案。
2. 登录副标题改为“企业网络与业务工作台”。
3. 下载文件名改为 `BAIWU-<version>.pkg`。
4. 保留 `BinERP.MainWindow`、`binerp:*`、Info key、Bundle ID 和 Helper 文案中的内部标识。

**验证：** `rg` 检查公开字符串；Swift 编译通过。

## T4: 管理端与后端品牌

**文件：** `web/index.html`、`web/src/router.ts`、`web/src/components/Layout.vue`、`web/src/views/Login.vue`、`web/public/favicon.svg`、`server/internal/httpapi/client_config.go`、`client_config_test.go`
**依赖：** T1
**步骤：**
1. 标题、侧边栏和登录页改为百务。
2. favicon 换成归一印。
3. `product_name` 改为 `百务`。
4. 更新测试。

**验证：** `npm run check && npm run build`；`go test ./internal/httpapi`。

## T5: 官网脚手架与设计系统

**文件：** `site/package.json`、`astro.config.mjs`、`tsconfig.json`、`src/styles/global.css`、`src/layouts/BaseLayout.astro`、`src/components/*`、`src/data/*`
**依赖：** T1
**步骤：**
1. 初始化 Astro 静态项目，添加 sitemap。
2. 建立百务颜色、字号、间距、按钮、卡片和动效 token。
3. 实现 header/footer、品牌标、Section、FeatureGrid、ArchitectureFlow。
4. 添加响应式导航和无障碍焦点。

**验证：** `npm run build` 成功；首页桌面/移动端导航可用。

## T6: 官网页面

**文件：** `site/src/pages/*.astro`
**依赖：** T5
**步骤：**
1. 完成首页、产品、解决方案、安全、下载、快速开始、更新日志、关于和 404。
2. 使用真实已实现能力，ERP 只写规划。
3. 建立统一的 CTA 和下载入口。

**验证：** 所有路由返回 200；内部链接无死链。

## T7: 下载与 Release 渐进增强

**文件：** `site/src/scripts/download.ts`、`release.ts`、`DownloadPanel.astro`、`ReleaseList.astro`、`src/data/releases.ts`
**依赖：** T6
**步骤：**
1. 静态 fallback 显示 v0.2.4 和 macOS 要求。
2. 使用 GitHub latest API 更新版本、日期、notes 和 SHA。
3. 主下载始终使用 `releases/latest/download/BinERP-macos-universal.pkg`。
4. API 失败时保留 fallback。

**验证：** 断网/API 失败仍可下载；成功时版本更新。

## T8: SEO、OG 与 Cloudflare 交付

**文件：** `site/src/layouts/BaseLayout.astro`、`site/public/_headers`、`_redirects`、`robots.txt`、`site/public/og/baiwu-og.png`、`site/README.md`
**依赖：** T5
**步骤：**
1. 每页 title/description/canonical/OG。
2. 生成 sitemap、robots 和 1200×630 OG。
3. 配置 Cloudflare Pages root/build/output、www 域名。
4. 添加安全头和静态缓存。

**验证：** 构建产物包含 sitemap、robots、OG；无密钥。

## T9: 文档与 CI

**文件：** `README.md`、`mac/Packaging/README.md`、`deploy/README.md`、`.github/workflows/ci.yml`、`.github/workflows/release.yml`
**依赖：** T3、T8
**步骤：**
1. README 首屏改为百务，说明内部 codename。
2. 发布标题改为百务 BAIWU，asset 名不变。
3. CI 增加 site check/build。
4. 更新部署和打包文档中的公开品牌。

**验证：** CI YAML 合法；README 内部路径未变。

## T10: 验证与交付

**文件：** 全部
**依赖：** T1–T9
**步骤：**
1. 构建 Mac App，检查新图标和显示名。
2. 构建 admin、server、site。
3. 预览官网所有路由。
4. 检查内部 ID 和 asset 名未变。
5. 扫描产物无密钥。

**验证：** checklist 全部通过；构建产物可交付。

## 执行顺序

```text
T1 → T2 → T3
  ↘
   T4
  ↘
   T5 → T6 → T7
            ↘
             T8
T3,T8 → T9 → T10
```
