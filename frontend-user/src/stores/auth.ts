import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { authApi } from '@/api'
import { DEFAULT_SITE_NAME } from '@/constants/branding'
import type { LoginRequest, RegisterRequest, User } from '@/types'

function isTotpLoginResponse(result: Awaited<ReturnType<typeof authApi.login>>): result is { requires_2fa: true; temp_token: string } {
  return 'requires_2fa' in result && result.requires_2fa === true
}

export const useAuthStore = defineStore('auth', () => {
  const user = ref<User | null>(null)
  const token = ref<string | null>(null)
  const initialized = ref(false)

  const isAuthenticated = computed(() => Boolean(token.value && user.value))
  const siteName = computed(() => {
    const injected = window.__APP_CONFIG__?.site_name
    return typeof injected === 'string' && injected ? injected : DEFAULT_SITE_NAME
  })

  function restore() {
    if (initialized.value) {
      return
    }
    token.value = localStorage.getItem('auth_token')
    const raw = localStorage.getItem('auth_user')
    if (raw) {
      try {
        user.value = JSON.parse(raw) as User
      } catch {
        user.value = null
      }
    }
    initialized.value = true
  }

  function setAuth(nextUser: User, nextToken?: string) {
    user.value = nextUser
    if (nextToken) {
      token.value = nextToken
    } else {
      token.value = localStorage.getItem('auth_token')
    }
    localStorage.setItem('auth_user', JSON.stringify(nextUser))
  }

  async function refreshUser() {
    const next = await authApi.me()
    setAuth(next)
    return next
  }

  async function login(payload: LoginRequest) {
    const result = await authApi.login(payload)
    if (isTotpLoginResponse(result)) {
      return result
    }
    setAuth(result.user, result.access_token)
    return result
  }

  async function login2FA(tempToken: string, code: string) {
    const result = await authApi.login2FA(tempToken, code)
    setAuth(result.user, result.access_token)
    return result
  }

  async function register(payload: RegisterRequest) {
    const result = await authApi.register(payload)
    setAuth(result.user, result.access_token)
    return result
  }

  async function logout() {
    await authApi.logout()
    user.value = null
    token.value = null
  }

  return {
    user,
    token,
    initialized,
    isAuthenticated,
    siteName,
    restore,
    login,
    login2FA,
    register,
    logout,
    refreshUser,
    setAuth
  }
})
