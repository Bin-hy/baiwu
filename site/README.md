# 百务官网

Astro 静态官网，部署目标为 Cloudflare Pages：

- 域名：`https://www.baiwu.gataccay.com`
- Root directory：`site`
- Build command：`npm ci && npm run build`
- Build output：`dist`
- Node.js：22 LTS

## 本地开发

```bash
cd site
npm ci
npm run dev
```

`scripts/sync-brand.mjs` 会把仓库根目录 `assets/brand/*.svg` 同步到 `public/brand/`。

## 构建

```bash
npm run check
npm run build
npm run preview
```

## Cloudflare Pages

1. 创建 Pages 项目并连接 GitHub `Bin-hy/baiwu`。
2. Root directory 填 `site`。
3. Build command 填 `npm ci && npm run build`，输出目录 `dist`。
4. 在 Custom domains 绑定 `www.baiwu.gataccay.com`，按 Cloudflare 提示添加 CNAME。
5. 现有 `baiwu.gataccay.com` 继续指向控制面，不需要改 Caddy 或后端。

官网没有 Cloudflare Functions，也不包含 OIDC secret、credential 或任何运行时代码。
