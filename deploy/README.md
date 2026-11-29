# 百务 BAIWU 部署

EasyTier 2.7 控制面、gateway、proxy 与 BFF 关联的完整教程见官网
[EasyTier 2.7 部署与配置](https://www.baiwu.gataccay.com/easytier/)。

支持两种方式：

- Docker / Compose：使用 GHCR 后端镜像，推荐。
- systemd：使用 `binerp.service` 和本目录其他文件。

## 1. 容器镜像

每次推送 `v*` tag 时，`.github/workflows/release.yml` 会构建并推送：

```text
ghcr.io/bin-hy/baiwu:v0.4.1
ghcr.io/bin-hy/baiwu:0.4.1
ghcr.io/bin-hy/baiwu:latest
```

镜像支持 `linux/amd64` 与 `linux/arm64`，以 UID `10001` 非 root 运行。

GHCR 新 package 默认可能为 private，需要二选一：

- 在 GitHub package 设置中将 `baiwu` 改为 public；
- 或部署机执行 `docker login ghcr.io` 后拉取。

## 2. 初始化

```bash
cd deploy
cp binerp.container.env.example binerp.container.env
chmod 600 binerp.container.env

# 首次部署生成 profile 签名私钥（写入 /data 卷）
docker compose run --rm binerp gen-profile-key /data/profile.key

# 生成管理员 Argon2id 哈希，写入 ADMIN_SEED_PASSWORD_HASH
printf '%s\n' 'your-strong-password' | \
  docker compose run --rm -T binerp hash-password
```

`binerp.container.env` 中的 OIDC、EasyTier central、管理员密码哈希只存在于服务器，不进入 GitHub Actions，也不进入镜像。Compose 使用 `format: raw` 读取该文件，避免 Argon2 哈希中的 `$` 被变量替换；需要 Docker Compose 2.24 或更高版本。

启动：

```bash
docker compose pull
docker compose up -d
docker compose ps
curl -fsS http://127.0.0.1:8080/healthz
```

容器只绑定回环地址；TLS 由 Nginx/Caddy 终止，参考 `nginx.conf.example`。

### EasyTier central 与 Caddy 同机

如果 `easytier-web` 只监听宿主机 `127.0.0.1:11211`，普通 bridge 容器无法访问。可使用 host network：

- 参考 `docker-compose.host.yml.example`
- `HTTP_ADDR` 绑定 Docker bridge gateway，例如 `172.18.0.1:18082`
- Caddy 站点参考 `caddy-baiwu.conf.example`，反代到同一个 gateway
- 不要绑定 `0.0.0.0`，避免绕过 Caddy 暴露明文 HTTP

如果服务器访问 GHCR 很慢，可以先用可用的 GHCR 镜像代理拉取，再通过 `.env` 的 `BINERP_IMAGE` 指向代理镜像。

## 3. 数据与备份

持久化目录为命名卷 `binerp-data`，挂载到 `/data`：

```text
/data/binerp.db
/data/profile.key
```

备份时同时备份 SQLite 和 profile 私钥：

```bash
docker compose stop binerp
docker compose cp binerp:/data/binerp.db /backup/binerp-$(date +%F).db
docker compose cp binerp:/data/profile.key /backup/profile.key
docker compose start binerp
```

镜像内没有 SQLite CLI；如需不停机备份，可从宿主机使用 SQLite 的在线备份接口读取卷内数据库。

升级：

```bash
docker compose pull
docker compose up -d
```

固定版本时在 `.env` 或 shell 设置：

```bash
BINERP_IMAGE=ghcr.io/bin-hy/baiwu:v0.4.1 docker compose up -d
```

## 4. GitHub Actions 配置

在仓库 `Settings → Environments` 新建 `production` 环境，并配置 Environment variable：

| 变量 | 必填 | 说明 |
|------|------|------|
| `BINERP_BASE_URL` | 是 | macOS 客户端默认后端，必须是 `https://` |
| `BINERP_UPDATE_FEED` | 否 | 默认使用当前仓库 latest Release API |

后端运行时变量不要配置在 GitHub Actions；它们属于服务器上的 `binerp.container.env`。

发布流程：

1. 用 changelog / release-note skill 编写 `.github/release-notes/v<version>.md`。
2. 推送 `v<version>` tag。
3. workflow 构建后端镜像、构建 macOS pkg，二者成功后创建 GitHub Release。
4. Release notes 从版本文件读取；缺少对应文件时 macOS job 会提前失败。

## 5. systemd 部署

不使用容器时继续参考 `binerp.service`：

```bash
sudo install -d -m 750 -o binerp -g binerp /var/lib/binerp/data
sudo install -m 600 -o binerp -g binerp binerp.env /etc/binerp/binerp.env
sudo install -m 755 bin-erp /usr/local/bin/bin-erp
sudo systemctl daemon-reload
sudo systemctl enable --now binerp
```

环境变量说明见 `binerp.env.example`。
