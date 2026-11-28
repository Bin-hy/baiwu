# BinERP Tasks

## 文件清单

| 操作 | 文件 | 职责 |
|---|---|---|
| 新建 | `server/go.mod`、`server/cmd/bin-erp/main.go` | 模块入口、启动/停机 |
| 新建 | `server/internal/config/config.go` | 环境配置与校验 |
| 新建 | `server/internal/store/db.go`、`migrate.go`、`models.go` | SQLite、迁移、模型 |
| 新建 | `server/internal/store/*_repo.go` | 领域仓储 |
| 新建 | `server/internal/store/migrations/0001_init.sql` | 初始 schema |
| 新建 | `server/internal/auth/*.go` | 密码/会话/CSRF/OIDC/设备签名 |
| 新建 | `server/internal/network/service.go`、`ipam.go` | 网络 CRUD、IPAM |
| 新建 | `server/internal/easytier/adapter.go`、`ssh.go` | SSH 适配器 |
| 新建 | `server/internal/profile/signer.go`、`types.go` | profile 签名 |
| 新建 | `server/internal/audit/service.go` | 审计 |
| 新建 | `server/internal/httpapi/*.go` | API/中间件/静态资源 |
| 新建 | `server/internal/httpapi/embed.go`、`server/webdist/` | 内嵌 Vue |
| 新建 | `web/` | Vue 3 + TS 管理端 |
| 新建 | `mac/` | SwiftUI App + Helper |
| 新建 | `README.md`、`.gitignore` | 运行说明/忽略产物 |

## T1: 仓库骨架与配置

**文件：** `server/go.mod`、`server/cmd/bin-erp/main.go`、`server/internal/config/config.go`、`.gitignore`  
**依赖：** 无  
**步骤：**
1. 初始化 Go module `bin-erp/server`，添加 modernc sqlite、go-oidc、oauth2、x/crypto、uuid。
2. 定义 Config：HTTPAddr、DBPath、OIDC issuer/client/secret/Mac redirect/admin redirect、AdminSeedUsername/PasswordHash、DefaultNetworkID、ProfileKeyPath、AuditRetention、SSHUser/KeyPath。
3. 启动时校验必填项并快速失败。
4. `.gitignore` 排除 `.env`、`data/`、`bin/`、`web/node_modules`、`web/dist`、`mac/build`。

**验证：** `cd server && go build ./...`。

## T2: SQLite 连接与迁移

**文件：** `server/internal/store/db.go`、`migrate.go`、`migrations/0001_init.sql`  
**依赖：** T1  
**步骤：**
1. 打开 SQLite，设置 WAL、foreign_keys、busy_timeout。
2. 内嵌迁移并按序执行，记录 `schema_migrations`。
3. 初始表：admins、admin_sessions、users、user_sessions、networks、devices、credentials、audits、settings、device_nonces。
4. 约束：network_name 唯一、devices FK、credentials 不存 secret。

**验证：** 空库启动后表存在；重复迁移幂等；`go test ./internal/store/...`。

## T3: 仓储层

**文件：** `server/internal/store/models.go`、`admin_repo.go`、`user_repo.go`、`device_repo.go`、`network_repo.go`、`credential_repo.go`、`audit_repo.go`  
**依赖：** T2  
**步骤：**
1. 定义模型结构与扫描方法。
2. 实现 CRUD、按用户/网络/状态查询、事务内 IPAM 使用。
3. 所有写操作支持 `*sql.Tx`。
4. 不实现 secret 字段。

**验证：** 仓储单测覆盖创建/查询/状态更新/唯一约束。

## T4: 管理员密码、种子与会话

**文件：** `server/internal/auth/password.go`、`admin_session.go`、`csrf.go`  
**依赖：** T3  
**步骤：**
1. Argon2id PHC 哈希/校验；提供 `hash-password` 子命令或测试辅助。
2. 启动时若 admins 为空，用 seed username/password hash 创建管理员；无 hash 则失败。
3. 创建/校验/撤销 admin session；token 只存 SHA-256；8h 过期；CSRF token 绑定会话。
4. 首次登录 `must_change_password=true` 时拒绝其他管理 API。

**验证：** 单测：正确/错误密码、过期会话、CSRF 校验、种子只创建一次。

## T5: 管理员登录 API

