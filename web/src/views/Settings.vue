<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { KeyRound, Link2, ShieldCheck, Unlink } from 'lucide-vue-next'
import { api, errorMessage } from '../api'
import { changePassword, notify, state } from '../store'

const router = useRouter()
const route = useRoute()

const passwordForm = reactive({ current: '', next: '', confirm: '' })
const passwordError = ref('')
const passwordSaving = ref(false)
const binding = ref(false)

const admin = computed(() => state.admin)
const isBound = computed(() => !!state.admin?.oidc_sub)
const forced = computed(() => route.query.force === '1' || state.mustChangePassword)

const oidcErrors: Record<string, string> = {
  oidc_unavailable: 'OIDC 未配置，无法绑定',
  rate_limited: '操作过于频繁，请稍后重试',
  session_expired: '管理端会话已过期，请重新登录后再绑定',
  password_change_required: '请先修改初始密码',
  idp_denied: '身份提供方拒绝了本次授权',
  invalid_callback: '回调参数不完整',
  oidc_failed: 'OIDC 校验失败，请重试',
  already_bound: '该 OIDC 身份已绑定到其他管理员',
  bind_failed: '绑定失败，请稍后重试',
}

async function savePassword() {
  passwordError.value = ''
  if (passwordForm.next.length < 10) {
    passwordError.value = '新密码至少需要 10 个字符'
    return
  }
  if (passwordForm.next !== passwordForm.confirm) {
    passwordError.value = '两次输入的新密码不一致'
    return
  }
  passwordSaving.value = true
  try {
    await changePassword(passwordForm.current, passwordForm.next)
    notify('密码已修改，请使用新密码重新登录', 'success')
    await router.replace({ name: 'login' })
  } catch (error) {
    passwordError.value = errorMessage(error)
  } finally {
    passwordSaving.value = false
  }
}

async function bindOIDC() {
  if (binding.value || state.mustChangePassword) return
  binding.value = true
  try {
    const data = await api.get<{ authorize_url: string }>('/admin/api/oidc/start')
    window.location.assign(data.authorize_url)
  } catch (error) {
    notify(errorMessage(error), 'error')
    binding.value = false
  }
}

async function unbindOIDC() {
  if (!window.confirm('解绑当前 OIDC 身份？本地密码仍可登录，审计中的历史绑定记录保留。')) return
  try {
    await api.post('/admin/api/oidc/unbind')
    if (state.admin) state.admin.oidc_sub = null
    notify('OIDC 身份已解绑', 'success')
  } catch (error) {
    notify(errorMessage(error), 'error')
  }
}

onMounted(() => {
  const success = route.query.oidc
  const failure = route.query.oidc_error
  if (typeof success === 'string' && success === 'bound') {
    notify('OIDC 身份绑定成功', 'success')
  }
  if (typeof failure === 'string') {
    notify(oidcErrors[failure] ?? `OIDC 绑定失败：${failure}`, 'error')
  }
  if (success || failure) {
    void router.replace({ name: 'settings', query: forced.value ? { force: '1' } : {} })
  }
})
</script>

<template>
  <div class="page settings-page">
    <div class="page-toolbar">
      <div>
        <h2>管理员设置</h2>
        <p class="muted">本地密码是管理端主登录方式；OIDC 绑定用于身份关联与审计。</p>
      </div>
    </div>

    <div v-if="forced" class="banner warning">
      当前账户仍在使用的初始密码。完成修改后会话会失效，需要重新登录。
    </div>

    <div class="settings-grid">
      <section class="panel">
        <div class="panel-head">
          <div class="panel-title">
            <KeyRound :size="18" />
            <div>
              <h3>修改密码</h3>
              <p>Argon2id 哈希存储，修改后所有管理会话失效。</p>
            </div>
          </div>
        </div>
        <form class="stack-form" @submit.prevent="savePassword">
          <label class="field">
            <span>当前密码</span>
            <input v-model="passwordForm.current" type="password" autocomplete="current-password" required />
          </label>
          <label class="field">
            <span>新密码</span>
            <input
              v-model="passwordForm.next"
              type="password"
              autocomplete="new-password"
              minlength="10"
              required
            />
          </label>
          <label class="field">
            <span>确认新密码</span>
            <input
              v-model="passwordForm.confirm"
              type="password"
              autocomplete="new-password"
              minlength="10"
              required
            />
          </label>
          <p v-if="passwordError" class="form-error">{{ passwordError }}</p>
          <button class="button primary" type="submit" :disabled="passwordSaving">
            {{ passwordSaving ? '保存中…' : '修改密码' }}
          </button>
        </form>
      </section>

      <section class="panel">
        <div class="panel-head">
          <div class="panel-title">
            <ShieldCheck :size="18" />
            <div>
              <h3>账户与 OIDC</h3>
              <p>种子管理员本地登录；员工只走 OIDC。</p>
            </div>
          </div>
        </div>

        <dl class="detail-list">
          <div>
            <dt>管理员</dt>
            <dd>{{ admin?.username }}</dd>
          </div>
          <div>
            <dt>账户 ID</dt>
            <dd class="mono">{{ admin?.id }}</dd>
          </div>
          <div>
            <dt>OIDC 绑定</dt>
            <dd>
              <span class="pill" :class="isBound ? 'ok' : 'muted-pill'">
                {{ isBound ? '已绑定' : '未绑定' }}
              </span>
            </dd>
          </div>
          <div v-if="isBound">
            <dt>OIDC Subject</dt>
            <dd class="mono break-all">{{ admin?.oidc_sub }}</dd>
          </div>
        </dl>

        <div class="binding-actions">
          <button
            v-if="!isBound"
            class="button primary"
            type="button"
            :disabled="binding || state.mustChangePassword"
            @click="bindOIDC"
          >
            <Link2 :size="15" />
            {{ binding ? '正在跳转…' : '绑定 yufu OIDC' }}
          </button>
          <button v-else class="button ghost" type="button" @click="unbindOIDC">
            <Unlink :size="15" />
            解绑 OIDC
          </button>
        </div>
        <p v-if="state.mustChangePassword" class="hint">
          修改初始密码后才能绑定或解绑 OIDC 身份。
        </p>
        <p class="hint">绑定会跳转至 yufu 完成授权，返回后自动写入绑定状态。</p>
      </section>
    </div>
  </div>
</template>
