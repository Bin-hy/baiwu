const actionLabels: Record<string, string> = {
  'admin.login': '管理员登录',
  'admin.logout': '管理员登出',
  'admin.password_change': '修改密码',
  'admin.oidc.bind': '绑定 OIDC',
  'admin.oidc.unbind': '解绑 OIDC',
  'device.register': '注册设备',
  'device.switch_network': '切换网络',
  'device.update_ip': '修改 IP',
  'device.rotate_credential': '轮换凭据',
  'device.revoke': '撤销设备',
  'device.toggle': '设备启停',
  'network.create': '新建网络',
  'network.update': '更新网络',
  'network.delete': '删除网络',
  'user.toggle': '用户启停',
  'credential.issue': '签发凭据',
  'credential.revoke': '撤销凭据',
}

const statusLabels: Record<string, string> = {
  active: '启用',
  disabled: '禁用',
  revoked: '已撤销',
  failed: '失败',
  success: '成功',
  online: '在线',
}

export function actionLabel(action: string): string {
  return actionLabels[action] ?? action
}

export function statusLabel(status: string): string {
  return statusLabels[status] ?? status
}

export function formatTime(epoch?: number | null): string {
  if (!epoch) return '—'
  return new Date(epoch * 1000).toLocaleString('zh-CN', { hour12: false })
}

export function formatDate(epoch?: number | null): string {
  if (!epoch) return '—'
  return new Date(epoch * 1000).toLocaleDateString('zh-CN')
}

export function relativeTime(epoch?: number | null): string {
  if (!epoch) return '从未'
  const diff = Math.floor(Date.now() / 1000) - epoch
  if (diff < 60) return '刚刚'
  if (diff < 3600) return `${Math.floor(diff / 60)} 分钟前`
  if (diff < 86400) return `${Math.floor(diff / 3600)} 小时前`
  if (diff < 86400 * 30) return `${Math.floor(diff / 86400)} 天前`
  return formatDate(epoch)
}

export function shortID(id?: string | null, size = 8): string {
  if (!id) return '—'
  return id.length > size ? id.slice(0, size) : id
}

export function jsonPretty(raw: string): string {
  try {
    return JSON.stringify(JSON.parse(raw || '{}'), null, 2)
  } catch {
    return raw
  }
}
