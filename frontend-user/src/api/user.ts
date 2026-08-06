import { apiClient } from './client'
import type {
  TotpDisableRequest,
  TotpEnableRequest,
  TotpEnableResponse,
  TotpSetupRequest,
  TotpSetupResponse,
  TotpStatus,
  TotpVerificationMethod,
  User,
  UserAuthProvider
} from '@/types'

export async function profile(): Promise<User> {
  const { data } = await apiClient.get<User>('/user/profile')
  return data
}

export async function updateProfile(payload: {
  username?: string
  avatar_url?: string | null
  phone?: string
  company?: string
  preferred_language?: string
  ui_theme?: string
  balance_notify_enabled?: boolean
  balance_notify_threshold?: number | null
  call_anomaly_notify_enabled?: boolean
  recharge_notify_enabled?: boolean
  model_price_notify_enabled?: boolean
  system_maintenance_notify_enabled?: boolean
  api_security_notify_enabled?: boolean
}): Promise<User> {
  const { data } = await apiClient.put<User>('/user', payload)
  return data
}

export async function confirmAgreement(document: 'terms' | 'privacy' | 'platform_spec' | 'all'): Promise<User> {
  const { data } = await apiClient.post<User>(`/user/agreements/${document}/confirm`)
  return data
}

export async function changePassword(payload: { old_password: string; new_password: string }): Promise<void> {
  await apiClient.put('/user/password', payload)
}

export async function totpStatus(): Promise<TotpStatus> {
  const { data } = await apiClient.get<TotpStatus>('/user/totp/status')
  return data
}

export async function totpVerificationMethod(): Promise<TotpVerificationMethod> {
  const { data } = await apiClient.get<TotpVerificationMethod>('/user/totp/verification-method')
  return data
}

export async function sendTotpVerifyCode(): Promise<void> {
  await apiClient.post('/user/totp/send-code')
}

export async function initiateTotpSetup(payload?: TotpSetupRequest): Promise<TotpSetupResponse> {
  const { data } = await apiClient.post<TotpSetupResponse>('/user/totp/setup', payload || {})
  return data
}

export async function enableTotp(payload: TotpEnableRequest): Promise<TotpEnableResponse> {
  const { data } = await apiClient.post<TotpEnableResponse>('/user/totp/enable', payload)
  return data
}

export async function disableTotp(payload: TotpDisableRequest): Promise<void> {
  await apiClient.post('/user/totp/disable', payload)
}

export async function sendEmailBindingCode(email: string): Promise<void> {
  await apiClient.post('/user/account-bindings/email/send-code', { email })
}

export async function bindEmailIdentity(payload: {
  email: string
  verify_code: string
  password: string
}): Promise<User> {
  const { data } = await apiClient.post<User>('/user/account-bindings/email', payload)
  return data
}

export type BindableAuthProvider = Exclude<UserAuthProvider, 'email'>

export async function unbindAuthIdentity(provider: BindableAuthProvider): Promise<User> {
  const { data } = await apiClient.delete<User>(`/user/account-bindings/${provider}`)
  return data
}

export async function prepareOAuthBindAccessTokenCookie(): Promise<void> {
  if (!localStorage.getItem('auth_token')) {
    return
  }
  await apiClient.post('/auth/oauth/bind-token')
}

export async function startIdentityBinding(provider: BindableAuthProvider, redirectTo = '/profile'): Promise<void> {
  const { data } = await apiClient.post<{
    provider: string
    authorize_url: string
    method: string
    use_browser_redirect: boolean
  }>('/user/auth-identities/bind/start', {
    provider,
    redirect_to: redirectTo
  })

  await prepareOAuthBindAccessTokenCookie()
  window.location.href = data.authorize_url
}

export async function removeNotifyEmail(email: string): Promise<User> {
  const { data } = await apiClient.delete<User>('/user/notify-email', { data: { email } })
  return data
}

export async function toggleNotifyEmail(email: string, disabled: boolean): Promise<User> {
  const { data } = await apiClient.put<User>('/user/notify-email/toggle', { email, disabled })
  return data
}

export async function sendNotifyEmailCode(email: string): Promise<void> {
  await apiClient.post('/user/notify-email/send-code', { email })
}

export async function verifyNotifyEmail(email: string, code: string): Promise<User> {
  const { data } = await apiClient.post<User>('/user/notify-email/verify', { email, code })
  return data
}
