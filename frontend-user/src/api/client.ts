import axios, { type AxiosError, type AxiosInstance, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios'
import type { ApiResponse, RefreshTokenResponse } from '@/types'
import { toChineseErrorMessage } from '@/utils/format'
import { getAPIBaseURL } from './url'

export const apiClient: AxiosInstance = axios.create({
  baseURL: getAPIBaseURL(),
  withCredentials: true,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json'
  }
})

let isRefreshing = false
let subscribers: Array<(token: string) => void> = []

function subscribe(callback: (token: string) => void) {
  subscribers.push(callback)
}

function publish(token: string) {
  subscribers.forEach((callback) => callback(token))
  subscribers = []
}

function timezone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone
  } catch {
    return 'UTC'
  }
}

function locale(): string {
  return 'zh-CN'
}

apiClient.interceptors.request.use((config: InternalAxiosRequestConfig) => {
  const token = localStorage.getItem('auth_token')
  if (token && config.headers) {
    config.headers.Authorization = `Bearer ${token}`
  }
  if (config.headers) {
    config.headers['Accept-Language'] = locale()
  }
  if (config.method === 'get') {
    config.params = { ...(config.params || {}), timezone: timezone() }
  }
  return config
})

apiClient.interceptors.response.use(
  (response: AxiosResponse) => {
    const payload = response.data as ApiResponse<unknown>
    if (payload && typeof payload === 'object' && 'code' in payload) {
      if (payload.code === 0) {
        response.data = payload.data
        return response
      }
      return Promise.reject({
        status: response.status,
        code: payload.code,
        message: toChineseErrorMessage(payload.message, response.status),
        reason: payload.reason,
        metadata: payload.metadata
      })
    }
    return response
  },
  async (error: AxiosError<ApiResponse<unknown>>) => {
    if (error.code === 'ERR_CANCELED' || axios.isCancel(error)) {
      return Promise.reject(error)
    }

    const original = error.config as (InternalAxiosRequestConfig & { _retry?: boolean }) | undefined
    const status = error.response?.status
    const data = (typeof error.response?.data === 'object' && error.response?.data !== null
      ? error.response.data
      : {}) as Record<string, unknown>
    const url = String(error.config?.url || '')

    if (status === 401 && original && !original._retry) {
      const refreshToken = localStorage.getItem('refresh_token')
      const isAuthEndpoint = url.includes('/auth/login') || url.includes('/auth/register') || url.includes('/auth/refresh')
      if (refreshToken && !isAuthEndpoint) {
        if (isRefreshing) {
          return new Promise((resolve, reject) => {
            subscribe((token) => {
              if (!token) {
                reject({ status: 401, message: '登录已过期' })
                return
              }
              original._retry = true
              if (original.headers) {
                original.headers.Authorization = `Bearer ${token}`
              }
              resolve(apiClient(original))
            })
          })
        }

        original._retry = true
        isRefreshing = true
        try {
          const res = await axios.post<ApiResponse<RefreshTokenResponse>>(
            `${getAPIBaseURL()}/auth/refresh`,
            { refresh_token: refreshToken },
            { headers: { 'Content-Type': 'application/json' } }
          )
          if (res.data.code === 0 && res.data.data) {
            const refreshed = res.data.data
            localStorage.setItem('auth_token', refreshed.access_token)
            localStorage.setItem('refresh_token', refreshed.refresh_token)
            localStorage.setItem('token_expires_at', String(Date.now() + refreshed.expires_in * 1000))
            publish(refreshed.access_token)
            if (original.headers) {
              original.headers.Authorization = `Bearer ${refreshed.access_token}`
            }
            return apiClient(original)
          }
          throw new Error('refresh failed')
        } catch {
          publish('')
          localStorage.removeItem('auth_token')
          localStorage.removeItem('refresh_token')
          localStorage.removeItem('auth_user')
          localStorage.removeItem('token_expires_at')
          if (!window.location.pathname.includes('/login')) {
            window.location.href = '/login'
          }
        } finally {
          isRefreshing = false
        }
      }

      localStorage.removeItem('auth_token')
      localStorage.removeItem('refresh_token')
      localStorage.removeItem('auth_user')
      localStorage.removeItem('token_expires_at')
      if (!isAuthEndpoint && !window.location.pathname.includes('/login')) {
        window.location.href = '/login'
      }
    }

    return Promise.reject({
      status: status || 0,
      code: data.code,
      reason: data.reason,
      metadata: data.metadata,
      message: toChineseErrorMessage(data.message || data.detail || error.message, status || 0)
    })
  }
)

export default apiClient
