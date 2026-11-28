# BinERP Plan

## 1. 架构概览

单进程控制面：macOS App 通过 HTTPS/JSON 调用 Go 服务；Go 服务内嵌 Vue 管理端、SQLite、OIDC、设备签名、网络/设备/credential 领域服务和 SSH 管理适配器。macOS App 不直连 EasyTier 节点。

```text
macOS SwiftUI + Helper ──HTTPS/JSON──┐
                                     ▼
                          Go HTTP Server (single binary)
                          ├─ Admin Web API + embedded Vue
                          ├─ OIDC / sessions / device signatures
                          ├─ Network / Device / Credential services
                          ├─ SQLite repositories
                          └─ EasyTier Admin Adapter (SSH/CLI)
                                     │
                                     ▼
                          EasyTier 2.6.4 admin nodes
```

## 2. 组件

| 组件 | 职责 |
|---|---|
| Config | 环境变量、OIDC、DB、SSH、signer key、seed admin、默认网络 |
| Store | SQLite 连接、迁移、事务、Repository |
| Auth | 管理员密码/会话/CSRF；Mac OIDC；设备签名 |
| Networks | 网络 CRUD、CIDR/IP 池校验、IPAM |
| Devices | 注册、网络/IP、状态、用户归属、last_seen |
| Credentials | 签发/撤销、TTL、旧凭据清理、元数据 |
| EasyTier Admin | SSH/CLI 适配器、超时、幂等、错误映射 |
| Profile | Ed25519 签名、过期、设备绑定 |
| Audit | 审计写入、查询、脱敏 |
| HTTP | Mac API、Admin API、静态资源、中间件、健康检查 |
| Web | Vue 3 + TypeScript 管理端 |
| macOS | SwiftUI 菜单栏 + root Helper + utun |

## 3. 数据模型

### Admin
ID、Username、PasswordHash(Argon2id PHC)、OIDCSub(*string)、MustChangePassword、Status、CreatedAt、LastLoginAt。

### AdminSession
ID、AdminID、TokenHash(SHA-256)、CSRFToken、ExpiresAt、CreatedAt、RevokedAt。

### User / UserSession
User：ID、OIDCSub、Username、Email、Status、CreatedAt、LastLoginAt。  
UserSession：ID、UserID、DeviceID、TokenHash、ExpiresAt、CreatedAt、RevokedAt。

### Network
ID、DisplayName、NetworkName(unique)、PeerURLs(JSON)、AdminSSH、AdminCLI、GroupName、CIDR、PoolStart、PoolEnd、ReadyAddr、Enabled、CreatedAt、UpdatedAt。

### Device
ID(UUID)、UserID、PublicKey(base64)、Platform、Name、Status(active/disabled/revoked)、NetworkID、IPv4、CredentialID、CredentialExpiresAt、LastSeenAt、CreatedAt、UpdatedAt。

### Credential
ID、NetworkID、DeviceID、Status(issuing/active/revoked/expired/failed)、ExpiresAt、CreatedAt、RevokedAt。不存 secret。

### Audit
ID、CreatedAt、ActorType(admin/user/system)、ActorID、Action、TargetType、TargetID、NetworkID、Result、DetailJSON、RequestID。

### Setting
Key、Value。默认网络、审计保留天数等。

## 4. 核心接口

### Repository
按领域拆分为 `AdminRepo`、`UserRepo`、`DeviceRepo`、`NetworkRepo`、`CredentialRepo`、`AuditRepo`，统一在 `store.Repositories` 聚合。所有写操作接受 `context.Context` 与 `*sql.Tx` 变体，用于跨表事务。

### EasyTierAdmin
```go
type EasyTierAdmin interface {
    IssueCredential(ctx context.Context, n Network, req IssueRequest) (IssuedCredential, error)
    RevokeCredential(ctx context.Context, n Network, credentialID string) error
}
```
IssueRequest：DeviceID、CredentialID、Group、TTL。IssuedCredential：ID、Secret、ExpiresAt。

