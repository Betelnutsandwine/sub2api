export function internalRedirect(value: unknown, fallback = '/dashboard'): string {
  const candidate = Array.isArray(value) ? value[0] : value
  if (typeof candidate !== 'string' || !candidate.startsWith('/') || candidate.startsWith('//') || candidate.includes('\\')) {
    return fallback
  }

  try {
    const target = new URL(candidate, window.location.origin)
    if (target.origin !== window.location.origin) {
      return fallback
    }
    if (target.pathname === '/login' || target.pathname === '/register') {
      return fallback
    }
    return `${target.pathname}${target.search}${target.hash}`
  } catch {
    return fallback
  }
}
