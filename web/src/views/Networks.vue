<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { Network as NetworkIcon, Pencil, Plus, Power, RefreshCw, Trash2 } from 'lucide-vue-next'
import Modal from '../components/Modal.vue'
import { api, errorMessage } from '../api'
import { formatTime } from '../format'
import { notify } from '../store'
import type { Network, NetworkPayload } from '../types'

interface NetworkForm extends Omit<NetworkPayload, 'peer_urls'> {
  peer_urls: string
}

const networks = ref<Network[]>([])
const loading = ref(true)
const modalOpen = ref(false)
const saving = ref(false)
const editing = ref<Network | null>(null)
const formError = ref('')

const blank = (): NetworkForm => ({
  display_name: '',
  network_name: '',
  peer_urls: 'tcp://relay.example.com:11010',
  admin_ssh: '',
  admin_cli: '/usr/local/bin/easytier-cli -p 127.0.0.1:15888',
  group_name: '',
  cidr: '10.10.0.0/24',
  pool_start: '10.10.0.10',
  pool_end: '10.10.0.100',
  ready_addr: '10.10.0.1:80',
  enabled: true,
})

const form = reactive<NetworkForm>(blank())

async function load() {
  loading.value = true
  try {
    const data = await api.get<{ networks: Network[] }>('/admin/api/networks')
    networks.value = data.networks ?? []
  } catch (error) {
    notify(errorMessage(error), 'error')
  } finally {
    loading.value = false
  }
}

function openCreate() {
  Object.assign(form, blank())
  editing.value = null
  formError.value = ''
  modalOpen.value = true
}

function openEdit(network: Network) {
  Object.assign(form, {
    display_name: network.display_name,
    network_name: network.network_name,
    peer_urls: network.peer_urls.join('\n'),
    admin_ssh: network.admin_ssh,
    admin_cli: network.admin_cli,
    group_name: network.group_name,
    cidr: network.cidr,
    pool_start: network.pool_start,
    pool_end: network.pool_end,
    ready_addr: network.ready_addr,
    enabled: network.enabled,
  })
  editing.value = network
  formError.value = ''
  modalOpen.value = true
}

function payload(): NetworkPayload {
  return {
    ...form,
    display_name: form.display_name.trim(),
    network_name: form.network_name.trim(),
    group_name: form.group_name.trim(),
    admin_ssh: form.admin_ssh.trim(),
    admin_cli: form.admin_cli.trim(),
    peer_urls: form.peer_urls
      .split(/[\n,]/)
      .map((item) => item.trim())
      .filter(Boolean),
  }
}

async function save() {
  if (saving.value) return
  saving.value = true
  formError.value = ''
  try {
    if (editing.value) {
      await api.patch(`/admin/api/networks/${editing.value.id}`, payload())
      notify('网络已更新', 'success')
    } else {
      await api.post('/admin/api/networks', payload())
      notify('网络已创建', 'success')
    }
    modalOpen.value = false
    await load()
  } catch (error) {
    formError.value = errorMessage(error)
  } finally {
    saving.value = false
  }
}

async function toggle(network: Network) {
  try {
    await api.patch(`/admin/api/networks/${network.id}`, { enabled: !network.enabled })
    notify(network.enabled ? '网络已禁用' : '网络已启用', 'success')
    await load()
  } catch (error) {
    notify(errorMessage(error), 'error')
  }
}

async function remove(network: Network) {
  if (!window.confirm(`删除网络「${network.display_name}」？存在设备时服务端会拒绝。`)) return
  try {
    await api.del(`/admin/api/networks/${network.id}`)
    notify('网络已删除', 'success')
    await load()
  } catch (error) {
    notify(errorMessage(error), 'error')
  }
}

onMounted(load)
</script>

