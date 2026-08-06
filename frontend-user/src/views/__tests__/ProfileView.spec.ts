// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import ProfileView from '../ProfileView.vue'

const { getWalletSummary, profile, totpStatus } = vi.hoisted(() => ({
  getWalletSummary: vi.fn(),
  profile: vi.fn(),
  totpStatus: vi.fn()
}))

vi.mock('@/api', () => ({
  authApi: { me: vi.fn() },
  financeApi: { getWalletSummary },
  userApi: { profile, totpStatus }
}))

async function mountProfile() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/profile', component: ProfileView }]
  })
  await router.push('/profile')
  await router.isReady()

  const wrapper = mount(ProfileView, {
    global: {
      plugins: [pinia, router],
      stubs: {
        AppIcon: true,
        BaseDialog: true,
        ConfirmDialog: true,
        Panel: {
          props: ['title'],
          template: '<section :data-title="title"><slot name="actions" /><slot /></section>'
        },
        StateBlock: true,
        StatusBadge: true,
        UserShell: { template: '<div><slot name="topbar-actions" /><slot /></div>' }
      }
    }
  })
  await flushPromises()
  return wrapper
}

describe('ProfileView account information', () => {
  beforeEach(() => {
    localStorage.clear()
    profile.mockReset()
    profile.mockResolvedValue({
      id: 2,
      email: 'user@example.com',
      username: '测试用户',
      role: 'user',
      status: 'active',
      balance: 111,
      concurrency: 1,
      rpm_limit: 0,
      preferred_language: 'zh-CN',
      ui_theme: 'light'
    })
    getWalletSummary.mockReset()
    getWalletSummary.mockResolvedValue({
      cash_wallet: { available: '28.50', frozen: '0', currency: 'USD' },
      token_wallet: { available: '111', frozen: '0', currency: 'USD' },
      withdrawable_amount: '28.50',
      withdrawal_currency: 'CNY',
      withdrawal_exchange_rate: '7.15',
      withdrawal_min_amount: '1',
      withdrawal_max_amount: '50000'
    })
    totpStatus.mockReset()
    totpStatus.mockResolvedValue({ feature_enabled: false, enabled: false })
  })

  it('shows the cash wallet balance without concurrency, RPM, or language rows', async () => {
    const wrapper = await mountProfile()
    const accountPanel = wrapper.get('[data-title="账户信息"]')

    expect(getWalletSummary).toHaveBeenCalledOnce()
    expect(accountPanel.text()).toContain('资金钱包余额$28.50')
    expect(accountPanel.text()).not.toContain('并发')
    expect(accountPanel.text()).not.toContain('RPM')
    expect(accountPanel.text()).not.toContain('默认语言')
  })
})