**文件：** `server/internal/httpapi/admin_auth.go`、`middleware.go`  
**依赖：** T4  
**步骤：**
1. `POST /admin/api/login`：用户名/密码；成功后 Set-Cookie HttpOnly/SameSite/Path；返回 CSRF。
2. `POST /admin/api/logout`、`GET /admin/api/me`、`POST /admin/api/password`。
3. 管理 API 中间件校验 session + CSRF（GET 除外）。
4. 登录限流与统一错误文案。

**验证：** curl 登录/错误密码/无 CSRF 401/403；会话过期。

## T6: Mac OIDC 登录流程

**文件：** `server/internal/auth/oidc.go`、`server/internal/httpapi/mac_auth.go`  
**依赖：** T3、T5  
**步骤：**
1. `GET /api/auth/start` 生成 state/nonce/verifier/challenge，返回 authorize_url。
2. `POST /api/auth/callback` 交换 code、校验 ID token（iss/aud/exp/nonce），创建/更新 user、创建 user session。
3. 返回 token/user；session 只存 SHA-256；8h 过期。
4. OIDC 错误返回可读错误，不泄露内部细节。

**验证：** 使用 dev IdP/真实 IdP 完成登录；错误 state/code 被拒。

## T7: 设备注册与签名

**文件：** `server/internal/auth/device_signature.go`、`server/internal/httpapi/mac_profile.go`  
**依赖：** T6  
**步骤：**
1. `POST /api/devices/register`：session + public key/platform/name；创建设备（active），默认网络；分配 IP；绑定 user。
2. 校验公钥格式；同一用户/公钥幂等。
3. 设备签名中间件：method/path/body hash/timestamp/nonce；5 分钟窗口；nonce 表防重放；设备归属校验。
4. `/api/profile`、`/api/device/status` 必须签名。

**验证：** 注册/重复注册；坏签名、过期时间戳、重放 nonce 被拒。

## T8: 网络注册表与 IPAM

**文件：** `server/internal/network/service.go`、`ipam.go`、`server/internal/httpapi/admin_networks.go`  
**依赖：** T3、T5  
**步骤：**
1. 网络 CRUD：校验唯一名、URL、CIDR、IP 池在 CIDR 内、跨网络 IP 池不重叠。
2. 存在设备的网络不能删除；禁用网络阻止新分配/签发。
3. IPAM 在事务内分配首个空闲 IP；支持任意 IPv4 CIDR/池；释放/改 IP。
4. 所有变更写审计。

**验证：** 单测/curl：创建/更新/删除约束/池重叠/IP 分配并发。

## T9: SSH 管理适配器与 profile signer

**文件：** `server/internal/easytier/adapter.go`、`ssh.go`、`server/internal/profile/signer.go`、`types.go`  
**依赖：** T1  
**步骤：**
1. `EasyTierAdmin` 接口与 SSH 实现：固定命令模板、credential ID/group 白名单、15s 超时、known_hosts/BatchMode、JSON 解析。
2. 签发 7d、reusable=false；撤销幂等。
3. Profile signer 从 600 key 文件加载 Ed25519 seed；签名/公钥。
4. 错误映射：超时/命令失败/解析失败。

**验证：** fake SSH runner 单测；真实节点 smoke（手动）。

## T10: 凭据签发与 profile 生命周期

**文件：** `server/internal/httpapi/mac_profile.go`、`server/internal/audit/service.go`  
**依赖：** T7、T8、T9  
**步骤：**
1. `/api/profile`：事务预留下一个 credential 记录（issuing）、分配/复用 IP；调用 adapter；成功则 active、撤销旧 credential；失败标记 failed。
2. 生成 profile 并签名：version/device/network/peers/IP/credential/expiry/ready addr。
3. `/api/device/status` 返回 status/network/IP/credential 元数据。
4. 审计签发/撤销；不记录 secret。
5. 禁用/撤销/切换/轮换的设备路径在 admin API 中实现。

**验证：** 端到端 profile 签发/连接；失败回滚；旧 credential 撤销。

## T11: 管理员设备/用户/审计/概览 API

**文件：** `server/internal/httpapi/admin_devices.go`、`admin_users.go`、`admin_audits.go`  
**依赖：** T8、T10  
**步骤：**
1. 设备列表/筛选；PATCH 网络/IP；rotate/revoke/toggle。
2. 用户列表；toggle 禁用/启用：撤销 user sessions + 全部设备 credential。
3. 审计查询/筛选/分页；概览计数。
4. 服务端 admin 鉴权；404 避免枚举。

