<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RefreshCw, ShieldCheck, ShieldOff, Users } from 'lucide-vue-next'
import { api, errorMessage } from '../api'
import { formatTime, relativeTime, shortID, statusLabel } from '../format'
import { notify } from '../store'
import type { User } from '../types'

const users = ref<User[]>([])
const loading = ref(true)
const busyID = ref('')
const search = ref('')

const filtered = computed(() => {
  const keyword = search.value.trim().toLowerCase()
  if (!keyword) return users.value
  return users.value.filter((user) =>
    [user.username, user.email, user.id].join(' ').toLowerCase().includes(keyword),
  )
})

async function load() {
  loading.value = true
  try {
    const data = await api.get<{ users: User[] }>('/admin/api/users', { limit: 500 })
    users.value = data.users ?? []
  } catch (error) {
    notify(errorMessage(error), 'error')
  } finally {
    loading.value = false
  }
}

async function toggle(user: User) {
  const disabling = user.status === 'active'
  const message = disabling
    ? `禁用 ${user.username}？其全部设备凭据会立即撤销，员工将无法连接。`
    : `启用 ${user.username}？其设备恢复为 active，员工可重新连接。`
  if (!window.confirm(message)) return
  busyID.value = user.id
  try {
    await api.post(`/admin/api/users/${user.id}/toggle`)
    notify(disabling ? '用户已禁用' : '用户已启用', 'success')
    await load()
  } catch (error) {
    notify(errorMessage(error), 'error')
  } finally {
    busyID.value = ''
  }
}

onMounted(load)
</script>

<template>
  <div class="page">
    <div class="page-toolbar">
      <div>
        <h2>用户</h2>
        <p class="muted">员工通过 yufu OIDC 登录后自动建号，无本地密码。</p>
      </div>
      <button class="button ghost compact" type="button" :disabled="loading" @click="load">
        <RefreshCw :size="15" :class="{ spinning: loading }" />
        刷新
      </button>
    </div>

    <div class="filter-bar">
      <label class="search-box">
        <span class="sr-only">搜索用户</span>
        <input v-model="search" type="search" placeholder="搜索用户名或邮箱" />
      </label>
      <span class="filter-count">{{ filtered.length }} 位用户</span>
    </div>

    <section class="panel">
      <div v-if="loading" class="empty-row">正在加载用户…</div>
      <div v-else-if="filtered.length === 0" class="empty-state">
        <Users :size="28" />
        <h3>没有匹配的用户</h3>
        <p>用户会在首次 Mac OIDC 登录时自动创建。</p>
      </div>
      <div v-else class="table-wrap">
        <table class="table">
          <thead>
            <tr>
              <th>用户</th>
              <th>邮箱</th>
              <th>状态</th>
              <th>最后登录</th>
              <th class="right">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="user in filtered" :key="user.id" :class="{ busy: busyID === user.id }">
              <td>
                <strong>{{ user.username }}</strong>
                <span class="cell-sub mono">{{ shortID(user.id, 14) }}</span>
              </td>
              <td>{{ user.email || '—' }}</td>
              <td>
                <span class="pill" :class="user.status === 'active' ? 'ok' : 'bad'">
                  {{ statusLabel(user.status) }}
                </span>
              </td>
              <td>
                <span>{{ relativeTime(user.last_login_at) }}</span>
                <span class="cell-sub">{{ formatTime(user.last_login_at) }}</span>
              </td>
              <td class="right">
                <button
                  class="button ghost compact"
                  type="button"
                  :disabled="busyID === user.id"
                  @click="toggle(user)"
                >
                  <ShieldOff v-if="user.status === 'active'" :size="15" />
                  <ShieldCheck v-else :size="15" />
                  {{ user.status === 'active' ? '禁用' : '启用' }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>
