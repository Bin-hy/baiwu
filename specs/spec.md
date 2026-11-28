# BinERP 企业 VPN 控制面与 macOS 客户端 Spec

> 状态：草稿 · 第 1 段（背景与目标）待批准
> 基线：`easytier-helper-poc` 已完成真实网络 POC
> 正式仓库：`/Users/binhy/Binhy-Projects/BinERP`

## 背景

当前 POC 已验证以下链路：

```text
macOS 菜单栏 App
  → yufu OIDC（Authorization Code + PKCE，loopback）
  → Go BFF 设备注册 / IPAM / 动态 credential
  → 两个真实 EasyTier 网络（shatangnet / binhynet）
  → root Helper + utun + Secure Mode
  → 管理端切换网络 / 轮换 / 撤销 / 禁用
```

但 POC 仍是验证形态：

- 服务端状态保存在 `/tmp` JSON 和内存，缺少正式持久化、迁移、审计与备份；
- 管理端是内嵌 HTML + Basic token，缺少正式管理员账户体系；
- 网络注册表是代码内置，不能在 Web 端维护；
- 设备身份是本地随机 UUID，没有 Keychain 设备密钥；
- macOS 客户端只有 ad-hoc 构建，没有正式安装/升级/Keychain 方案；
- Windows 只有平台可行性，没有实现。

本轮要把 POC 收敛为 **可内部试点** 的正式产品基础：macOS 客户端 + Web 管理端 + 正式服务端。

## 本轮范围

- **macOS 客户端**：SwiftUI 菜单栏 App + root Helper + utun；用户 OIDC 登录、一键连接/断开、Split Tunnel、网络切换/禁用感知。
- **Web 管理端**：管理员登录、网络注册表 CRUD、设备/用户/凭据/审计管理。
- **正式服务端**：Go 单二进制 + SQLite（WAL）+ 内嵌 Vue；Repository 接口预留 Postgres。
- **Windows**：只做架构预留与平台适配契约，不在本轮实现。

## 目标

- **G1 员工一键连接**：macOS 员工用公司账号登录后，只看到“连接公司网络/断开”，不接触 EasyTier 配置、网络名、密钥、节点地址。
- **G2 正式控制面**：服务端具备持久化存储、数据库迁移、审计、备份/恢复说明；进程重启后用户、设备、网络、凭据元数据不丢失。
- **G3 多网络分配**：管理员可在 Web 维护已部署的 EasyTier 网络注册表，并把设备分配到指定网络；设备切换网络后重新获取 IP 与 credential。
- **G4 每设备凭据生命周期**：credential 有效期 7 天；每次连接签发新 credential 并撤销旧 credential；管理员可轮换/撤销；服务端不保存 credential secret。
- **G5 正式管理员入口**：种子管理员使用本地密码登录 Web；可绑定 OIDC 身份用于审计/后续 SSO；普通员工只走 OIDC，不设本地密码。
- **G6 最小安全基线**：设备密钥存 Keychain 并注册到 BFF；profile 使用 Ed25519 签名；服务端不记录 secret/token/cookie；管理端有会话、CSRF、限流与审计。
- **G7 单二进制交付**：一个 Go 二进制内嵌 Vue 静态资源，SQLite 自动迁移，无外部数据库/Redis；支持 Linux amd64/arm64 部署。
- **G8 平台可扩展**：profile 契约、设备状态、credential 生命周期保持平台中立，为 Windows/Android/iOS/HarmonyOS 复用；Windows 适配层只在 plan 中设计。

## 已锁定的架构决策

| 决策点 | 选择 |
|---|---|
| 本轮平台 | macOS + Web + 服务端；Windows 预留 |
| 服务端 | Go 单二进制 + SQLite + 内嵌 Vue |
| 管理通道 | 受控 SSH/CLI 适配器（超时/重试/幂等/审计） |
| 设备准入 | 首次 OIDC 登录自动通过；管理员可禁用/撤销/切换网络 |
| 网络管理 | Web 网络注册表 CRUD（登记已部署节点，不自动部署） |
| 管理员认证 | 种子管理员本地密码为主 + OIDC 绑定 |
| 角色 | admin / user 两级 |
| 用户管理 | 普通用户 OIDC 自动建号；管理员可禁用用户/设备 |
| 凭据 | 7 天 TTL，连接时轮换，管理员可撤销 |
| macOS 交付 | root Helper + utun，ad-hoc；签名/NE 后续 |
| macOS 网络 | IP/路由 + Split Tunnel；DNS 后续 |
| 设备身份 | Keychain 设备密钥对 + BFF 注册绑定 |
| 代码落点 | 新仓库 `BinERP` |

