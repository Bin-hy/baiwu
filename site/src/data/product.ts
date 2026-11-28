export interface Feature {
  title: string;
  summary: string;
  detail: string;
  icon: string;
}

export const pillars = [
  {
    kicker: '统一入口',
    title: '一张网，一个工作台',
    summary: '员工从 macOS 客户端完成登录、接入和状态查看，不必理解 EasyTier 网络细节。',
  },
  {
    kicker: '可信设备',
    title: '每台设备有自己的身份',
    summary: '设备密钥留在 Keychain，profile 由后端签名，Helper 校验后再建立隧道。',
  },
  {
    kicker: '可控网络',
    title: '管理端掌握准入与生命周期',
    summary: '网络、设备、凭据和审计集中管理，禁用或撤销会反映到下一次状态轮询。',
  },
] as const;

export const features: Feature[] = [
  {
    title: 'OIDC 单点登录',
    summary: '使用公司身份登录，不新增一套员工密码。',
    detail: '系统应用内授权面板完成 OIDC，回调后自动注册设备并进入工作台。',
    icon: 'key',
  },
  {
    title: '设备级 P-256 密钥',
    summary: '私钥只存在本机 Keychain。',
    detail: '设备 ID 由公钥派生，请求使用 ECDSA 签名，服务端不保存设备私钥。',
    icon: 'device',
  },
  {
    title: '短期 credential',
    summary: '每次连接签发、到期轮换。',
    detail: 'credential 只通过 Helper 子进程环境传入，不写入 TOML、日志或磁盘。',
    icon: 'refresh',
  },
  {
    title: 'EasyTier 网络',
    summary: '复用成熟的 P2P 与企业组网能力。',
    detail: '支持 EasyTier 2.7 central credential API，百务负责身份、设备与 profile 编排。',
    icon: 'network',
  },
  {
    title: 'Split Tunnel',
    summary: '只接管公司网络需要的路由。',
    detail: '不接管默认路由，不修改系统 DNS，减少对员工本地网络的影响。',
    icon: 'route',
  },
  {
    title: 'Profile 签名与 pin',
    summary: '后端密钥变化必须显式确认。',
    detail: 'Helper 首次 pin 后端公钥；后续 profile 不匹配时拒绝连接，不静默替换。',
    icon: 'shield',
  },
  {
    title: '管理端与审计',
    summary: '设备准入、网络和凭据集中可见。',
    detail: '管理员可以查看设备状态、轮换或撤销凭据，并通过审计记录追踪关键操作。',
    icon: 'chart',
  },
  {
    title: '自动更新',
    summary: '从公开 Release 获取新版本。',
    detail: 'App 定时检查更新，下载 pkg 后交给 macOS Installer，保留管理员确认。',
    icon: 'download',
  },
];

export const architectureLayers = [
  {
    index: '01',
    title: 'macOS 客户端',
    detail: '原生主窗口、菜单栏、OIDC、设备密钥和更新检查。',
    tag: 'SwiftUI · Keychain',
  },
  {
    index: '02',
    title: '百务控制面',
    detail: '身份、设备注册、profile 签发、网络准入和管理端。',
    tag: 'Go · SQLite',
  },
  {
    index: '03',
    title: 'EasyTier central',
    detail: '网络、临时 credential 与 gateway；百务通过 central API 编排。',
    tag: 'EasyTier 2.7',
  },
  {
    index: '04',
    title: '网络代理节点',
    detail: '接入目标网络，把客户端带进被授权的企业网段。',
    tag: 'credential · proxy',
  },
] as const;

export const solutions = [
  {
    title: '研发与运维',
    summary: '给需要访问内网服务的工程团队一个统一入口。',
    detail: '按设备注册、短期凭据和审计减少共享网络密码的使用。',
    icon: 'code',
    planned: false,
  },
  {
    title: '多团队协作',
    summary: '把不同项目的网络接入收回到统一管理端。',
    detail: '网络、IP 池、设备状态和凭据生命周期集中登记。',
    icon: 'team',
    planned: false,
  },
  {
    title: '远程办公',
    summary: '员工使用自己的 Mac 登录公司身份后接入。',
    detail: '不要求员工理解 peer、secret 或 EasyTier 配置。',
    icon: 'home',
    planned: false,
  },
  {
    title: 'ERP 扩展',
    summary: '从统一网络入口走向统一业务工作台。',
    detail: '百务定位为企业网络与业务工作台，ERP 能力属于后续路线，不是当前已交付模块。',
    icon: 'layers',
    planned: true,
  },
];

export const roadmap = [
  {
    label: '现在',
    title: '统一网络接入',
    detail: 'OIDC、设备信任、profile、EasyTier 网络与自动更新。',
    status: '已实现',
  },
  {
    label: '下一步',
    title: '组织与角色',
    detail: '更细的团队边界、网络授权和运营视图。',
    status: '规划中',
  },
  {
    label: '未来',
    title: 'ERP 业务工作台',
    detail: '在同一身份与网络底座上扩展企业业务模块。',
    status: '方向',
  },
];

export const securityPrinciples = [
  {
    title: '不共享网络密码',
    detail: '不把共享 network_secret 下发给员工；使用设备 credential 与短期凭据。',
  },
  {
    title: '不把私钥交给服务端',
    detail: '设备私钥留在 Keychain；后端只保存公钥和签名能力。',
  },
  {
    title: '信任变化必须可见',
    detail: '后端 profile 公钥按 origin pin；变化时要求用户显式“信任并重连”。',
  },
  {
    title: '最小化本地副作用',
    detail: 'Split Tunnel、不接管默认路由、不修改系统 DNS。',
  },
];

export const faqs = [
  {
    question: '百务现在已经是完整 ERP 吗？',
    answer:
      '还不是。当前交付的是企业网络与业务工作台底座：身份、设备、网络接入和管理端。ERP 是后续方向。',
  },
  {
    question: '员工需要配置 EasyTier 吗？',
    answer:
      '不需要。员工安装 macOS 客户端，使用公司 OIDC 登录后自动注册设备并连接；网络参数由控制面下发。',
  },
  {
    question: '为什么不直接发共享 network_secret？',
    answer:
      '共享 secret 无法按设备撤销，也不利于审计。百务按设备签发短期 credential，并把轮换、禁用和撤销纳入控制面。',
  },
  {
    question: '支持 Apple Silicon 和 Intel 吗？',
    answer:
      '支持。macOS 安装包、App、Helper 和 EasyTier core 都以 universal 形式构建，最低要求 macOS 13。',
  },
];
