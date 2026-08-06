import { computed, ref } from 'vue'
import type { User } from '@/types'

export type ThemePreference = 'system' | 'light' | 'dark'
export type ResolvedTheme = 'light' | 'dark'

const THEME_STORAGE_KEY = 'theme_preference'
const LEGACY_THEME_STORAGE_KEY = 'theme'
const preference = ref<ThemePreference>('light')
const resolvedTheme = ref<ResolvedTheme>('light')
let initialized = false
let systemQuery: MediaQueryList | null = null

function validPreference(value: unknown): value is ThemePreference {
  return value === 'system' || value === 'light' || value === 'dark'
}

function cachedUserPreference(): ThemePreference | null {
  try {
    const raw = localStorage.getItem('auth_user')
    if (!raw) return null
    const user = JSON.parse(raw) as Pick<User, 'ui_theme'>
    return validPreference(user.ui_theme) ? user.ui_theme : null
  } catch {
    return null
  }
}

function systemTheme(): ResolvedTheme {
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

function applyResolvedTheme(theme: ResolvedTheme) {
  resolvedTheme.value = theme
  document.documentElement.dataset.theme = theme
  document.documentElement.classList.toggle('dark', theme === 'dark')
  document.documentElement.style.colorScheme = theme
}

function handleSystemThemeChange() {
  if (preference.value === 'system') applyResolvedTheme(systemTheme())
}

function updateSystemListener() {
  systemQuery ??= window.matchMedia?.('(prefers-color-scheme: dark)') || null
  systemQuery?.removeEventListener('change', handleSystemThemeChange)
  if (preference.value === 'system') systemQuery?.addEventListener('change', handleSystemThemeChange)
}

export function setThemePreference(next: ThemePreference, persist = true) {
  preference.value = next
  applyResolvedTheme(next === 'system' ? systemTheme() : next)
  updateSystemListener()
  if (persist) {
    localStorage.setItem(THEME_STORAGE_KEY, next)
    localStorage.setItem(LEGACY_THEME_STORAGE_KEY, resolvedTheme.value)
  }
}

export function initializeTheme() {
  if (initialized) return
  initialized = true
  const userPreference = cachedUserPreference()
  const cachedPreference = localStorage.getItem(THEME_STORAGE_KEY)
  const legacyPreference = localStorage.getItem(LEGACY_THEME_STORAGE_KEY)
  const initial = userPreference
    || (validPreference(cachedPreference) ? cachedPreference : null)
    || (validPreference(legacyPreference) ? legacyPreference : null)
    || 'light'
  setThemePreference(initial, false)
}

export function syncThemeFromUser(user: User | null) {
  if (!user || !validPreference(user.ui_theme)) return
  setThemePreference(user.ui_theme)
}

export function useTheme() {
  initializeTheme()
  return {
    preference,
    resolvedTheme,
    isDark: computed(() => resolvedTheme.value === 'dark'),
    setThemePreference,
    syncThemeFromUser
  }
}
