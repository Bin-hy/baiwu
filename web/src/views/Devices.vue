<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  Monitor,
  Pencil,
  Power,
  RefreshCw,
  ShieldOff,
  Wifi,
} from 'lucide-vue-next'
import { api, errorMessage } from '../api'
import { formatTime, relativeTime, shortID, statusLabel } from '../format'
import { notify } from '../store'
import type { Device, Network } from '../types'

const devices = ref<Device[]>([])
const networks = ref<Network[]>([])
const loading = ref(true)
const busyID = ref('')
const statusFilter = ref('')
const networkFilter = ref('')
const search = ref('')

const networkMap = computed(() => {
  const map = new Map<string, Network>()
  for (const network of networks.value) map.set(network.id, network)
  return map
})

const filtered = computed(() => {
  const keyword = search.value.trim().toLowerCase()
  return devices.value.filter((device) => {
    if (statusFilter.value && device.status !== statusFilter.value) return false
    if (networkFilter.value && device.network_id !== networkFilter.value) return false
    if (!keyword) return true
    return [device.username, device.email, device.name, device.id, device.ipv4 ?? '']
      .join(' ')
      .toLowerCase()
      .includes(keyword)
  })
})

async function load() {
  loading.value = true
  try {
    const [deviceData, networkData] = await Promise.all([
      api.get<{ devices: Device[] }>('/admin/api/devices', { limit: 200 }),
      api.get<{ networks: Network[] }>('/admin/api/networks'),
    ])
    devices.value = deviceData.devices ?? []
    networks.value = networkData.networks ?? []
  } catch (error) {
    notify(errorMessage(error), 'error')
  } finally {
    loading.value = false
  }
}

function networkName(id: string | null): string {
  if (!id) return '未分配'
  return networkMap.value.get(id)?.display_name ?? shortID(id)
}

function statusClass(status: string): string {
  if (status === 'active') return 'ok'
  if (status === 'revoked') return 'bad'
  return 'warn'
}

function isOnline(device: Device): boolean {
  return !!device.last_seen_at && Date.now() / 1000 - device.last_seen_at < 120
}

async function switchNetwork(device: Device, event: Event) {
  const select = event.target as HTMLSelectElement
  const target = select.value
  if (!target || target === device.network_id) return
  const name = networkName(target)
  if (!window.confirm(`将设备 ${device.name} 切换到「${name}」？旧凭据会被撤销，设备需重新连接。`)) {
    select.value = device.network_id ?? ''
    return
  }
  busyID.value = device.id
  try {
    await api.patch(`/admin/api/devices/${device.id}`, { network_id: target })
    notify('设备网络已切换，旧凭据已撤销', 'success')
    await load()
  } catch (error) {
    notify(errorMessage(error), 'error')
    select.value = device.network_id ?? ''
  } finally {
    busyID.value = ''
  }
}

async function changeIP(device: Device) {
  if (!device.network_id) {
    notify('设备尚未分配网络', 'error')
    return
  }
  const value = window.prompt(`为 ${device.name} 指定新的 IPv4（不含掩码）`, device.ipv4?.split('/')[0] ?? '')
  if (value === null) return
  const ipv4 = value.trim()
  if (!ipv4) return
  busyID.value = device.id
  try {
    await api.patch(`/admin/api/devices/${device.id}`, { ipv4 })
    notify('设备 IP 已更新', 'success')
    await load()
  } catch (error) {
    notify(errorMessage(error), 'error')
  } finally {
    busyID.value = ''
  }
}

async function rotate(device: Device) {
  if (!window.confirm(`轮换 ${device.name} 的凭据？当前凭据会立即撤销，设备需重新连接。`)) return
  busyID.value = device.id
  try {
    await api.post(`/admin/api/devices/${device.id}/rotate`)
    notify('凭据已轮换，等待设备重新连接', 'success')
    await load()
  } catch (error) {
    notify(errorMessage(error), 'error')
  } finally {
    busyID.value = ''
  }
}

async function revoke(device: Device) {
  if (!window.confirm(`撤销 ${device.name}？设备将无法连接，直到重新启用。`)) return
  busyID.value = device.id
  try {
    await api.post(`/admin/api/devices/${device.id}/revoke`)
    notify('设备已撤销', 'success')
    await load()
  } catch (error) {
    notify(errorMessage(error), 'error')
  } finally {
    busyID.value = ''
  }
}