---

## 功能需求

角色：访客（未登录）、普通用户（user，仅 OIDC）、管理员（admin，本地密码，种子账户）、系统（自动注册、签发/撤销、审计）。

- **F1 macOS OIDC 登录与设备身份**
  macOS 用户通过 yufu OIDC（Authorization Code + PKCE，loopback）登录；应用校验 state/nonce，成功后获得服务端会话。首次运行生成设备密钥对并存 Keychain；登录后向服务端注册公钥，后续 profile/状态请求携带设备签名。会话只存 Keychain；登出清除会话，但保留设备注册。OIDC 失败显示可读原因并可重试；不提供本地密码登录。

- **F2 设备自动准入与网络分配**
  首次登录自动注册为 active 设备，分配到管理端设置的默认网络（未设置时取第一个启用网络），分配该网络 IP 池中的虚拟 IP。管理员可将设备切换到其他网络、修改其 IP、禁用/启用、轮换或撤销 credential。切换网络会撤销旧 credential、分配新网络 IP；设备下次连接拿到新配置。被禁用/撤销的设备请求 profile 返回明确的 403，macOS 客户端停止隧道并展示原因；启用后可重新连接。设备展示最近在线状态（最近心跳时间内视为在线）。

- **F3 网络注册表 CRUD**
  管理员可新增、编辑、启用/禁用、删除网络。网络包含：显示名、EasyTier 网络名、入口 peer URL、管理节点 SSH 别名与 CLI 命令、credential group、虚拟 CIDR、IP 池范围、就绪探测地址。系统校验网络名唯一、URL/CIDR/IP 池合法、IP 池在 CIDR 内、不同网络 IP 池不重叠。只登记已部署的 EasyTier 节点，不自动部署；禁用网络阻止新的设备分配与 credential 签发；存在设备的网络不能直接删除，只能先迁移设备或禁用。所有变更留审计。

- **F4 凭据生命周期**
  每个设备使用独立 credential，TTL 7 天，group 取所属网络配置，禁止多设备复用。每次 macOS 连接请求 profile 时，服务端签发新 credential、记录 ID 与到期时间、撤销该设备上一张 credential；secret 只随签名 profile 下发一次，服务端不保存明文。管理员可轮换（撤销当前，下一次连接重新签发）或撤销（设备标记 revoked，阻止连接）；管理员不能查看 secret。签发失败返回清晰错误，不降级为共享 network_secret；到期后连接失效，重新连接会签发新 credential，不做后台定时轮换。

- **F5 macOS 连接与 Split Tunnel**
  菜单栏 App 提供登录、连接/断开、状态、当前网络与虚拟 IP 展示；登录成功后自动连接。root Helper 创建 utun、验证 Ed25519 签名 profile、以独立 credential 接入 Secure Mode 网络。只把该网络分配的虚拟网段与代理路由导入 utun，不接管默认路由，不改系统 DNS，实现 Split Tunnel。管理员禁用、撤销、切换网络、清空 credential 或修改 IP 后，App 在 10 秒内停止旧隧道并显示“设备已禁用/撤销”或“网络或凭证已变更，请重新连接”，不自动重连。登出时断开并清除会话；Helper 保持安装。会话与设备密钥不得写入 UserDefaults 或日志；Helper 安装/卸载需要一次管理员授权。

- **F6 Web 管理端 · 概览、设备与用户**
  管理端提供概览（网络数、设备数、在线设备、即将过期 credential）、设备列表与详情、用户列表。设备列表展示用户、设备 ID、平台、所属网络、虚拟 IP、credential 到期时间、状态、最近在线；支持切换网络、修改 IP、轮换、撤销、禁用/启用。用户列表展示 OIDC 用户与最后登录；管理员可禁用/启用用户，禁用时撤销其全部设备 credential 并阻止后续连接；本轮不改角色、不删除用户。所有写操作在服务端校验 admin 权限并反馈结果。

