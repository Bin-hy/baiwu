<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import {
  LayoutDashboard,
  LogOut,
  Menu,
  Monitor,
  Network,
  ScrollText,
  Settings,
  ShieldCheck,
  Users,
  X,
} from 'lucide-vue-next'
import { logout, notify, state } from '../store'
import { errorMessage } from '../api'

const route = useRoute()
const router = useRouter()
const mobileOpen = ref(false)

const navigation = [
  { name: 'dashboard', label: '概览', icon: LayoutDashboard },
  { name: 'networks', label: '网络', icon: Network },
  { name: 'devices', label: '设备', icon: Monitor },
  { name: 'users', label: '用户', icon: Users },
  { name: 'audits', label: '审计', icon: ScrollText },
  { name: 'settings', label: '设置', icon: Settings },
]

const title = computed(() => (route.meta.title as string | undefined) ?? '')
const username = computed(() => state.admin?.username ?? '')

watch(
  () => route.fullPath,
  () => {
    mobileOpen.value = false
  },
)

async function handleLogout() {
  try {
    await logout()
  } catch (error) {
    notify(errorMessage(error), 'error')
  }
  await router.replace({ name: 'login' })
}
</script>

<template>
  <div class="shell">
    <aside class="sidebar" :class="{ open: mobileOpen }">
      <div class="brand">
        <div class="brand-mark"><ShieldCheck :size="18" /></div>
        <div>
          <strong>BinERP</strong>
          <span>网络控制台</span>
        </div>
        <button class="icon-button sidebar-close" type="button" @click="mobileOpen = false">
          <X :size="18" />
        </button>
      </div>

      <nav class="nav">
        <RouterLink
          v-for="item in navigation"
          :key="item.name"
          :to="{ name: item.name }"
          class="nav-item"
          active-class="active"
        >
          <component :is="item.icon" :size="17" />
          <span>{{ item.label }}</span>
        </RouterLink>
      </nav>

      <div class="sidebar-foot">
        <span class="status-dot" />
        <span>控制面在线</span>
      </div>
    </aside>

    <div v-if="mobileOpen" class="sidebar-backdrop" @click="mobileOpen = false" />

    <div class="main">
      <header class="topbar">
        <button class="icon-button mobile-menu" type="button" @click="mobileOpen = true">
          <Menu :size="18" />
        </button>
        <div class="page-heading">
          <h1>{{ title }}</h1>
          <span>EasyTier 企业网络</span>
        </div>
        <div class="top-actions">
          <span class="admin-name">{{ username }}</span>
          <button class="button ghost compact" type="button" @click="handleLogout">
            <LogOut :size="15" />
            退出
          </button>
        </div>
      </header>

      <div v-if="state.mustChangePassword" class="banner warning">
        首次登录需要修改初始密码后才能使用其他功能。
        <RouterLink :to="{ name: 'settings', query: { force: '1' } }">现在修改</RouterLink>
      </div>

      <main class="content">
        <RouterView />
      </main>
    </div>
  </div>
</template>
