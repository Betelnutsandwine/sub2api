<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import { authApi } from '@/api'
import { useAuthStore } from '@/stores/auth'
import PublicHeader from '@/components/PublicHeader.vue'
import { DEFAULT_PUBLIC_SITE_NAME } from '@/constants/branding'
import type { PublicSettings } from '@/types'
import { errorMessage } from '@/utils/format'
import { internalRedirect } from '@/utils/navigation'

const router = useRouter()
const route = useRoute()
const auth = useAuthStore()
const email = ref('')
const password = ref('')
const totpCode = ref('')
const tempToken = ref('')
const loading = ref(false)
const error = ref('')
const settings = ref<PublicSettings>(injectedSettings())

const siteName = computed(() => settings.value.site_name?.trim() || DEFAULT_PUBLIC_SITE_NAME)
const registrationEnabled = computed(() => settings.value.registration_enabled !== false)
const redirectTarget = computed(() => internalRedirect(route.query.redirect))
const loginTarget = computed(() => ({
  path: '/login',
  query: redirectTarget.value === '/dashboard' ? {} : { redirect: redirectTarget.value }
}))
const registerTarget = computed(() => ({
  path: '/register',
  query: redirectTarget.value === '/dashboard' ? {} : { redirect: redirectTarget.value }
}))
const headerTarget = computed(() => registrationEnabled.value ? registerTarget.value : loginTarget.value)
const headerLabel = computed(() => registrationEnabled.value ? '免费开始' : '前往登录')

const loginErrorMessages: Record<string, string> = {
  INVALID_CREDENTIALS: '邮箱或密码错误，请检查后重试。',
  USER_NOT_ACTIVE: '账号已被禁用，请联系管理员。',
  BACKEND_MODE_ADMIN_ONLY: '当前仅允许管理员登录。',
  INVALID_AUTH_RATE_LIMITED: '登录尝试过于频繁，请稍后重试。',
  SERVICE_UNAVAILABLE: '登录服务暂时不可用，请稍后重试。'
}

function loginErrorMessage(err: unknown): string {
  const detail = err && typeof err === 'object' ? err as Record<string, unknown> : {}
  const reason = typeof detail.reason === 'string' ? detail.reason : ''
  const code = typeof detail.code === 'string' ? detail.code : ''
  const knownMessage = loginErrorMessages[reason] || loginErrorMessages[code]
  if (knownMessage) {
    return knownMessage
  }

  const status = typeof detail.status === 'number' ? detail.status : 0
  if (status === 401) {
    return loginErrorMessages.INVALID_CREDENTIALS
  }
  if (status === 429) {
    return loginErrorMessages.INVALID_AUTH_RATE_LIMITED
  }

  const message = errorMessage(err).trim()
  if (/^(no message available|request failed with status code \d+|请求失败)$/i.test(message)) {
    return status >= 500
      ? loginErrorMessages.SERVICE_UNAVAILABLE
      : '登录失败，请稍后重试。'
  }
  return message
}

function injectedSettings(): PublicSettings {
  const source = window.__APP_CONFIG__ || {}
  return {
    site_name: typeof source.site_name === 'string' ? source.site_name : undefined,
    site_logo: typeof source.site_logo === 'string' ? source.site_logo : undefined,
    registration_enabled: typeof source.registration_enabled === 'boolean' ? source.registration_enabled : true
  }
}

async function loadSettings() {
  try {
    const remote = await authApi.publicSettings()
    settings.value = { ...settings.value, ...remote }
  } catch {
    // Keep using the server-injected configuration when the public settings request fails.
  }
}

onMounted(() => { void loadSettings() })

async function submit() {
  error.value = ''
  loading.value = true
  try {
    if (tempToken.value) {
      await auth.login2FA(tempToken.value, totpCode.value)
    } else {
      const result = await auth.login({ email: email.value.trim(), password: password.value })
      if ('requires_2fa' in result && result.requires_2fa) {
        tempToken.value = result.temp_token
        return
      }
    }
    await router.replace(redirectTarget.value)
  } catch (err) {
    error.value = loginErrorMessage(err)
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <main class="authPage">
    <PublicHeader
      :site-name="siteName"
      :site-logo="settings.site_logo"
      :primary-target="headerTarget"
      :primary-label="headerLabel"
    />

    <div class="authContent">
      <div class="authShell">
        <section class="authCard">
          <div class="authTabs">
            <RouterLink :to="loginTarget">登录</RouterLink>
            <RouterLink v-if="registrationEnabled" :to="registerTarget">注册</RouterLink>
          </div>
          <h2>欢迎回来</h2>
          <p>{{ tempToken ? '请输入二次验证码完成登录。' : '使用邮箱和密码进入用户端。' }}</p>
          <form class="formGrid" @submit.prevent="submit">
            <template v-if="!tempToken">
              <label>
                <span class="fieldLabel">邮箱</span>
                <input v-model="email" class="input" type="email" autocomplete="email" required />
              </label>
              <label>
                <span class="fieldLabel">密码</span>
                <input v-model="password" class="input" type="password" autocomplete="current-password" required />
              </label>
            </template>
            <label v-else>
              <span class="fieldLabel">二次验证码</span>
              <input v-model="totpCode" class="input" autocomplete="one-time-code" required />
            </label>
            <div v-if="error" class="authError" role="alert">{{ error }}</div>
            <button class="primary" type="submit" :disabled="loading">
              {{ loading ? '处理中...' : tempToken ? '完成登录' : '登录' }}
            </button>
          </form>
          <div v-if="registrationEnabled" class="authHint">
            还没有账号？ <RouterLink :to="registerTarget" class="money">立即注册</RouterLink>
          </div>
        </section>
      </div>
    </div>
  </main>
</template>