async function toggle(device: Device) {
  const next = device.status === 'active' ? '禁用' : '启用'
  if (!window.confirm(`${next} ${device.name}？`)) return
  busyID.value = device.id
  try {
    await api.post(`/admin/api/devices/${device.id}/toggle`)
    notify(`设备已${next}`, 'success')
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
        <h2>设备</h2>
        <p class="muted">切换网络、指定 IP、轮换或撤销凭据。</p>
      </div>
      <button class="button ghost compact" type="button" :disabled="loading" @click="load">
        <RefreshCw :size="15" :class="{ spinning: loading }" />
        刷新
      </button>
    </div>

    <div class="filter-bar">
      <label class="search-box">
        <span class="sr-only">搜索设备</span>
        <input v-model="search" type="search" placeholder="搜索用户、设备名或 IP" />
      </label>
      <select v-model="statusFilter" class="select">
        <option value="">全部状态</option>
        <option value="active">启用</option>
        <option value="disabled">禁用</option>
        <option value="revoked">已撤销</option>
      </select>
      <select v-model="networkFilter" class="select">
        <option value="">全部网络</option>
        <option v-for="network in networks" :key="network.id" :value="network.id">
          {{ network.display_name }}
        </option>
      </select>
      <span class="filter-count">{{ filtered.length }} 台设备</span>
    </div>

    <section class="panel">
      <div v-if="loading" class="empty-row">正在加载设备…</div>
      <div v-else-if="filtered.length === 0" class="empty-state">
        <Monitor :size="28" />
        <h3>没有匹配的设备</h3>
        <p>员工在 Mac 客户端完成 OIDC 登录后会自动注册到默认网络。</p>
      </div>
      <div v-else class="table-wrap">
        <table class="table device-table">
          <thead>
            <tr>
              <th>设备 / 用户</th>
              <th>状态</th>
              <th>网络 / IP</th>
              <th>凭据到期</th>
              <th>最近在线</th>
              <th class="right">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="device in filtered" :key="device.id" :class="{ busy: busyID === device.id }">
              <td>
                <strong>{{ device.name }}</strong>
                <span class="cell-sub">{{ device.username }} · {{ device.platform }}</span>
                <span class="cell-sub mono">{{ shortID(device.id, 14) }}</span>
              </td>
              <td>
                <span class="pill" :class="statusClass(device.status)">{{ statusLabel(device.status) }}</span>
                <span v-if="isOnline(device)" class="online-flag"><Wifi :size="12" /> 在线</span>
              </td>
              <td>
                <select
                  class="select compact-select"
                  :value="device.network_id ?? ''"
                  :disabled="busyID === device.id"
                  @change="switchNetwork(device, $event)"
                >
                  <option value="" disabled>未分配</option>
                  <option
                    v-for="network in networks"
                    :key="network.id"
                    :value="network.id"
                    :disabled="!network.enabled && network.id !== device.network_id"
                  >
                    {{ network.display_name }}{{ network.enabled ? '' : '（禁用）' }}
                  </option>
                </select>
                <span class="cell-sub mono">{{ device.ipv4 ?? '—' }}</span>
              </td>
              <td>
                <span v-if="device.credential_expires_at" class="mono small">
                  {{ formatTime(device.credential_expires_at) }}
                </span>
                <span v-else class="muted">无凭据</span>
                <span v-if="device.credential_id" class="cell-sub mono">
                  {{ shortID(device.credential_id, 12) }}
                </span>
              </td>
              <td>
                <span>{{ relativeTime(device.last_seen_at) }}</span>
                <span class="cell-sub">{{ formatTime(device.last_seen_at) }}</span>
              </td>
              <td class="right">
                <div class="row-actions">
                  <button
                    class="icon-button"
                    type="button"
                    title="修改 IP"
                    :disabled="busyID === device.id"
                    @click="changeIP(device)"
                  >
                    <Pencil :size="15" />
                  </button>
                  <button
                    class="icon-button"
                    type="button"
                    title="轮换凭据"
                    :disabled="busyID === device.id"
                    @click="rotate(device)"
                  >
                    <RefreshCw :size="15" />
                  </button>
                  <button
                    class="icon-button danger"
                    type="button"
                    title="撤销设备"
                    :disabled="busyID === device.id"
                    @click="revoke(device)"
                  >
                    <ShieldOff :size="15" />
                  </button>
                  <button
                    class="icon-button"
                    type="button"
                    :title="device.status === 'active' ? '禁用' : '启用'"
                    :disabled="busyID === device.id"
                    @click="toggle(device)"
                  >
                    <Power :size="15" />
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>
