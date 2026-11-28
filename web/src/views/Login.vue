<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Eye, EyeOff, LockKeyhole, ShieldCheck } from 'lucide-vue-next'
import { errorMessage } from '../api'
import { login, state } from '../store'

const router = useRouter()
const route = useRoute()
const username = ref('admin')
const password = ref('')
const showPassword = ref(false)
const submitting = ref(false)
const error = ref('')

async function submit() {
  if (submitting.value) return
  error.value = ''
  submitting.value = true
  try {
    await login(username.value.trim(), password.value)
    if (state.mustChangePassword) {
      await router.replace({ name: 'settings', query: { force: '1' } })
    } else {
      const next = typeof route.query.next === 'string' ? route.query.next : '/dashboard'
      await router.replace(next.startsWith('/admin/') ? next.slice('/admin'.length) : next)
    }
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="login-page">
    <section class="login-brand">
      <div class="login-brand-inner">
        <div class="login-logo"><ShieldCheck :size="26" /></div>
        <p class="eyebrow">BinERP · EasyTier</p>
        <h1>企业网络<br />控制台</h1>
        <p class="login-copy">
          管理网络注册表、设备准入与凭据生命周期。员工侧只需要一次 OIDC 登录和一键连接。
        </p>
        <ul class="login-points">
          <li>网络与 IP 池集中分配</li>
          <li>每设备独立短期凭据</li>
          <li>禁用与撤销即时生效</li>
        </ul>
      </div>
      <div class="login-grid" />
    </section>

    <section class="login-panel">
      <form class="login-form" @submit.prevent="submit">
        <div class="login-form-head">
          <LockKeyhole :size="20" />
          <div>
            <h2>管理员登录</h2>
            <p>使用本地管理员账户进入控制台</p>
          </div>
        </div>

        <label class="field">
          <span>用户名</span>
          <input v-model="username" type="text" autocomplete="username" required />
        </label>

        <label class="field">
          <span>密码</span>
          <div class="input-with-action">
            <input
              v-model="password"
              :type="showPassword ? 'text' : 'password'"
              autocomplete="current-password"
              required
              autofocus
            />
            <button class="icon-button" type="button" @click="showPassword = !showPassword">
              <EyeOff v-if="showPassword" :size="16" />
              <Eye v-else :size="16" />
            </button>
          </div>
        </label>

        <p v-if="error" class="form-error">{{ error }}</p>

        <button class="button primary wide" type="submit" :disabled="submitting">
          {{ submitting ? '正在登录…' : '登录' }}
        </button>

        <p class="login-note">员工不在此登录，请使用公司 Mac 客户端。</p>
      </form>
    </section>
  </div>
</template>
