import type { Component } from 'vue'
import type { RouteRecordRaw } from 'vue-router'

export type ExtensionLocale = 'en' | 'zh'

export interface AdminNavigationContribution {
  path: string
  labelKey: string
  icon: string
  order?: number
  hideInSimpleMode?: boolean
}

export interface UIContribution {
  slot: string
  component: Component
  order?: number
}

export interface AdminExtension {
  name: string
  routes?: RouteRecordRaw[]
  navigation?: AdminNavigationContribution[]
  messages?: Partial<Record<ExtensionLocale, Record<string, unknown>>>
  contributions?: UIContribution[]
}

const extensions: AdminExtension[] = []

export function registerAdminExtension(extension: AdminExtension): void {
  if (extensions.some((item) => item.name === extension.name)) {
    throw new Error(`Duplicate admin extension: ${extension.name}`)
  }
  extensions.push(extension)
  extensions.sort((a, b) => a.name.localeCompare(b.name))
}

export function getAdminExtensionRoutes(): RouteRecordRaw[] {
  return extensions.flatMap((extension) => extension.routes ?? [])
}

export function getAdminExtensionNavigation(): AdminNavigationContribution[] {
  return extensions
    .flatMap((extension) => extension.navigation ?? [])
    .sort((a, b) => (a.order ?? 0) - (b.order ?? 0) || a.path.localeCompare(b.path))
}

export function getAdminExtensionMessages(locale: ExtensionLocale): Record<string, unknown>[] {
  return extensions
    .map((extension) => extension.messages?.[locale])
    .filter((messages): messages is Record<string, unknown> => Boolean(messages))
}

export function getUIContributions(slot: string): UIContribution[] {
  return extensions
    .flatMap((extension) => extension.contributions ?? [])
    .filter((contribution) => contribution.slot === slot)
    .sort((a, b) => (a.order ?? 0) - (b.order ?? 0))
}
