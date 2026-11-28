import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import { clearSession, notify, state } from './store'
import './style.css'

window.addEventListener('binerp:unauthorized', () => {
  if (router.currentRoute.value.name === 'login') return
  const hadSession = !!state.admin
  clearSession()
  if (hadSession) notify('登录已过期，请重新登录', 'error')
  void router.replace({ name: 'login' })
})

window.addEventListener('binerp:password-required', () => {
  state.mustChangePassword = true
  void router.replace({ name: 'settings', query: { force: '1' } })
})

createApp(App).use(router).mount('#app')
