<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import { authApi } from '@/api'
import { useAuthStore } from '@/stores/auth'
import PublicHeader from '@/components/PublicHeader.vue'
import { DEFAULT_PUBLIC_SITE_NAME } from '@/constants/branding'
import type { PublicSettings } from '@/types'
import { errorMessage, toChineseResponseMessage } from '@/utils/format'
import { internalRedirect } from '@/utils/navigation'

const router = useRouter()
const route = useRoute()
const auth = useAuthStore()
const email = ref('')
const username = ref('')
const password = ref('')
const verifyCode = ref('')
const invitationCode = ref('')
const promoCode = ref('')
const loading = ref(false)
const sendingCode = ref(false)
const resendCountdown = ref(0)
const error = ref('')
const hint = ref('')
const settings = ref<PublicSettings>(injectedSettings())

const siteName = computed(() => settings.value.site_name?.trim() || DEFAULT_PUBLIC_SITE_NAME)
const registrationEnabled = computed(() => settings.value.registration_enabled !== false)
const emailVerifyEnabled = computed(() => settings.value.email_verify_enabled === true)
const invitationCodeEnabled = computed(() => settings.value.invitation_code_enabled === true)
const promoCodeEnabled = computed(() => settings.value.promo_code_enabled === true)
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
let countdownTimer: number | undefined

function injectedSettings(): PublicSettings {
  const source = window.__APP_CONFIG__ || {}
  return {
    site_name: typeof source.site_name === 'string' ? source.site_name : undefined,
    site_logo: typeof source.site_logo === 'string' ? source.site_logo : undefined,
    registration_enabled: typeof source.registration_enabled === 'boolean' ? source.registration_enabled : true,
    email_verify_enabled: source.email_verify_enabled === true,
    invitation_code_enabled: source.invitation_code_enabled === true,
    promo_code_enabled: source.promo_code_enabled === true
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

function startResendCountdown() {
  resendCountdown.value = 60
  if (countdownTimer) window.clearInterval(countdownTimer)
  countdownTimer = window.setInterval(() => {
    resendCountdown.value -= 1
    if (resendCountdown.value <= 0 && countdownTimer) {
      window.clearInterval(countdownTimer)
      countdownTimer = undefined
    }
  }, 1000)
}

async function sendCode() {
  error.value = ''
  sendingCode.value = true
  try {
    const res = await authApi.sendVerifyCode(email.value.trim())
    hint.value = toChineseResponseMessage(res.message, '验证码已发送')
    startResendCountdown()
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    sendingCode.value = false
  }
}

onBeforeUnmount(() => {
  if (countdownTimer) window.clearInterval(countdownTimer)
})
onMounted(() => { void loadSettings() })

async function submit() {
  if (!registrationEnabled.value) return
  error.value = ''
  loading.value = true
  try {
    await auth.register({
      email: email.value.trim(),
      username: username.value.trim() || undefined,
      password: password.value,
      verify_code: emailVerifyEnabled.value ? verifyCode.value.trim() || undefined : undefined,
      invitation_code: invitationCodeEnabled.value ? invitationCode.value.trim() || undefined : undefined,
      promo_code: promoCodeEnabled.value ? promoCode.value.trim() || undefined : undefined
    })
    await router.replace(redirectTarget.value)
  } catch (err) {
    error.value = errorMessage(err)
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
          <template v-if="!registrationEnabled">
            <h2>注册已关闭</h2>
            <p>系统当前未开放新用户注册，请联系管理员。</p>
            <RouterLink :to="loginTarget" class="primary">返回登录</RouterLink>
          </template>
          <template v-else>
            <h2>创建账号</h2>
            <p>验证码、邀请码和优惠码按后端当前配置校验。</p>
            <form class="formGrid" @submit.prevent="submit">
              <label>
                <span class="fieldLabel">邮箱</span>
                <input v-model="email" class="input" type="email" autocomplete="email" required />
              </label>
              <label>
                <span class="fieldLabel">用户名</span>
                <input v-model="username" class="input" autocomplete="nickname" />
              </label>
              <label>
                <span class="fieldLabel">密码</span>
                <input v-model="password" class="input" type="password" autocomplete="new-password" required />
              </label>
              <label v-if="emailVerifyEnabled">
                <span class="fieldLabel">邮箱验证码</span>
                <div class="copyBox">
                  <input v-model="verifyCode" type="text" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required />
                  <button type="button" :disabled="sendingCode || resendCountdown > 0 || !email" @click="sendCode">
                    {{ sendingCode ? '发送中' : resendCountdown > 0 ? `${resendCountdown} 秒` : '发送' }}
                  </button>
                </div>
              </label>
              <label v-if="invitationCodeEnabled">
                <span class="fieldLabel">邀请码</span>
                <input v-model="invitationCode" class="input" />
              </label>
              <label v-if="promoCodeEnabled">
                <span class="fieldLabel">优惠码</span>
                <input v-model="promoCode" class="input" />
              </label>
              <div class="hint">{{ hint }}</div>
              <div class="authError">{{ error }}</div>
              <button class="primary" type="submit" :disabled="loading">{{ loading ? '处理中...' : '注册' }}</button>
            </form>
            <div class="authHint">
              已有账号？ <RouterLink :to="loginTarget" class="money">返回登录</RouterLink>
            </div>
          </template>
        </section>
      </div>
    </div>
  </main>
</template>
