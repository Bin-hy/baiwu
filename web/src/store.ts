import { reactive } from 'vue'
import { api, setCSRFToken } from './api'
import type { Admin } from './types'

type ToastKind = 'success' | 'error' | 'info'

export const state = reactive({
  admin: null as Admin | null,
  csrfToken: '',
  initialized: false,
  mustChangePassword: false,
  toast: null as { message: string; kind: ToastKind } | null,
})

let toastTimer: number | undefined
let sessionPromise: Promise<boolean> | null = null

export function notify(message: string, kind: ToastKind = 'info') {
  state.toast = { message, kind }
  window.clearTimeout(toastTimer)
  toastTimer = window.setTimeout(() => {
    state.toast = null
  }, kind === 'error' ? 5000 : 3000)
}

function applySession(admin: Admin, csrf: string) {
  state.admin = admin
  state.csrfToken = csrf
  state.mustChangePassword = admin.must_change_password
  state.initialized = true
  setCSRFToken(csrf)
}

export function clearSession() {
  state.admin = null
  state.csrfToken = ''
  state.mustChangePassword = false
  state.initialized = true
  setCSRFToken('')
}

export async function ensureSession(): Promise<boolean> {
  if (state.admin) return true
  if (sessionPromise) return sessionPromise
  sessionPromise = (async () => {
    try {
      const data = await api.getSilent<{ admin: Admin; csrf_token: string }>('/admin/api/me')
      applySession(data.admin, data.csrf_token)
      return true
    } catch {
      clearSession()
      return false
    } finally {
      sessionPromise = null
    }
  })()
  return sessionPromise
}

export async function login(username: string, password: string) {
  const data = await api.post<{ admin: Admin; csrf_token: string; must_change_password: boolean }>(
    '/admin/api/login',
    { username, password },
  )
  applySession(data.admin, data.csrf_token)
  state.mustChangePassword = data.must_change_password
}

export async function logout() {
  try {
    await api.post('/admin/api/logout')
  } finally {
    clearSession()
  }
}

export async function changePassword(currentPassword: string, newPassword: string) {
  await api.post('/admin/api/password', {
    current_password: currentPassword,
    new_password: newPassword,
  })
  clearSession()
}
