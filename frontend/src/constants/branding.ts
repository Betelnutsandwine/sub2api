export const DEFAULT_SITE_NAME = '童木'
export const DEFAULT_SITE_SUBTITLE = 'TokenRong'
export const DEFAULT_SITE_LOGO = '/logo.png'

export function resolveSiteName(value?: string | null): string {
  const trimmed = typeof value === 'string' ? value.trim() : ''
  return trimmed || DEFAULT_SITE_NAME
}

export function resolveSiteSubtitle(value?: string | null): string {
  const trimmed = typeof value === 'string' ? value.trim() : ''
  return trimmed || DEFAULT_SITE_SUBTITLE
}