**验证：** API 集成测试；禁用用户后 profile 403；切换网络后旧 credential 失效。

## T12: 路由、静态资源与健康检查

**文件：** `server/internal/httpapi/router.go`、`embed.go`、`server/webdist/`  
**依赖：** T5–T11  
**步骤：**
1. ServeMux 注册 Mac/Admin/health；中间件顺序：request id→logging→recover→auth/CSRF。
2. 内嵌 Vue dist；`/admin` SPA fallback；API 404 JSON。
3. `/healthz` 检查 DB。
4. 优雅停机。

**验证：** 单二进制启动；health；未登录 admin 401；静态页面可加载。

## T13: Vue 管理端骨架与登录

**文件：** `web/`（Vite/Vue/TS）  
**依赖：** T12  
**步骤：**
1. 初始化 Vue 3 + TS + Vite；API client、路由、Pinia（或轻量 store）。
2. 登录页、会话/CSRF、登出、改密、OIDC 绑定。
3. 布局/导航/错误提示。
4. 构建输出到 `server/webdist`。

**验证：** `npm run build`；本地登录/登出/改密。

## T14: Vue 网络与设备页

**文件：** `web/src/views/Networks.vue`、`Devices.vue`  
**依赖：** T13  
**步骤：**
1. 网络列表/表单 CRUD/启停/删除约束提示。
2. 设备列表/筛选/切换网络/改 IP/轮换/撤销/禁用。
3. 状态/加载/错误。

**验证：** 浏览器完成网络 CRUD、设备切换和轮换。

## T15: Vue 用户、审计、概览

**文件：** `web/src/views/Users.vue`、`Audits.vue`、`Dashboard.vue`  
**依赖：** T13、T11  
**步骤：**
1. 用户列表/禁用启用。
2. 审计筛选/分页。
3. 概览计数/即将过期。

**验证：** 浏览器操作与 API 结果一致。

## T16: macOS 客户端设备密钥与登录

**文件：** `mac/App/Sources/*`、`mac/App/Info.plist`  
**依赖：** T6、T7  
**步骤：**
1. Keychain 设备 P-256 密钥、user session 存储。
2. OIDC loopback 登录（复用 POC）。
3. 设备注册、请求签名（method/path/body hash/timestamp/nonce）。
4. 状态/错误 UI。

**验证：** 新 Mac 登录/注册/签名请求；错误签名被拒。

## T17: macOS Helper 正式化与连接

**文件：** `mac/Helper/*`、`mac/install/*`  
**依赖：** T10、T16  
**步骤：**
1. root LaunchDaemon + 受限 socket（peer UID/control token）。
2. Ed25519 profile 验签、过期/设备校验、TOML 600、ET_CREDENTIAL。
3. 连接/断开/状态/日志脱敏；卸载清理。
4. Split Tunnel；无 DNS/默认路由。
5. 状态轮询：禁用/撤销/网络变更 10s 内停隧道提示。

**验证：** 安装/连接/切换/禁用/启用/卸载；睡眠唤醒。

## T18: 测试、安全扫描与性能

**文件：** `server/**/*_test.go`、`scripts/`  
**依赖：** T10–T17  
**步骤：**
1. 单测/集成/E2E；fake SSH adapter；迁移测试。
2. 敏感值扫描（DB/日志/审计）；CSRF/签名/重放测试。
3. 50 并发 profile/status smoke；记录 p95。
4. 构建 `go test ./...`、`go vet`。

**验证：** 全部测试通过；扫描无 secret；性能在目标内。

## T19: 运行手册与交付

**文件：** `README.md`、`deploy/`、`mac/Packaging/`  
**依赖：** T18  
**步骤：**
1. 环境变量/种子管理员/备份恢复/升级回滚。
2. Mac Helper 安装/卸载/Gatekeeper 说明。
3. 验收清单执行记录。

**验证：** 按 README 从空库启动并完成 E2E1–E2E6 子集。

## 执行顺序

```text
T1 → T2 → T3 → T4 → T5 → T6 → T7 → T8 → T9 → T10 → T11 → T12
                                                   ↘ T13 → T14/T15
T10/T16 → T17
T18 → T19
```
