export class ApiError extends Error {
  code: string
  status: number

  constructor(code: string, message: string, status = 0) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.status = status
  }
}

const codeMessages: Record<string, string> = {
  unauthorized: '登录已过期，请重新登录',
  invalid_credentials: '用户名或密码错误',
  csrf_failed: '请求校验失败，请刷新页面重试',
  password_change_required: '请先修改初始密码',
  rate_limited: '操作过于频繁，请稍后再试',
  network_error: '无法连接服务，请检查网络',
  internal_error: '服务端错误，请稍后重试',
  not_found: '目标不存在',
  user_disabled: '用户已被禁用',
  network_unavailable: '网络不可用或已禁用',
  network_in_use: '网络仍有关联设备，无法删除',
  ip_allocation_failed: 'IP 分配失败',
  device_conflict: '设备已存在',
  not_bound: '尚未绑定 OIDC 身份',
}

export function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    return codeMessages[error.code] ?? error.message
  }
  if (error instanceof Error) return error.message
  return '未知错误'
}

let csrfToken = ''

export function setCSRFToken(token: string) {
  csrfToken = token
}

type Query = Record<string, string | number | undefined>

async function request<T>(
  method: string,
  path: string,
  query?: Query,
  body?: unknown,
  silentAuth = false,
): Promise<T> {
  let url = path
  if (query) {
    const params = new URLSearchParams()
    for (const [key, value] of Object.entries(query)) {
      if (value !== undefined && value !== '') params.set(key, String(value))
    }
    const raw = params.toString()
    if (raw) url += '?' + raw
  }
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (csrfToken && method !== 'GET') headers['X-CSRF-Token'] = csrfToken
  let response: Response
  try {
    response = await fetch(url, {
      method,
      headers,
      credentials: 'same-origin',
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError('network_error', 'network request failed')
  }
  if (response.status === 204) return undefined as T
  let payload: unknown = null
  try {
    payload = await response.json()
  } catch {
    payload = null
  }
  if (!response.ok) {
    const detail = (payload as { error?: { code?: string; message?: string } } | null)?.error
    const code = detail?.code ?? 'http_error'
    if (code === 'unauthorized' && !silentAuth) {
      window.dispatchEvent(new CustomEvent('binerp:unauthorized'))
    }
    if (code === 'password_change_required') {
      window.dispatchEvent(new CustomEvent('binerp:password-required'))
    }
    throw new ApiError(code, detail?.message ?? response.statusText, response.status)
  }
  return payload as T
}

export const api = {
  get: <T>(path: string, query?: Query) => request<T>('GET', path, query),
  getSilent: <T>(path: string) => request<T>('GET', path, undefined, undefined, true),
  post: <T>(path: string, body?: unknown) => request<T>('POST', path, undefined, body),
  patch: <T>(path: string, body: unknown) => request<T>('PATCH', path, undefined, body),
  del: <T>(path: string) => request<T>('DELETE', path),
}
