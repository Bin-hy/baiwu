import { createRouter, createWebHistory } from 'vue-router'
import { ensureSession, state } from './store'
import Layout from './components/Layout.vue'

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: '/login',
      name: 'login',
      component: () => import('./views/Login.vue'),
      meta: { public: true, title: '登录' },
    },
    {
      path: '/',
      component: Layout,
      children: [
        { path: '', redirect: '/dashboard' },
        { path: 'dashboard', name: 'dashboard', component: () => import('./views/Dashboard.vue'), meta: { title: '概览' } },
        { path: 'networks', name: 'networks', component: () => import('./views/Networks.vue'), meta: { title: '网络' } },
        { path: 'devices', name: 'devices', component: () => import('./views/Devices.vue'), meta: { title: '设备' } },
        { path: 'users', name: 'users', component: () => import('./views/Users.vue'), meta: { title: '用户' } },
        { path: 'audits', name: 'audits', component: () => import('./views/Audits.vue'), meta: { title: '审计' } },
        { path: 'settings', name: 'settings', component: () => import('./views/Settings.vue'), meta: { title: '设置' } },
      ],
    },
    { path: '/:pathMatch(.*)*', redirect: '/dashboard' },
  ],
})

router.beforeEach(async (to) => {
  if (to.meta.public) {
    if (await ensureSession()) return { name: state.mustChangePassword ? 'settings' : 'dashboard' }
    return true
  }
  if (!(await ensureSession())) {
    return { name: 'login', query: { next: to.fullPath } }
  }
  if (state.mustChangePassword && to.name !== 'settings') {
    return { name: 'settings', query: { force: '1' } }
  }
  return true
})

router.afterEach((to) => {
  const title = to.meta.title as string | undefined
  document.title = title ? `${title} · BinERP` : 'BinERP'
})

export default router