- **F7 管理员账户与 OIDC 绑定**
  Web 管理端使用种子管理员本地密码登录；密码只存安全哈希，支持修改密码与登出。管理员可绑定/解绑 yufu OIDC 身份，绑定信息用于审计与后续 SSO，本地密码仍是本轮主登录方式；不提供管理员 CRUD、角色变更或 TOTP。普通员工不设本地密码，只走 OIDC。登录失败、会话过期、未绑定 OIDC 的绑定操作均有明确提示；管理端会话有 CSRF 与限流保护。

- **F8 审计**
  记录管理员登录成功/失败、登出、OIDC 绑定/解绑、网络增删改启停、设备网络切换/IP 修改/轮换/撤销/禁用/启用、用户禁用/启用、系统签发/撤销 credential。记录时间、操作者、动作、目标、结果、请求标识与脱敏详情；任何 secret、OIDC token、Cookie、Authorization 头不得进入审计。管理员可按时间、操作者、动作筛选；保留期默认 90 天、可配置。

- **F9 正式服务端与持久化**
  服务端以单个 Go 二进制交付，内嵌 Vue 静态资源，使用 SQLite（WAL）保存管理员、会话、用户、设备、网络、credential 元数据与审计；启动时自动迁移，重启后业务数据保留。credential secret、network_secret、OIDC client_secret 不进入业务表或日志。提供健康检查、优雅停机、配置校验、备份/恢复说明；Repository 接口允许后续切换 Postgres。管理端与 API 通过反向代理终止 TLS。

- **F10 平台扩展预留**
  设备记录包含平台标识，Web 管理端可展示/筛选；profile 契约与 credential 生命周期保持平台中立，供后续 Windows/Android/iOS/HarmonyOS 复用。本轮不实现其他平台客户端，也不改变 macOS 行为。

- **F11 错误、空状态与加载**
  登录失败、OIDC 回调失败、无可用网络、IP 池耗尽、credential 签发失败、会话过期、设备被禁用/撤销、网络请求失败均有明确提示与重试入口。管理端列表有加载态与空状态；macOS 菜单栏在未登录、连接中、已连接、同步中、已禁用时状态可区分。

---

## 非功能需求

- **N1 身份与会话安全**
  macOS 只允许 yufu OIDC Authorization Code + PKCE；校验 state/nonce/iss/aud/exp；OIDC token 不落盘、不进日志。服务端会话使用不透明随机令牌，数据库只存哈希，默认 8 小时过期；登出、设备禁用、用户禁用会撤销对应会话。管理员本地密码使用强哈希（Argon2id），种子哈希来自环境变量，首次登录强制修改；管理端会话 Cookie 为 HttpOnly + SameSite=Lax（生产 HTTPS 下 Secure），状态变更请求必须校验 CSRF；登录、绑定 OIDC 等接口限流并使用统一错误文案。普通员工不设本地密码。管理员 OIDC 绑定必须在已登录本地会话内发起，校验 state/nonce，禁止一个 OIDC 身份绑定多个管理员；绑定/解绑写审计。

- **N2 设备身份与请求完整性**
  设备首次运行生成密钥对并存 Keychain；BFF 保存公钥并绑定设备记录。`/profile` 与 `/device/status` 请求必须带 OIDC 会话与设备签名（含时间戳/随机数）；服务端校验签名、时间窗、设备归属与重放保护。设备 ID 与 EasyTier credential 分离；撤销设备时同时阻止后续 profile 请求。设备密钥不得导出到 UserDefaults、日志或普通文件。

- **N3 凭据与秘密管理**
  credential secret 只随签名 profile 下发一次，服务端不存明文、不提供二次查看；network_secret、OIDC client_secret、SSH 私钥、profile 签名私钥不得进入数据库、仓库、审计或日志。profile 使用 Ed25519 签名，包含过期时间、设备 ID、网络、IP 与 credential；Helper 必须校验签名、过期时间和设备 ID 后才写入 root 配置。credential 签发/撤销经 SSH 适配器执行，使用专用账号与 known_hosts 校验、BatchMode、超时、幂等 credential ID 和命令参数白名单；禁止把管理员输入直接拼进 shell。