### ProfileSigner
```go
type ProfileSigner interface {
    Sign(raw []byte) ([]byte, error)
    PublicKey() ed25519.PublicKey
}
```

### Auth
管理员本地密码校验、admin session 创建/校验/撤销；Mac OIDC pending flow（state/nonce/verifier）与 token 交换；设备签名校验（method/path/body hash/timestamp/nonce）。

## 5. HTTP 路由

### macOS API
| 方法 | 路径 | 说明 |
|---|---|---|
| GET | /api/auth/start | 生成 OIDC state/nonce/PKCE，返回 authorize_url |
| POST | /api/auth/callback | 交换 code、校验 ID token、创建 user session |
| POST | /api/devices/register | 用 session 注册设备公钥/平台/名称 |
| GET | /api/profile | 校验 session+设备签名，签发 credential，返回签名 profile |
| GET | /api/device/status | 校验 session+设备签名，返回设备状态/网络/IP/credential 元数据 |
| POST | /api/logout | 撤销当前 user session |

### Admin API（Cookie + CSRF）
| 方法 | 路径 | 说明 |
|---|---|---|
| POST | /admin/api/login | 本地管理员登录 |
| POST | /admin/api/logout | 登出 |
| GET | /admin/api/me | 当前管理员/绑定状态 |
| POST | /admin/api/password | 修改密码 |
| GET | /admin/api/oidc/start | 生成管理员 OIDC 绑定 URL |
| GET | /admin/api/oidc/callback | 完成绑定 |
| POST | /admin/api/oidc/unbind | 解绑 |
| GET/POST | /admin/api/networks | 列表/创建网络 |
| GET/PATCH/DELETE | /admin/api/networks/{id} | 详情/更新/删除 |
| GET | /admin/api/devices | 设备列表/筛选 |
| PATCH | /admin/api/devices/{id} | 切换网络/改 IP |
| POST | /admin/api/devices/{id}/rotate | 轮换 credential |
| POST | /admin/api/devices/{id}/revoke | 撤销 credential |
| POST | /admin/api/devices/{id}/toggle | 禁用/启用 |
| GET | /admin/api/users | 用户列表 |
| POST | /admin/api/users/{id}/toggle | 禁用/启用用户 |
| GET | /admin/api/audits | 审计筛选/分页 |
| GET | /admin/api/overview | 概览计数 |
| GET | /healthz | 存活/DB 健康 |

静态文件：`/admin` 与 `/admin/*` 返回内嵌 Vue；未登录 API 返回 401。

## 6. 模块交互

### 6.1 Mac 首次登录与连接
```text
App 生成 Keychain 设备密钥
→ GET /api/auth/start（BFF 保存 pending flow）
→ 浏览器 IdP → loopback callback
→ POST /api/auth/callback（BFF 换 token、验 ID token、建 user/session）
→ POST /api/devices/register（公钥、平台、名称；自动 active/默认网络/IP）
→ GET /api/profile（session + 设备签名）
→ BFF 事务分配 IP、创建 credential 记录（issuing）
→ SSH 签发 credential（7d，reusable=false）
→ 更新 credential active；撤销旧 credential
→ 生成 profile（network/peer/IP/credential/expiry）并 Ed25519 签名
→ App 存会话/设备密钥到 Keychain，Helper 验签并 ET_CREDENTIAL 入网
```

### 6.2 管理员切换网络
```text
Web → PATCH /admin/api/devices/{id}
→ 事务更新 device.network_id，清空旧 IP/credential，分配新网络 IP
→ 外部撤销旧网络 credential（失败记审计/告警）
→ 审计
→ App /api/device/status 发现 network/IP 变化或 credential 为空
→ App 停止 Helper，提示“网络或凭证已变更，请重新连接”
→ 用户再次连接 → /api/profile 签发新 credential
```

### 6.3 禁用/撤销/轮换
- 禁用设备：状态 disabled，撤销 credential，App 状态检查后停止隧道；`/api/profile` 返回 403。
- 撤销：状态 revoked，撤销 credential；启用后回到 active，下次连接重新签发。
- 轮换：撤销当前 credential，清空元数据；下次连接签发新 credential。
- 禁用用户：事务禁用用户 + 撤销全部 user session，逐设备撤销 credential；App 下次 profile 403。

