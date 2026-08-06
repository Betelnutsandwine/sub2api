// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import UserShell from '../UserShell.vue'
import { useOrganizationStore } from '@/stores/organizations'
import type { Organization, OrganizationRole } from '@/types'

const { getTradingConfig, listAnnouncements, listInvitations } = vi.hoisted(() => ({
  getTradingConfig: vi.fn(),
  listAnnouncements: vi.fn(),
  listInvitations: vi.fn()
}))

vi.mock('@/api', () => ({
  announcementsApi: { list: listAnnouncements },
  organizationsApi: { myInvitations: listInvitations },
  tradingApi: { getConfig: getTradingConfig },
  userApi: { updateProfile: vi.fn() },
  authApi: { logout: vi.fn() }
}))

const baseOrganization: Organization = {
  id: 1,
  name: '示例企业',
  status: 'active',
  default_monthly_budget_usd: 100,
  default_rpm_limit: 60,
  max_members: 20,
  member_count: 3,
  role: 'owner',
  created_at: '2026-07-01T00:00:00Z'
}

async function mountForRole(role: OrganizationRole) {
  const pinia = createPinia()
  setActivePinia(pinia)
  const organizationStore = useOrganizationStore()
  organizationStore.items = [{ ...baseOrganization, role }]
  organizationStore.loaded = true
  organizationStore.enabled = true

  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/organizations/:organizationId/:section', component: { template: '<div />' } }]
  })
  await router.push('/organizations/1/billing')
  await router.isReady()

  const wrapper = mount(UserShell, {
    global: {
      plugins: [pinia, router],
      stubs: { AppIcon: true, WorkspaceSwitcher: true }
    }
  })
  await flushPromises()
  return wrapper
}

async function mountPersonalNavigation() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const organizationStore = useOrganizationStore()
  organizationStore.items = []
  organizationStore.loaded = true
  organizationStore.enabled = true

  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/wallet', component: { template: '<div />' } },
      { path: '/plans', component: { template: '<div />' } },
      { path: '/recharge', component: { template: '<div />' } },
      { path: '/:pathMatch(.*)*', component: { template: '<div />' } }
    ]
  })
  await router.push('/wallet')
  await router.isReady()

  const wrapper = mount(UserShell, {
    global: {
      plugins: [pinia, router],
      stubs: { AppIcon: true, WorkspaceSwitcher: true }
    }
  })
  await flushPromises()
  return wrapper
}

describe('UserShell organization recharge navigation', () => {
  beforeEach(() => {
    localStorage.clear()
    listAnnouncements.mockReset()
    listAnnouncements.mockResolvedValue([])
    listInvitations.mockReset()
    listInvitations.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 10, pages: 1 })
    getTradingConfig.mockReset()
    getTradingConfig.mockResolvedValue({ enabled: true })
    vi.stubGlobal('matchMedia', vi.fn(() => ({
      matches: false,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn()
    })))
  })

  it('shows enterprise recharge as a standalone menu for owners', async () => {
    const wrapper = await mountForRole('owner')

    expect(wrapper.find('a[href="/organizations/1/recharge"]').text()).toContain('企业充值')
    expect(wrapper.find('a[href="/organizations/1/billing"]').text()).toContain('企业财务')
    wrapper.unmount()
  })

  it.each<OrganizationRole>(['admin', 'member'])('hides enterprise recharge from %s users', async (role) => {
    const wrapper = await mountForRole(role)

    expect(wrapper.find('a[href="/organizations/1/recharge"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('keeps personal recharge inside the wallet instead of a standalone menu', async () => {
    const wrapper = await mountPersonalNavigation()

    expect(wrapper.find('a[href="/wallet"]').text()).toContain('资金钱包')
    expect(wrapper.find('a[href="/plans"]').text()).toContain('套餐中心')
    expect(wrapper.find('a[href="/recharge"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('hides the trading market when trading is disabled', async () => {
    getTradingConfig.mockResolvedValue({ enabled: false })

    const wrapper = await mountPersonalNavigation()

    expect(wrapper.find('a[href="/trading"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('shows the trading market when trading is enabled', async () => {
    const wrapper = await mountPersonalNavigation()

    expect(wrapper.find('a[href="/trading"]').text()).toContain('交易市场')
    wrapper.unmount()
  })
})