- **N4 数据完整性与持久化**
  SQLite 开启 WAL、外键与事务；迁移可重复执行且启动时自动应用；管理员、会话、用户、设备、网络、credential 元数据、审计持久化，进程重启不丢业务数据。credential secret 不落库。签发成功但数据库更新失败时必须撤销新 credential 或标记异常，避免出现“活跃但不可追踪”的凭据。网络删除受设备引用约束；IP 分配在事务内完成，防止并发重复分配。提供备份/恢复说明；Repository 接口预留 Postgres，不在本轮实现多实例/HA。

- **N5 性能与容量**
  目标规模：≤200 用户、≤500 设备、≤50 并发连接；管理端常规 API 局域网 p95 < 300ms；包含 SSH 签发的一次 profile 请求 p95 < 2s。网络 IP 池必须按 CIDR 支持足够地址，不能假定 /24；单网络容量不足时按部门拆分网络。SQLite 单实例部署；对 profile、登录、设备状态接口做限流与超时，SSH 适配器使用有界并发与超时，避免签发卡死拖垮服务。超出目标规模或需要 HA 时不作承诺；后续可替换为 Admin Agent。

- **N6 部署与运维**
  服务端以单个 Linux 二进制交付（amd64/arm64），内嵌 Vue；systemd 托管，反向代理终止 TLS；配置全部来自环境变量/环境文件，启动校验必填项并快速失败；提供健康检查与优雅停机。无外部数据库/Redis；SQLite 文件与备份文件权限 600。升级前备份数据库，迁移只向前；回滚采用旧二进制 + 数据库备份。控制面到管理节点的 SSH 出口必须可用，管理节点为已验证的 EasyTier 2.6.4；时间同步（NTP）是签发/过期判断前提。

- **N7 兼容性**
  macOS 客户端支持 macOS 14+，Apple Silicon 必须、Intel 尽力；当前仅 macOS 26 arm64 实测。管理端支持最近两个版本的 Chrome/Edge/Safari，桌面与窄屏可用，中文界面。Windows 客户端不在本轮实现；profile/设备/credential 契约必须带版本并保持平台中立，为后续 Windows/Android/iOS/HarmonyOS 复用。

- **N8 可观测性与审计**
  结构化日志包含 request id、用户/设备 id、动作、结果、耗时；不得记录 secret、OIDC token、Cookie、Authorization、设备私钥。审计覆盖 F8 所列事件，默认保留 90 天、可配置；管理端可按时间/操作者/动作筛选。健康检查区分进程存活与数据库可用；本轮不做 Prometheus/外部日志平台集成。

- **N9 隐私与最小化**
  只保存 OIDC `sub/username/email`、设备公钥/平台/最近在线、网络与 credential 元数据、审计；不采集流量内容、不记录访问目标。审计与备份按最小必要保存；用户数据导出/删除接口不在本轮，但表结构应便于后续实现。

- **N10 可维护性与测试**
  Go 侧分层、接口可替换（尤其 credential 签发适配器与 Repository）；Vue 侧 TypeScript + 统一请求层；迁移、鉴权、设备签名、签发/撤销、网络 CRUD 必须有单元或集成测试；SSH 适配器用可替换假实现做集成测试，真机场景按 checklist 验证。关键协议（profile、设备签名）有版本字段，破坏性变更需显式升级。

- **N11 失败处理与幂等**
  OIDC、SSH、数据库、网络请求失败必须返回可读错误并保留重试入口；不得静默降级为 network_secret 或共享 credential。credential 签发/撤销带幂等 ID；设备状态检查失败不自动断开现有隧道，只有服务端明确返回禁用/撤销/配置变更时才停止。管理端网络/设备操作失败不得留下半更新状态。

- **N12 macOS 分发与生命周期**
  App 为 ad-hoc 构建，Helper 以 root LaunchDaemon 安装；首次安装/卸载需要一次管理员授权，Gatekeeper 放行方式写入运行说明。Helper 与 App 做版本/协议兼容校验；不做自动更新、不做 Developer ID/公证、不做 Network Extension。卸载 Helper 必须清理控制 socket、配置与日志，不残留 root 服务。

---

## 不做的事（本轮边界）