### 6.4 审计
所有领域服务在事务成功后写 audit；外部 SSH 失败单独记 result=failed。审计 detail 只放 id/动作/错误码，不放 secret/token。

## 7. 文件组织

```text
BinERP/
├── specs/                    spec/plan/task/checklist
├── server/
│   ├── cmd/bin-erp/main.go
│   ├── internal/config/config.go
│   ├── internal/store/
│   │   ├── db.go
│   │   ├── migrate.go
│   │   ├── models.go
│   │   ├── admin_repo.go
│   │   ├── user_repo.go
│   │   ├── device_repo.go
│   │   ├── network_repo.go
│   │   ├── credential_repo.go
│   │   ├── audit_repo.go
│   │   └── migrations/*.sql
│   ├── internal/auth/
│   │   ├── password.go
│   │   ├── admin_session.go
│   │   ├── oidc.go
│   │   ├── mac_session.go
│   │   └── device_signature.go
│   ├── internal/network/
│   │   ├── service.go
│   │   └── ipam.go
│   ├── internal/easytier/
│   │   ├── adapter.go
│   │   └── ssh.go
│   ├── internal/profile/
│   │   ├── signer.go
│   │   └── types.go
│   ├── internal/httpapi/
│   │   ├── router.go
│   │   ├── middleware.go
│   │   ├── admin_auth.go
│   │   ├── admin_networks.go
│   │   ├── admin_devices.go
│   │   ├── admin_users.go
│   │   ├── admin_audits.go
│   │   ├── mac_auth.go
│   │   ├── mac_profile.go
│   │   └── embed.go
│   ├── internal/audit/service.go
│   ├── go.mod
│   └── go.sum
├── web/                      Vue 3 + TS + Vite
├── mac/                      SwiftUI App + Helper（后续任务）
└── README.md
```

## 8. 技术决策

| 决策点 | 选择 | 理由 |
|---|---|---|
| HTTP | Go 标准库 ServeMux + 小型中间件 | 依赖少，Go 1.22 路由足够 |
| DB | modernc SQLite + database/sql + 手写迁移 | 纯 Go、单二进制、可控 |
| 密码 | Argon2id | spec 要求 |
| OIDC | coreos/go-oidc + oauth2 | POC 已验证 |
| Device signature | ECDSA P-256（Keychain） | macOS 原生支持 |
| Profile | Ed25519 | POC 已验证 |
| Admin Web | Vue 3 + TS + Vite | 单页管理端，嵌入二进制 |
| Credential adapter | SSH/CLI | 本轮已确认，接口可替换 |
| Sessions | DB opaque tokens + SHA-256 | 重启保留、可撤销 |
| Rate limit | 进程内 token bucket | 无 Redis；单实例足够 |
| Migrations | 内嵌 SQL + schema_migrations | 简单、可测试 |
| Audit | 同库表 + 90 天清理 | 查询简单；无外部归档 |

## 9. 安全与运维约束

- 所有写 API 服务端鉴权；admin 与 user 权限分离；ID 不存在返回 404。
- CSRF 仅用于 Cookie 管理端；Mac API 用 Bearer + 设备签名，不使用 Cookie。
- 设备签名覆盖 method、path、body SHA-256、timestamp、nonce；5 分钟窗口；nonce 防重放。
- SSH 命令使用固定模板和校验后的 ID/group；不拼接用户输入；`known_hosts` 必须校验。
- profile signer key、OIDC secret、SSH key 均来自环境/600 文件；不入库、不日志。
- 部署为单实例；备份 SQLite 与配置；升级前备份；无 HA。

## 10. Windows 预留

设备表 `platform` 与 profile 协议版本化；Windows 客户端未来复用 `/api/auth/*`、`/api/devices/register`、`/api/profile`、`/api/device/status` 与同一 credential 生命周期；只需实现 Windows Service + Wintun + WinUI/Tauri 壳，不改变服务端领域模型。本轮不写 Windows 代码。


