export function getAPIBaseURL(): string {
  return (import.meta.env.VITE_API_BASE_URL as string | undefined) || '/api/v1'
}

export function buildApiUrl(path: string): string {
  const base = getAPIBaseURL().replace(/\/$/, '')
  const normalized = path.startsWith('/') ? path : `/${path}`
  return `${base}${normalized}`
}