- **不实现 Windows 客户端**：只保留平台标识、profile 契约与适配思路；不做 Windows Service/Wintun/WinUI/Tauri 实现、签名或分发包。
- **不实现 Android / iOS / HarmonyOS 客户端**：不接 JNI/NE/ohrs，不做移动端签名、商店或 MDM 分发。
- **不做 Network Extension**：macOS 只走 root Helper + utun；不做 NE entitlement、App Store 版本、Developer ID 签名/公证。
- **不做 DNS**：不做 Magic DNS、企业 Split DNS、系统 resolver 接管；本轮只保证 IP/路由可达。
- **不做 ACL / 细粒度部门权限**：只有网络级隔离；不做用户/设备/端口 ACL，不把 EasyTier ACL 当强安全边界（#2893 未修复）。
- **不做部门实体与自动分配**：网络是分配单元；不建部门表、不做“按部门自动选网/审批”。
- **不做多网络同时在线**：一台 Mac 同时只连接一个网络；切换网络需重连。
- **不做全隧道/Exit Node**：只做 Split Tunnel；不接管默认路由，不做出口节点策略。
- **不做 IPv6**：本轮 virtual IP、IP 池、profile、路由均为 IPv4。
- **不做设备审批流**：首次 OIDC 登录自动通过；不做 pending/approve/reject。
- **不做管理员 CRUD / 角色管理 / TOTP**：单一种子管理员；admin/user 两级固定；管理员可改密码、绑定 OIDC，但不能创建管理员或变更角色。
- **不做管理员 OIDC 登录**：OIDC 仅用于身份绑定/审计；管理端主登录仍是本地密码。
- **不做用户自助 Web 门户**：Web 只面向管理员；员工使用 macOS 客户端，不提供浏览器自助领取凭据。
- **不做凭据 secret 存储/二次查看**：不保存明文、不提供“查看 secret”；管理员只能看 ID/到期/状态。
- **不做后台定时轮换**：只在连接时签发/撤销；不做定时任务、到期前主动推送。
- **不做凭据自服务**：员工不能在客户端选择网络、修改 IP、申请/轮换 credential；这些由管理员操作。
- **不做网络节点部署/健康检查**：只登记已部署的 EasyTier 节点；不自动部署、不做 SSH 连通性测试、延迟/在线健康面板。
- **不做 SSH 密钥管理 UI**：控制面使用预置的 SSH 账号/known_hosts；Web 不提供密钥上传、轮换或查看。
- **不做网络 CRUD 之外的入口管理**：不做 relay/gateway 子网代理配置 UI；这些由 EasyTier 节点自身维护。
- **不做 HA / 多实例 / Postgres / Redis**：单实例 SQLite；Repository 只留接口，不实现 Postgres、集群、只读副本。
- **不做多租户 / 配额 / 计费**：单公司、单控制面；不做组织/租户隔离或资源配额。
- **不做通知 / 集成**：不发邮件、短信、Webhook，不对接 SIEM、Prometheus、日志平台。
- **不做自动更新 / 自动备份调度**：只提供备份/恢复说明与手动升级/回滚流程。
- **不做数据导出/删除接口**：本轮只保留最小数据；导出/删除用户数据留到后续合规需求。
- **不做 Secure Enclave / App Attest**：设备身份为 Keychain 软件密钥，不做硬件证明。
- **不做公共 API / OpenAPI / API Token**：管理端仅浏览器会话；不对外提供第三方管理 API。
- **不做 profile 签名密钥轮换**：签名私钥为部署期配置；轮换需要升级配置/客户端信任，留到后续。
- **不做审计导出/长期归档**：只做 Web 查询与 90 天保留；不做归档、导出、外部存储。

---

## 验收标准

### 功能验收

