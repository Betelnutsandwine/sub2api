// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import RechargeView from '../RechargeView.vue'
import rechargeViewSource from '../RechargeView.vue?raw'

const { billing, checkoutInfo, createOrder, getOrder, getOverview, history, myOrders, redeem, redeemPersonal } = vi.hoisted(() => ({
  billing: vi.fn(),
  checkoutInfo: vi.fn(),
  createOrder: vi.fn(),
  getOrder: vi.fn(),
  getOverview: vi.fn(),
  history: vi.fn(),
  myOrders: vi.fn(),
  redeem: vi.fn(),
  redeemPersonal: vi.fn()
}))

vi.mock('@/api', () => ({
  organizationsApi: { billing, redeem },
  paymentApi: { checkoutInfo, createOrder, getOrder, myOrders },
  redeemApi: { history, redeem: redeemPersonal },
  userConsoleApi: { getOverview }
}))

function billingOverview(balance: number) {
  return {
    organization_id: 1,
    balance,
    frozen_balance: 0,
    subscriptions: [],
    transactions: [],
    analytics: {
      today_spend_usd: 2,
      month_spend_usd: 10,
      previous_comparable_usd: 8,
      average_daily_spend_7d_usd: 2,
      projected_month_end_usd: 20,
      balance_available_days: 50
    }
  }
}

const checkout = {
  methods: {},
  global_min: 1,
  global_max: 1000,
  plans: [],
  balance_disabled: false,
  balance_recharge_multiplier: 1,
  recharge_fee_rate: 0,
  help_text: '',
  help_image_url: ''
}

