<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ChevronLeft, ChevronRight, RefreshCw, ScrollText } from 'lucide-vue-next'
import { api, errorMessage } from '../api'
import { actionLabel, formatTime, jsonPretty, shortID, statusLabel } from '../format'
import { notify } from '../store'
import type { Audit } from '../types'

const audits = ref<Audit[]>([])
const loading = ref(true)
const actorID = ref('')
const action = ref('')
const from = ref('')
const to = ref('')
const offset = ref(0)
const limit = 50

const actionOptions = [
  'admin.login',
  'admin.logout',
  'admin.password_change',
  'admin.oidc.bind',
  'admin.oidc.unbind',
  'network.create',
  'network.update',
  'network.delete',
  'device.register',
  'device.switch_network',
  'device.update_ip',
  'device.rotate_credential',
  'device.revoke',
  'device.toggle',
  'user.toggle',
  'credential.issue',
  'credential.revoke',
]

const hasMore = computed(() => audits.value.length === limit)

function unix(value: string): number | undefined {
  if (!value) return undefined
  const parsed = new Date(value).getTime()
  return Number.isFinite(parsed) ? Math.floor(parsed / 1000) : undefined
}

async function load(reset = false) {
  if (reset) offset.value = 0
  loading.value = true
  try {
    const data = await api.get<{ audits: Audit[] }>('/admin/api/audits', {
      actor_id: actorID.value.trim(),
      action: action.value,
      from: unix(from.value),
      to: unix(to.value),
      limit,
      offset: offset.value,
    })
    audits.value = data.audits ?? []
  } catch (error) {
    notify(errorMessage(error), 'error')
  } finally {
    loading.value = false
  }
}

function nextPage() {
  offset.value += limit
  void load()
}

function previousPage() {
  offset.value = Math.max(0, offset.value - limit)
  void load()
}

onMounted(() => load())
</script>

<template>
  <div class="page">
    <div class="page-toolbar">
      <div>
        <h2>审计</h2>
        <p class="muted">登录、网络、设备、凭据与用户操作记录，默认保留 90 天。</p>
      </div>
      <button class="button ghost compact" type="button" :disabled="loading" @click="load()">
        <RefreshCw :size="15" :class="{ spinning: loading }" />
        刷新
      </button>
    </div>

    <form class="filter-bar audit-filters" @submit.prevent="load(true)">
      <input v-model="actorID" class="input compact-input" type="text" placeholder="操作者 ID" />
      <select v-model="action" class="select">
        <option value="">全部动作</option>
        <option v-for="item in actionOptions" :key="item" :value="item">{{ actionLabel(item) }}</option>
      </select>
      <label class="date-field">
        <span>起</span>
        <input v-model="from" type="datetime-local" />
      </label>
      <label class="date-field">
        <span>止</span>
        <input v-model="to" type="datetime-local" />
      </label>
      <button class="button ghost compact" type="submit" :disabled="loading">筛选</button>
    </form>

    <section class="panel">
      <div v-if="loading" class="empty-row">正在加载审计…</div>
      <div v-else-if="audits.length === 0" class="empty-state">
        <ScrollText :size="28" />
        <h3>没有匹配的审计记录</h3>
        <p>调整筛选条件，或等待新的管理操作产生事件。</p>
      </div>
      <div v-else class="table-wrap">
        <table class="table audit-table">
          <thead>
            <tr>
              <th>时间</th>
              <th>动作</th>
              <th>操作者</th>
              <th>目标</th>
              <th>结果</th>
              <th>详情</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in audits" :key="item.ID">
              <td class="nowrap">
                <span>{{ formatTime(item.CreatedAt) }}</span>
                <span class="cell-sub mono">{{ shortID(item.RequestID, 12) }}</span>
              </td>
              <td>
                <strong>{{ actionLabel(item.Action) }}</strong>
                <span class="cell-sub mono">{{ item.Action }}</span>
              </td>
              <td>
                <span>{{ item.ActorType }}</span>
                <span class="cell-sub mono">{{ shortID(item.ActorID, 14) }}</span>
              </td>
              <td>
                <span>{{ item.TargetType }}</span>
                <span class="cell-sub mono">{{ shortID(item.TargetID, 14) }}</span>
              </td>
              <td>
                <span class="pill" :class="item.Result === 'success' ? 'ok' : 'bad'">
                  {{ statusLabel(item.Result) }}
                </span>
              </td>
              <td>
                <details v-if="item.DetailJSON && item.DetailJSON !== '{}'">
                  <summary>查看</summary>
                  <pre class="json-block">{{ jsonPretty(item.DetailJSON) }}</pre>
                </details>
                <span v-else class="muted">—</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="pagination">
        <button class="button ghost compact" type="button" :disabled="offset === 0 || loading" @click="previousPage">
          <ChevronLeft :size="15" />
          上一页
        </button>
        <span class="muted">第 {{ Math.floor(offset / limit) + 1 }} 页</span>
        <button class="button ghost compact" type="button" :disabled="!hasMore || loading" @click="nextPage">
          下一页
          <ChevronRight :size="15" />
        </button>
      </div>
    </section>
  </div>
</template>