- **AC1（F1）** 全新 Mac 打开 App，点击登录可完成 yufu OIDC；服务端出现该设备的公钥记录；会话与设备密钥在 Keychain；OIDC 失败时 App 显示可读错误并可重试；不存在本地密码登录入口。
- **AC2（F2）** 首次 OIDC 登录后设备自动变为 active，获得默认网络的 IP；管理员在 Web 切换网络后，设备网络/IP 更新，旧 credential 被撤销；App 在 10 秒内停止旧隧道并提示重新连接；禁用/撤销设备后 `/profile` 返回明确 403，App 显示原因；重新启用后可再次连接。
- **AC3（F3）** 管理员可新增/编辑/启停/删除网络；非法网络名、URL、CIDR、IP 池或跨网络 IP 池重叠被拒绝；存在设备的网络不能直接删除；禁用网络后不能为该网络新分配设备或签发 credential；所有变更可在审计中查到。
- **AC4（F4）** 每次连接签发新 credential 并撤销该设备上一张；credential 元数据显示 7 天到期；服务端数据库/审计/日志中查不到 credential secret；管理员只能看到 ID/到期/状态，可轮换/撤销；签发失败返回明确错误且不使用 network_secret 兜底。
- **AC5（F5）** Mac 可连接/断开，utun 出现分配 IP；路由只包含该网络 CIDR/代理路由，默认路由与系统 DNS 不变；管理员禁用、撤销、切换网络、清空 credential 或改 IP 后，App 停止隧道并显示对应提示，不自动重连；登出后断开且会话清除；Helper 安装/卸载可重复执行并清理。
- **AC6（F6）** Web 概览显示网络/设备/在线/即将过期数量；设备列表可切换网络、改 IP、轮换、撤销、禁用/启用；用户列表可禁用/启用用户，禁用后该用户全部设备无法连接；本轮不存在角色变更入口。
- **AC7（F7）** 种子管理员可用本地密码登录，首次登录强制改密；可绑定/解绑 yufu OIDC；错误密码、未登录、会话过期、CSRF 缺失均被拒绝；普通用户没有本地密码入口。
- **AC8（F8）** 登录、网络 CRUD、设备/用户/credential 操作均产生审计记录；可按时间/操作者/动作筛选；审计中不出现 secret、token、Cookie、Authorization；保留期默认 90 天可配置。
- **AC9（F9）** 单个二进制启动后管理端与 API 可用；自动迁移在空库和已有库上成功；重启进程后管理员/用户/设备/网络/credential 元数据/审计仍在；健康检查可区分进程与数据库；备份/恢复流程可执行。
- **AC10（F10）** 设备记录包含平台标识并在 Web 可见；macOS 上报 `macos`；不存在 Windows 客户端或 Windows 专属行为；profile/设备协议带版本号。
- **AC11（F11）** 登录失败、OIDC 回调失败、无可用网络、IP 池耗尽、签发失败、会话过期、设备禁用/撤销、网络请求失败均有明确提示与重试；Web 列表有加载/空状态；Mac 菜单栏可区分未登录、连接中、已连接、同步中、已禁用。

### 集成与安全验收

- **AC12** 篡改 profile、过期 profile、错误设备 ID 的 profile 被 Helper 拒绝；无效设备签名、过期时间戳、重放请求被 BFF 拒绝。
- **AC13** 未登录/非管理员访问管理 API 返回 401/403；普通用户不能操作他人设备；管理端状态变更缺少 CSRF 被拒绝；登录与签发接口触发限流后返回可读错误。
- **AC14** SSH 适配器超时/失败时 profile 返回明确错误，不落库半成品 credential；签发成功但数据库更新失败时新 credential 被撤销或标记异常；credential 签发/撤销重复调用具备幂等性。
- **AC15** 对数据库、审计、应用日志、Helper 日志做敏感值扫描，未发现 credential secret、network_secret、OIDC token、Cookie、SSH 私钥、profile 私钥。
- **AC16** 在 50 并发连接/状态请求下，管理 API p95 < 300ms、含签发的 profile p95 < 2s；超出时返回限流/超时错误而不是拖垮服务。

### 端到端场景

- **E2E1 新员工首次使用**：安装 Helper → OIDC 登录 → 自动注册/默认网络/IP → 连接 → 访问该网络测试资源 → 管理员切换网络 → App 停止并提示 → 重新连接 → 访问新网络测试资源。
- **E2E2 禁用/启用**：管理员禁用设备 → App 10 秒内停止并提示 → 重连被 403 → 管理员启用 → 重连成功。
- **E2E3 轮换/撤销**：管理员轮换 credential → App 停止 → 重连拿到新 credential；管理员撤销 → 连接断开且不能重连，直到启用。
- **E2E4 网络注册表**：管理员新建一个已部署网络 → 设备切换过去 → 连接/访问成功 → 有设备时删除被拒绝 → 迁走设备后可删除。
- **E2E5 控制面重启**：控制面重启后管理员/设备/网络/审计数据仍在；Mac 重新登录/连接成功；旧凭据状态与实际一致。
- **E2E6 用户禁用**：管理员禁用某用户 → 其所有设备无法连接；启用后设备可重新连接。

---

请确认完整 spec。确认后我进入阶段二，开始写 `plan.md`（架构、数据结构、接口、模块交互）。