<template>
  <div class="page">
    <div class="page-toolbar">
      <div>
        <h2>网络注册表</h2>
        <p class="muted">只登记已部署的 EasyTier 节点；控制面不负责部署。</p>
      </div>
      <div class="toolbar-actions">
        <button class="button ghost compact" type="button" :disabled="loading" @click="load">
          <RefreshCw :size="15" :class="{ spinning: loading }" />
          刷新
        </button>
        <button class="button primary compact" type="button" @click="openCreate">
          <Plus :size="15" />
          新建网络
        </button>
      </div>
    </div>

    <section class="panel">
      <div v-if="loading" class="empty-row">正在加载网络…</div>
      <div v-else-if="networks.length === 0" class="empty-state">
        <NetworkIcon :size="28" />
        <h3>还没有网络</h3>
        <p>先登记一个已部署的 EasyTier 网络，新设备会自动分配到默认网络。</p>
        <button class="button primary compact" type="button" @click="openCreate">新建网络</button>
      </div>
      <div v-else class="table-wrap">
        <table class="table">
          <thead>
            <tr>
              <th>网络</th>
              <th>网段 / 地址池</th>
              <th>分组</th>
              <th>入口</th>
              <th>状态</th>
              <th class="right">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="network in networks" :key="network.id">
              <td>
                <strong>{{ network.display_name }}</strong>
                <span class="cell-sub mono">{{ network.network_name }}</span>
              </td>
              <td>
                <span class="mono">{{ network.cidr }}</span>
                <span class="cell-sub mono">{{ network.pool_start }} – {{ network.pool_end }}</span>
              </td>
              <td><span class="pill neutral">{{ network.group_name }}</span></td>
              <td>
                <span class="mono small">{{ network.peer_urls.length }} 个 peer</span>
                <span class="cell-sub">更新于 {{ formatTime(network.updated_at) }}</span>
              </td>
              <td>
                <span class="pill" :class="network.enabled ? 'ok' : 'muted-pill'">
                  {{ network.enabled ? '启用' : '禁用' }}
                </span>
              </td>
              <td class="right">
                <div class="row-actions">
                  <button class="icon-button" type="button" title="编辑" @click="openEdit(network)">
                    <Pencil :size="15" />
                  </button>
                  <button
                    class="icon-button"
                    type="button"
                    :title="network.enabled ? '禁用' : '启用'"
                    @click="toggle(network)"
                  >
                    <Power :size="15" />
                  </button>
                  <button class="icon-button danger" type="button" title="删除" @click="remove(network)">
                    <Trash2 :size="15" />
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <Modal
      v-if="modalOpen"
      :title="editing ? '编辑网络' : '新建网络'"
      subtitle="CIDR 与地址池必须与 EasyTier 节点实际配置一致。"
      @close="modalOpen = false"
    >
      <form id="network-form" class="form-grid" @submit.prevent="save">
        <label class="field">
          <span>显示名</span>
          <input v-model="form.display_name" type="text" required placeholder="研发测试网络" />
        </label>
        <label class="field">
          <span>EasyTier 网络名</span>
          <input v-model="form.network_name" type="text" required placeholder="shatangnet" />
        </label>
        <label class="field full">
          <span>入口 Peer URL（每行一个）</span>
          <textarea v-model="form.peer_urls" rows="3" required placeholder="tcp://relay.example.com:11010" />
        </label>
        <label class="field">
          <span>Credential 分组</span>
          <input v-model="form.group_name" type="text" required placeholder="lab" />
        </label>
        <label class="field">
          <span>虚拟 CIDR</span>
          <input v-model="form.cidr" type="text" required placeholder="10.10.0.0/24" />
        </label>
        <label class="field">
          <span>地址池起始</span>
          <input v-model="form.pool_start" type="text" required />
        </label>
        <label class="field">
          <span>地址池结束</span>
          <input v-model="form.pool_end" type="text" required />
        </label>
        <label class="field">
          <span>就绪探测地址</span>
          <input v-model="form.ready_addr" type="text" required placeholder="10.10.0.1:80" />
        </label>
        <label class="field">
          <span>管理节点 SSH</span>
          <input v-model="form.admin_ssh" type="text" required placeholder="relay" />
        </label>
        <label class="field full">
          <span>EasyTier CLI 命令</span>
          <input v-model="form.admin_cli" type="text" required />
        </label>
        <label class="checkbox-row full">
          <input v-model="form.enabled" type="checkbox" />
          <span>启用网络（禁用后不再分配设备或签发凭据）</span>
        </label>
        <p v-if="formError" class="form-error full">{{ formError }}</p>
      </form>
      <template #footer>
        <button class="button ghost" type="button" @click="modalOpen = false">取消</button>
        <button class="button primary" type="submit" form="network-form" :disabled="saving">
          {{ saving ? '保存中…' : '保存' }}
        </button>
      </template>
    </Modal>
  </div>
</template>