describe('RechargeView redemption', () => {
  beforeEach(() => {
    billing.mockReset()
    billing.mockResolvedValue(billingOverview(100))
    checkoutInfo.mockReset()
    checkoutInfo.mockResolvedValue(checkout)
    myOrders.mockReset()
    myOrders.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 8, pages: 1 })
    redeem.mockReset()
    redeem.mockResolvedValue(billingOverview(150))
    redeemPersonal.mockReset()
    redeemPersonal.mockResolvedValue(undefined)
    history.mockReset()
    history.mockResolvedValue({ items: [] })
    getOverview.mockReset()
  })

  it('keeps personal redemption history but moves the redemption form out of recharge', async () => {
    const personalOverview = (balance: number) => ({
      user: {
        id: 2,
        email: 'user@example.com',
        username: 'user',
        role: 'user',
        balance,
        concurrency: 1,
        status: 'active'
      },
      stats: { today_actual_cost: 1 }
    })
    getOverview.mockResolvedValue(personalOverview(50))
    history.mockResolvedValue({ items: [] })

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/recharge', component: RechargeView }]
    })
    await router.push('/recharge')
    await router.isReady()
    const wrapper = mount(RechargeView, {
      global: {
        plugins: [createPinia(), router],
        stubs: {
          AppIcon: true,
          BaseDialog: { template: '<div><slot /></div>' },
          StatusBadge: true,
          UserShell: { template: '<div><slot name="topbar-actions" /><slot /></div>' }
        }
      }
    })
    await flushPromises()

    expect(wrapper.find('#account-redeem-code').exists()).toBe(false)
    expect(wrapper.text()).toContain('$50.00')
    expect(wrapper.text()).not.toContain('充值未到账')
    expect(history).toHaveBeenCalledWith(8)
    expect(redeemPersonal).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('shows recent personal redemption types, values, masked codes, and admin notes', async () => {
    getOverview.mockResolvedValue({
      user: { id: 2, email: 'user@example.com', username: 'user', role: 'user', balance: 50, concurrency: 1, status: 'active' },
      stats: { today_actual_cost: 1 }
    })
    history.mockResolvedValue({
      items: [
        { id: 21, type: 'balance', value: 20.5, used_at: '2026-07-28T12:00:00Z', code_preview: 'BALANCE-...', validity_days: 30 },
        { id: 20, type: 'admin_balance', value: -3.25, used_at: '2026-07-28T11:00:00Z', code_preview: 'ADMIN-CO...', notes: '人工冲正', validity_days: 30 },
        { id: 19, type: 'subscription', value: 0, used_at: '2026-07-28T10:00:00Z', code_preview: 'SUBSCRIB...', group_id: 5, group_name: '专业套餐', validity_days: 60 }
      ]
    })

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/recharge', component: RechargeView }]
    })
    await router.push('/recharge')
    await router.isReady()
    const wrapper = mount(RechargeView, {
      global: {
        plugins: [createPinia(), router],
        stubs: {
          AppIcon: true,
          BaseDialog: { template: '<div><slot /></div>' },
          StatusBadge: true,
          UserShell: { template: '<div><slot name="topbar-actions" /><slot /></div>' }
        }
      }
    })
    await flushPromises()

    await wrapper.get('#redemptions-tab').trigger('click')

    expect(wrapper.text()).toContain('余额兑换')
    expect(wrapper.text()).toContain('+$20.50')
    expect(wrapper.text()).toContain('兑换码 BALANCE-...')
    expect(wrapper.text()).toContain('管理员扣减余额')
    expect(wrapper.text()).toContain('-$3.25')
    expect(wrapper.text()).toContain('人工冲正')
    expect(wrapper.text()).toContain('套餐兑换')
    expect(wrapper.text()).toContain('60 天')
    expect(wrapper.text()).toContain('专业套餐')
    wrapper.unmount()
  })

  it('keeps redemption history failures isolated and retries only that history', async () => {
    getOverview.mockResolvedValue({
      user: { id: 2, email: 'user@example.com', username: 'user', role: 'user', balance: 50, concurrency: 1, status: 'active' },
      stats: { today_actual_cost: 1 }
    })
    history
      .mockRejectedValueOnce(new Error('兑换记录网络异常'))
      .mockResolvedValueOnce({ items: [] })

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/recharge', component: RechargeView }]
    })
    await router.push('/recharge')
    await router.isReady()
    const wrapper = mount(RechargeView, {
      global: {
        plugins: [createPinia(), router],
        stubs: {
          AppIcon: true,
          BaseDialog: { template: '<div><slot /></div>' },
          StatusBadge: true,
          UserShell: { template: '<div><slot name="topbar-actions" /><slot /></div>' }
        }
      }
    })
    await flushPromises()

    expect(wrapper.text()).toContain('充值资金钱包')
    expect(wrapper.text()).toContain('Token 钱包余额')
    expect(wrapper.text()).toContain('充值本金进入资金钱包，可提现或转入 Token 钱包')
    await wrapper.get('#redemptions-tab').trigger('click')
    expect(wrapper.text()).toContain('兑换记录加载失败')
    expect(wrapper.text()).toContain('兑换记录网络异常')

    const retry = wrapper.findAll('button').find((button) => button.text() === '重试')
    expect(retry).toBeDefined()
    await retry!.trigger('click')
    await flushPromises()

    expect(history).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('暂无兑换记录')
    wrapper.unmount()
  })

  it('loads the enterprise checkout and keeps redemption in the enterprise account', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/organizations/:organizationId/recharge', component: RechargeView }]
    })
    await router.push('/organizations/1/recharge')
    await router.isReady()
    const wrapper = mount(RechargeView, {
      global: {
        plugins: [createPinia(), router],
        stubs: {
          AppIcon: true,
          BaseDialog: { template: '<div><slot /></div>' },
          StatusBadge: true,
          UserShell: { template: '<div><slot name="topbar-actions" /><slot /></div>' }
        }
      }
    })
    await flushPromises()

    expect(billing).toHaveBeenCalledWith(1)
    expect(checkoutInfo).toHaveBeenCalledWith(1)
    expect(getOverview).not.toHaveBeenCalled()
    expect(history).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('为企业补充可用额度')
    expect(wrapper.text()).toContain('企业可用余额')
    expect(wrapper.text()).toContain('$100.00')

    await wrapper.get('#organization-redeem-code').setValue('ORG-CODE')
    await wrapper.get('.redeemForm').trigger('submit')
    await flushPromises()

    expect(redeem).toHaveBeenCalledWith(1, 'ORG-CODE')
    expect(wrapper.text()).toContain('$150.00')
    wrapper.unmount()
  })

  it('keeps dark-theme selectors attached to recharge elements', () => {
    expect(rechargeViewSource).not.toContain(':global(:root[data-theme="dark"])')
    expect(rechargeViewSource).toContain(':global(:root[data-theme="dark"] .purchaseSection)')
    expect(rechargeViewSource).toContain(':global(:root[data-theme="dark"] .amountCard .planMeta)')
  })

  it('keeps personal subscription plans out of recharge', async () => {
    getOverview.mockResolvedValue({
      user: { id: 2, email: 'user@example.com', username: 'user', role: 'user', balance: 101, concurrency: 1, status: 'active' },
      stats: { today_actual_cost: 0 }
    })
    checkoutInfo.mockResolvedValue({
      ...checkout,
      plans: [{ id: 1, group_id: 2, name: '月套餐', price: 100, validity_days: 30, validity_unit: 'day' }]
    })

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/recharge', component: RechargeView }]
    })
    await router.push('/recharge')
    await router.isReady()
    const wrapper = mount(RechargeView, {
      global: {
        plugins: [createPinia(), router],
        stubs: {
          AppIcon: true,
          BaseDialog: { template: '<div><slot /></div>' },
          StatusBadge: true,
          UserShell: { template: '<div><slot name="topbar-actions" /><slot /></div>' }
        }
      }
    })
    await flushPromises()

    expect(wrapper.text()).not.toContain('月套餐')
    expect(wrapper.text()).toContain('购买套餐请前往独立的套餐中心')
    expect(wrapper.text()).toContain('Token 钱包余额')
    expect(wrapper.text()).toContain('$101.00')
    wrapper.unmount()
  })
})
