# 百务 BAIWU 品牌与官网 Checklist

> 每一项通过运行代码或观察行为验证。

## 品牌与兼容

- [ ] App 菜单栏、窗口、登录页、设置页均显示“百务”（验证：构建启动 App 并观察界面）
- [ ] 管理端标题、侧边栏和登录页显示百务（验证：`npm run build` 后打开 `/admin/`）
- [ ] `CFBundleIdentifier` 仍为 `com.binhy.binerp.app`（验证：`defaults read` 或 `PlistBuddy`）
- [ ] Helper daemon、socket、配置路径未改名（验证：`rg` 检查构建脚本和 plist）
- [ ] Release asset 名仍为 `BinERP-macos-universal.pkg`（验证：打包产物和 workflow）
- [ ] 旧安装可覆盖新 pkg，登录和更新源不变（验证：本地安装测试）

## 品牌视觉

- [ ] `assets/brand/` 存在 mark、mono、lockup、app-icon SVG（验证：文件存在且 SVG 可解析）
- [ ] App bundle 包含 `AppIcon.icns`（验证：构建后 `Compiled Resources`）
- [ ] 图标在 16px、64px、1024px 下可辨识（验证：iconset 导出检查）
- [ ] 官网 favicon 与归一印一致（验证：页面图标）

## 官网

- [ ] Astro 生产构建成功（验证：`npm run build`）
- [ ] 所有页面和 CTA 可访问（验证：预览 `/`、`/product/`、`/solutions/`、`/security/`、`/download/`、`/start/`、`/changelog/`、`/about/`）
- [ ] 桌面和移动端布局正常（验证：浏览器窄屏/宽屏检查）
- [ ] 键盘可完成导航（验证：Tab 遍历 header/footer/CTA）
- [ ] 动画尊重 `prefers-reduced-motion`（验证：系统减少动态效果）
- [ ] 每页有 title、description、canonical、OG（验证：查看 HTML head）
- [ ] sitemap、robots、OG PNG 存在（验证：构建产物）

## 下载

- [ ] 静态渲染 v0.2.4 和 macOS 13+/Universal 信息（验证：禁用 JS 打开下载页）
- [ ] 无 JS 时主按钮仍指向 latest/download pkg（验证：HTML href）
- [ ] GitHub API 成功时显示最新版本（验证：联网打开页面）
- [ ] GitHub API 失败时限流/断网仍可下载（验证：DevTools 阻断 API）
- [ ] SHA 链接和 Gatekeeper 说明可访问（验证：点击/阅读）
- [ ] 官网/构建产物不含 token、credential、私钥（验证：`rg` 扫描）

## 内容与定位

- [ ] 首页使用“百务归一，经营有序。”（验证：页面文本）
- [ ] ERP 只标注规划，不写成已交付（验证：产品/解决方案页）
- [ ] 不出现虚构客户、案例或指标（验证：内容审阅）

## 工程

- [ ] `swiftc` / `mac/build.sh` 成功
- [ ] `go test ./...` 通过
- [ ] `go vet ./...` 通过
- [ ] `web` 的 `npm run check && npm run build` 通过
- [ ] `site` 的 `npm run check && npm run build` 通过
- [ ] CI YAML 合法；site job 可在 GitHub Runner 运行
- [ ] 工作区无意外二进制、密钥或构建缓存

## 端到端

- [ ] 场景 1：从旧版 App 安装新品牌 pkg → 显示新图标和“百务”，仍能登录、连接和检查更新
- [ ] 场景 2：访问官网首页 → 点击下载 → 打开最新 pkg 下载或 Release
- [ ] 场景 3：断网访问下载页 → 页面正常显示 fallback 和 latest/download 链接
- [ ] 场景 4：管理端登录 → 标题、favicon、侧边栏为百务，现有网络/设备功能不回归
