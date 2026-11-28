# BinERP Checklist

> 每项通过运行/观察验证，不逐行读代码。

## 构建与静态检查
- [ ] `cd server && go build ./...` 通过
- [ ] `cd server && go test ./...` 通过
- [ ] `cd server && go vet ./...` 通过
- [ ] `cd web && npm run build` 通过，产物进入 `server/webdist`
- [ ] `mac/App` 可构建并启动；Helper 可安装/卸载
- [ ] 敏感值扫描：仓库、DB、日志、审计、构建产物无 credential secret / network_secret / OIDC secret / token / Cookie / SSH key / profile key

## 服务端持久化
- [ ] 单二进制启动，SQLite WAL 与外键生效
- [ ] 空库自动迁移；重复启动迁移幂等
- [ ] 重启进程后 admins/users/devices/networks/credentials/audits 保留
- [ ] 备份/恢复说明可执行；恢复后数据一致
- [ ] DB 查不到 credential secret/network_secret/OIDC secret/私钥

## 管理员认证
- [ ] 种子管理员可用本地密码登录，首次登录强制改密
- [ ] 错误密码/未知用户返回统一错误并被限流
- [ ] 会话 Cookie HttpOnly/SameSite；生产 HTTPS 下 Secure
- [ ] 无 CSRF 的写请求被拒
- [ ] 登出/改密后旧会话失效
- [ ] 管理员可绑定/解绑 OIDC；state/nonce 校验；重复绑定被拒
- [ ] 非管理员访问 Admin API 返回 401/403；普通用户无本地密码入口

## 网络注册表
- [ ] 创建/编辑/启停/删除网络；非法 URL/CIDR/IP 池被拒
- [ ] 跨网络 IP 池重叠被拒；IP 池不在 CIDR 内被拒
- [ ] 有设备的网络删除被拒；禁用网络不能新分配/签发
- [ ] 网络 CRUD 审计可查

## 设备与 IPAM
- [ ] 首次 OIDC 登录自动注册 active 设备并分配默认网络 IP
- [ ] 同一设备重复注册不产生重复设备/重复 IP
- [ ] 并发分配不产生重复 IP
- [ ] 管理员切换网络：旧 credential 撤销、新网络 IP 分配、旧 IP 释放
- [ ] 管理员改 IP 受池/CIDR/占用约束
- [ ] 禁用/撤销设备后 `/api/profile` 明确 403；启用后可重连
- [ ] 设备 last_seen 更新，Web 在线状态符合阈值

## 凭据生命周期
- [ ] `/api/profile` 签发 7 天 credential，group 正确，reusable=false
- [ ] 每次连接签发新 credential 并撤销旧 credential
- [ ] 服务端无 credential secret；管理员不能查看 secret
- [ ] 轮换后 App 重连拿新 credential；撤销后连接断开且不能重连
- [ ] SSH 超时/失败返回明确错误，不降级 network_secret
- [ ] 签发成功/DB 失败时新 credential 被撤销或标记异常
- [ ] 重复签发/撤销幂等

## 设备签名
- [ ] 注册设备公钥；后续 profile/status 必须签名
- [ ] 坏签名、过期 timestamp、重放 nonce、设备不属于用户均被拒
- [ ] 设备密钥/会话不在 UserDefaults/日志

## macOS 客户端
- [ ] OIDC 登录成功；失败提示可读并可重试
- [ ] Keychain 存设备密钥与会话；登出清会话
- [ ] Helper 安装一次后连接不需再提权
- [ ] utun 分配网络 IP；只导入网络 CIDR/代理路由，默认路由不变
- [ ] 不修改系统 DNS；无 Magic DNS/Split DNS 行为
- [ ] 管理员禁用/撤销/切换网络/清空 credential/改 IP 后 10s 内停隧道并提示，不自动重连
- [ ] 登出断开；卸载 Helper 清理 socket/config/log
- [ ] 睡眠唤醒/网络切换后能重连；凭据失效时提示

## Web 管理端
- [ ] 登录/登出/改密/OIDC 绑定可用
- [ ] 概览计数与列表一致
- [ ] 网络 CRUD/设备切换/IP/轮换/撤销/禁用可用
- [ ] 用户列表与禁用/启用可用；禁用用户后其设备均不能连接
- [ ] 审计筛选/分页可用
- [ ] 加载/空/错误状态完整；窄屏可用

## 集成与安全
- [ ] profile 篡改/过期/错误设备 ID 被 Helper 拒绝
- [ ] 未登录/跨用户访问返回 401/403/404；不泄露资源存在性
- [ ] 审计覆盖 F8 事件，90 天保留可配置
- [ ] 日志脱敏扫描通过
- [ ] SSH known_hosts/BatchMode/超时/命令白名单生效
- [ ] 50 并发 profile/status 不拖垮服务；p95 记录在目标内

## 端到端
- [ ] E2E1：新 Mac 安装→OIDC→自动注册/默认网络→连接→访问测试资源→管理员切网→App 停止→重连新网→访问成功
- [ ] E2E2：禁用→App 10s 停止→403→启用→重连成功
- [ ] E2E3：轮换→App 停止→重连新 credential；撤销→断开且不能连
- [ ] E2E4：新建网络→设备切换→连接成功→有设备删除被拒→迁走后删除成功
- [ ] E2E5：控制面重启→数据仍在→Mac 重登/重连成功
- [ ] E2E6：禁用用户→全部设备不能连接；启用后恢复

## 边界确认
- [ ] 无 Windows/Android/iOS/HarmonyOS 客户端代码
- [ ] 无 macOS NE / DNS / ACL / IPv6 / 全隧道 / 多网络同时在线
- [ ] 无 Admin CRUD/角色变更/TOTP/管理员 OIDC 登录
- [ ] 无 credential secret 存储/二次查看/后台定时轮换/员工自助凭据
- [ ] 无自动部署节点/健康检查/SSH 密钥管理 UI
- [ ] 无 HA/Postgres/Redis/多租户/通知/自动更新/公共 API/审计归档
