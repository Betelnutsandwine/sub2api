import { apiClient } from './client'
import type { AuthResponse, LoginRequest, LoginResponse, PublicSettings, RegisterRequest, RefreshTokenResponse, User } from '@/types'

export function isTotpRequired(response: LoginResponse): response is { requires_2fa: true; temp_token: string } {
  return 'requires_2fa' in response && response.requires_2fa === true
}

function persistAuth(response: AuthResponse) {
  localStorage.setItem('auth_token', response.access_token)
  if (response.refresh_token) {
    localStorage.setItem('refresh_token', response.refresh_token)
  }
  if (response.expires_in) {
    localStorage.setItem('token_expires_at', String(Date.now() + response.expires_in * 1000))
  }
  localStorage.setItem('auth_user', JSON.stringify(response.user))
}

export async function login(payload: LoginRequest): Promise<LoginResponse> {
  const { data } = await apiClient.post<LoginResponse>('/auth/login', payload)
  if (!isTotpRequired(data)) {
    persistAuth(data)
  }
  return data
}

export async function login2FA(tempToken: string, totpCode: string): Promise<AuthResponse> {
  const { data } = await apiClient.post<AuthResponse>('/auth/login/2fa', {
    temp_token: tempToken,
    totp_code: totpCode
  })
  persistAuth(data)
  return data
}

export async function register(payload: RegisterRequest): Promise<AuthResponse> {
  const { data } = await apiClient.post<AuthResponse>('/auth/register', payload)
  persistAuth(data)
  return data
}

export async function me(): Promise<User> {
  const { data } = await apiClient.get<User>('/auth/me')
  return data
}

export async function refreshToken(): Promise<RefreshTokenResponse> {
  const refresh = localStorage.getItem('refresh_token')
  const { data } = await apiClient.post<RefreshTokenResponse>('/auth/refresh', { refresh_token: refresh })
  localStorage.setItem('auth_token', data.access_token)
  localStorage.setItem('refresh_token', data.refresh_token)
  localStorage.setItem('token_expires_at', String(Date.now() + data.expires_in * 1000))
  return data
}

export async function logout(): Promise<void> {
  const refresh = localStorage.getItem('refresh_token')
  if (refresh) {
    try {
      await apiClient.post('/auth/logout', { refresh_token: refresh })
    } catch {
      // local logout should still complete
    }
  }
  localStorage.removeItem('auth_token')
  localStorage.removeItem('refresh_token')
  localStorage.removeItem('auth_user')
  localStorage.removeItem('token_expires_at')
}

export async function publicSettings(): Promise<PublicSettings> {
  const { data } = await apiClient.get<PublicSettings>('/settings/public')
  return data
}

export async function sendVerifyCode(email: string): Promise<{ message: string; countdown: number }> {
  const { data } = await apiClient.post<{ message: string; countdown: number }>('/auth/send-verify-code', { email })
  return data
}
