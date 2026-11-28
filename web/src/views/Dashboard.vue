<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { Activity, Clock3, Monitor, Network, RefreshCw, Users } from 'lucide-vue-next'
import { api, errorMessage } from '../api'
import { actionLabel, formatTime, statusLabel } from '../format'
import { notify } from '../store'
import type { Audit, Overview } from '../types'

const overview = ref<Overview | null>(null)
const audits = ref<Audit[]>([])
const loading = ref(true)

const cards = computed(() => {
  const data = overview.value
  return [
    { label: '网络', value: data?.networks ?? 0, icon: Network, hint: '已登记 EasyTier 网络' },
    { label: '设备', value: data?.devices ?? 0, icon: Monitor, hint: '已注册终端' },
    { label: '在线设备', value: data?.online ?? 0, icon: Activity, hint: '最近 2 分钟有心跳' },
    { label: '即将过期', value: data?.expiring_credentials ?? 0, icon: Clock3, hint: '24 小时内到期凭据' },
  ]
})

async function load() {
  loading.value = true
  try {
    const [stats, recent] = await Promise.all([
      api.get<Overview>('/admin/api/overview'),
      api.get<{ audits: Audit[] }>('/admin/api/audits', { limit: 7 }),
    ])
    overview.value = stats
    audits.value = recent.audits ?? []
  } catch (error) {
    notify(errorMessage(error), 'error')
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="page">
    <div class="page-toolbar">
      <div>
        <h2>运行概览</h2>
        <p class="muted">控制面状态与最近操作</p>
      </div>
      <button class="button ghost compact" type="button" :disabled="loading" @click="load">
        <RefreshCw :size="15" :class="{ spinning: loading }" />
        刷新
      </button>
    </div>

    <div class="stat-grid" :class="{ loading }">
      <div v-for="card in cards" :key="card.label" class="stat-card">
        <div class="stat-icon"><component :is="card.icon" :size="17" /></div>
        <div>
          <span class="stat-label">{{ card.label }}</span>
          <strong>{{ card.value }}</strong>
          <span class="stat-hint">{{ card.hint }}</span>
        </div>
      </div>
    </div>

    <div class="split-grid">
      <section class="panel">
        <div class="panel-head">
          <div>
            <h3>最近操作</h3>
            <p>管理员与系统写入的审计事件</p>
          </div>
          <RouterLink class="text-link" :to="{ name: 'audits' }">全部审计</RouterLink>
        </div>
        <div v-if="loading" class="empty-row">正在加载…</div>
        <div v-else-if="audits.length === 0" class="empty-row">还没有审计记录</div>
        <table v-else class="table compact-table">
          <thead>
            <tr>
              <th>时间</th>
              <th>操作</th>
              <th>结果</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in audits" :key="item.ID">
              <td class="nowrap muted">{{ formatTime(item.CreatedAt) }}</td>
              <td>{{ actionLabel(item.Action) }}</td>
              <td>
                <span class="pill" :class="item.Result === 'success' ? 'ok' : 'bad'">
                  {{ statusLabel(item.Result) }}
                </span>
              </td>
            </tr>
          </tbody>
        </table>
      </section>

      <section class="panel side-panel">
        <div class="panel-head">
          <div>
            <h3>需要关注</h3>
            <p>凭据与用户状态</p>
          </div>
        </div>
        <div class="attention-list">
          <div class="attention-item">
            <Clock3 :size="17" />
            <div>
              <strong>{{ overview?.expiring_credentials ?? 0 }} 张凭据</strong>
              <span>将在 24 小时内到期，设备重新连接会自动续签</span>
            </div>
          </div>
          <div class="attention-item">
            <Users :size="17" />
            <div>
              <strong>{{ overview?.users ?? 0 }} 位 OIDC 用户</strong>
              <span>禁用用户会同时撤销其全部设备凭据</span>
            </div>
          </div>
        </div>
        <div class="quick-actions">
          <RouterLink class="button ghost compact" :to="{ name: 'devices' }">管理设备</RouterLink>
          <RouterLink class="button ghost compact" :to="{ name: 'networks' }">网络配置</RouterLink>
        </div>
      </section>
    </div>
  </div>
</template>
