export function money(value?: number | null, digits = 2): string {
  return `$${Number(value || 0).toFixed(digits)}`
}

export function numberCompact(value?: number | null): string {
  const next = Number(value || 0)
  if (next >= 1000000) {
    return `${(next / 1000000).toFixed(1)}M`
  }
  if (next >= 1000) {
    return `${(next / 1000).toFixed(1)}K`
  }
  return String(next)
}

export function dateTime(value?: string | null): string {
  if (!value) {
    return '-'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  return date.toLocaleString()
}

export function dateOnly(value?: string | null): string {
  if (!value) {
    return '-'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  return date.toLocaleDateString()
}

export function percent(value?: number | null): string {
  return `${Number(value || 0).toFixed(1)}%`
}

const CHINESE_ERROR_MESSAGES: Record<number, string> = {
  0: '网络连接失败，请检查网络后重试。',
  400: '请求参数有误，请检查后重试。',
  401: '登录状态无效或已过期，请重新登录。',
  403: '当前账号没有权限执行此操作。',
  404: '请求的内容不存在或已被删除。',
  409: '当前数据已发生变化，请刷新后重试。',
  413: '提交的内容过大，请调整后重试。',
  422: '提交的内容不符合要求，请检查后重试。',
  429: '操作过于频繁，请稍后重试。'
}

function errorFallback(status?: number): string {
  if (status != null && CHINESE_ERROR_MESSAGES[status]) {
    return CHINESE_ERROR_MESSAGES[status]
  }
  if (status != null && status >= 500) {
    return '服务暂时不可用，请稍后重试。'
  }
  return '请求失败，请稍后重试。'
}

export function toChineseErrorMessage(message: unknown, status?: number, fallback?: string): string {
  const text = typeof message === 'string' ? message.trim() : ''
  if (text && /[\u3400-\u9fff]/u.test(text)) {
    return text
  }

  const fallbackText = typeof fallback === 'string' ? fallback.trim() : ''
  if (fallbackText && /[\u3400-\u9fff]/u.test(fallbackText)) {
    return fallbackText
  }

  return errorFallback(status)
}

export function toChineseResponseMessage(message: unknown, fallback: string): string {
  const text = typeof message === 'string' ? message.trim() : ''
  return text && /[\u3400-\u9fff]/u.test(text) ? text : fallback
}

export function errorMessage(error: unknown, fallback?: string): string {
  if (error && typeof error === 'object') {
    const detail = error as { message?: unknown; status?: unknown }
    const status = typeof detail.status === 'number' ? detail.status : undefined
    return toChineseErrorMessage(detail.message, status, fallback)
  }
  return fallback || '请求失败，请稍后重试。'
}
