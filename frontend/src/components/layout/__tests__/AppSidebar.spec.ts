import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { describe, expect, it } from 'vitest'

const componentPath = resolve(dirname(fileURLToPath(import.meta.url)), '../AppSidebar.vue')
const componentSource = readFileSync(componentPath, 'utf8')

describe('AppSidebar custom SVG styles', () => {
  it('does not override uploaded SVG fill or stroke colors', () => {
    expect(componentSource).toContain('.sidebar-svg-icon {')
    expect(componentSource).toContain('color: currentColor;')
    expect(componentSource).toContain('display: block;')
    expect(componentSource).not.toContain('stroke: currentColor;')
    expect(componentSource).not.toContain('fill: none;')
  })
})

describe('AppSidebar scroll position persistence', () => {
  it('binds a template ref to the sidebar nav element', () => {
    expect(componentSource).toContain('ref="sidebarNavRef"')
    expect(componentSource).toContain('sidebar-nav')
  })

  it('declares sidebarNavRef in script setup', () => {
    expect(componentSource).toContain("const sidebarNavRef = ref<HTMLElement | null>(null)")
  })

  it('saves scroll position on beforeUnmount', () => {
    expect(componentSource).toContain('onBeforeUnmount')
    expect(componentSource).toContain('appStore.sidebarScrollTop')
    expect(componentSource).toContain('sidebarNavRef.value.scrollTop')
  })

  it('restores scroll position on mount', () => {
    expect(componentSource).toContain('onMounted')
    expect(componentSource).toContain('appStore.sidebarScrollTop')
    expect(componentSource).toContain('nextTick')
  })
})

describe('AppSidebar branding', () => {
  it('shows the site name without a version badge', () => {
    expect(componentSource).toContain('{{ siteName }}')
    expect(componentSource).not.toContain('VersionBadge')
    expect(componentSource).not.toContain('siteVersion')
  })

  it('shows the site logo without an outer frame', () => {
    const sidebarLogoClassMatch = componentSource.match(/class="sidebar-logo ([^"]+)"/)
    const sidebarLogoClasses = sidebarLogoClassMatch?.[1].split(' ') ?? []

    expect(sidebarLogoClassMatch).not.toBeNull()
    expect(sidebarLogoClasses).not.toContain('border')
    expect(sidebarLogoClasses).not.toContain('border-primary-400/30')
    expect(sidebarLogoClasses).not.toContain('bg-dark-950')
    expect(sidebarLogoClasses).not.toContain('shadow-glow')
  })
})

describe('AppSidebar extension navigation', () => {
  it('renders admin and user extension entries in dedicated sections', () => {
    expect(componentSource).toContain("{{ t('nav.extensions') }}")
    expect(componentSource).toContain('v-for="item in adminExtensionNavItems"')
    expect(componentSource).toContain('v-for="item in userExtensionNavItems"')
    expect(componentSource).not.toContain('...getAdminExtensionNavigation()')
  })

  it('keeps custom pages out of the regular account and admin navigation', () => {
    const buildSelfNavItemsSource = componentSource.match(/function buildSelfNavItems[\s\S]*?\n}\n\n\/\/ finalizeNav/)?.[0] ?? ''
    const adminNavItemsSource = componentSource.match(/const adminNavItems[\s\S]*?\n}\)\n\nfunction toggleSidebar/)?.[0] ?? ''

    expect(buildSelfNavItemsSource).not.toContain('customMenuItemsForUser')
    expect(adminNavItemsSource).not.toContain('customMenuItemsForAdmin')
    expect(componentSource).toContain('customMenuItemsForUser.value.map(mapCustomMenuItem)')
    expect(componentSource).toContain('customMenuItemsForAdmin.value.map(mapCustomMenuItem)')
  })

  it('groups finance withdrawals and trading under extensions', () => {
    const extensionNavItemsSource = componentSource.match(/const adminExtensionNavItems[\s\S]*?\n}\)\n\n\/\/ Admin navigation items/)?.[0] ?? ''
    const adminNavItemsSource = componentSource.match(/const adminNavItems[\s\S]*?\n}\)\n\nfunction toggleSidebar/)?.[0] ?? ''

    expect(extensionNavItemsSource).toContain("path: '/admin/extensions/settings'")
    expect(extensionNavItemsSource).toContain("path: '/admin/finance/withdrawals'")
    expect(extensionNavItemsSource).toContain("path: '/admin/trading'")
    expect(extensionNavItemsSource).toContain("path: '/admin/trading/orders'")
    expect(adminNavItemsSource).not.toContain("path: '/admin/finance/withdrawals'")
    expect(adminNavItemsSource).not.toContain("path: '/admin/trading'")
  })
})
