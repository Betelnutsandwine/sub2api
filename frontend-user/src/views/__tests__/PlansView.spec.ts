// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import PlansView from '../PlansView.vue'
import plansViewSource from '../PlansView.vue?raw'

const { checkoutInfo, createOrder, getWalletSummary, listSubscriptions, purchasePlanWithCashWallet } = vi.hoisted(() => ({
  checkoutInfo: vi.fn(),
  createOrder: vi.fn(),
  getWalletSummary: vi.fn(),
  listSubscriptions: vi.fn(),
  purchasePlanWithCashWallet: vi.fn()
}))

vi.mock('@/api', () => ({
  financeApi: { getWalletSummary },
  paymentApi: { checkoutInfo, createOrder, purchasePlanWithCashWallet },
  subscriptionApi: { list: listSubscriptions }
}))

const walletSummary = (cash = '500') => ({
  cash_wallet: { available: cash, frozen: '0', currency: 'CNY' },
  token_wallet: { available: '50', frozen: '0', currency: 'CNY' },
  withdrawable_amount: cash
})

const checkout = {
  methods: {
    alipay: { payment_type: 'alipay', currency: 'CNY', fee_rate: 0, daily_limit: 0, single_min: 1, single_max: 1000 }
  },
  global_min: 1,
  global_max: 1000,
  plans: [{
    id: 3,
    group_id: 7,
    group_name: '高速通道',
    name: '150G 包月套餐',
    description: '适合日常稳定使用',
    price: 30,
    validity_days: 1,
    validity_unit: 'month',
    features: ['高速节点', '多设备支持']
  }],
  balance_disabled: false,
  balance_recharge_multiplier: 1,
  subscription_usd_to_cny_rate: 7,
  recharge_fee_rate: 0,
  help_text: '',
  help_image_url: ''
}

const subscriptions = [{
  id: 11,
  group_id: 7,
  starts_at: '2026-07-31T00:00:00Z',
  expires_at: '2026-08-31T00:00:00Z',
  status: 'active',
  daily_usage_usd: 3,
  weekly_usage_usd: 10,
  monthly_usage_usd: 18,
  created_at: '2026-07-31T00:00:00Z',
  group: {
    id: 7,
    name: '高速通道',
    daily_limit_usd: 20,
    weekly_limit_usd: null,
    monthly_limit_usd: 150
  }
}]

async function mountView() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/plans', component: PlansView },
      { path: '/recharge', component: { template: '<div />' } }
    ]
  })
  await router.push('/plans')
  await router.isReady()
  const wrapper = mount(PlansView, {
    global: {
      plugins: [createPinia(), router],
      stubs: {
        AppIcon: true,
        UserShell: { template: '<div><slot name="topbar-actions"/><slot/></div>' },
        BaseDialog: { props: ['open'], template: '<div v-if="open"><slot/><slot name="footer"/></div>' }
      }
    }
  })
  await flushPromises()
  return wrapper
}

describe('PlansView', () => {
  beforeEach(() => {
    localStorage.clear()
    checkoutInfo.mockReset()
    checkoutInfo.mockResolvedValue(checkout)
    createOrder.mockReset()
    createOrder.mockResolvedValue({ order_id: 20, payment_type: 'alipay', status: 'pending', pay_url: 'https://pay.example.test', expires_at: '2026-08-01T00:00:00Z' })
    getWalletSummary.mockReset()
    getWalletSummary.mockResolvedValue(walletSummary())
    listSubscriptions.mockReset()
    listSubscriptions.mockResolvedValue(subscriptions)
    purchasePlanWithCashWallet.mockReset()
    purchasePlanWithCashWallet.mockResolvedValue({
      order_id: 18,
      plan_id: 3,
      plan_name: '150G 包月套餐',
      amount: 210,
      currency: 'CNY',
      balance_after: 290,
      subscription_id: 11,
      subscription_expires_at: '2026-08-31T00:00:00Z',
      extended: false
    })
  })

  it('shows plans separately and purchases with the cash wallet', async () => {
    const wrapper = await mountView()

    expect(wrapper.text()).toContain('套餐购买已从充值中独立出来')
    expect(wrapper.text()).toContain('我的套餐')
    expect(wrapper.text()).toContain('高速通道')
    expect(wrapper.text()).toContain('每日额度')
    expect(wrapper.text()).toContain('$3.00 / $20.00')
    expect(wrapper.text()).toContain('150G 包月套餐')
    expect(wrapper.text()).toContain('资金钱包余额')
    await wrapper.get('.buyButton').trigger('click')
    await wrapper.findAll('button').find((button) => button.text() === '确认购买')!.trigger('click')
    await flushPromises()

    expect(purchasePlanWithCashWallet).toHaveBeenCalledWith(3, expect.stringMatching(/^plan-/))
    expect(createOrder).not.toHaveBeenCalled()
    expect(getWalletSummary).toHaveBeenCalledTimes(2)
    expect(listSubscriptions).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('shows an empty state when no plans have been purchased', async () => {
    listSubscriptions.mockResolvedValue([])
    const wrapper = await mountView()

    expect(wrapper.text()).toContain('还没有购买套餐')
    expect(wrapper.text()).toContain('购买成功后会显示在这里')
    wrapper.unmount()
  })

  it('prevents cash wallet purchase when the cash balance is short', async () => {
    getWalletSummary.mockResolvedValue(walletSummary('100'))
    const wrapper = await mountView()

    await wrapper.get('.buyButton').trigger('click')

    expect(wrapper.text()).toContain('资金钱包还差 ¥110.00')
    expect(wrapper.findAll('button').find((button) => button.text() === '确认购买')!.attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('keeps direct online payment available', async () => {
    const wrapper = await mountView()
    await wrapper.get('.buyButton').trigger('click')
    await wrapper.findAll('button').find((button) => button.text().includes('支付宝'))!.trigger('click')
    await wrapper.findAll('button').find((button) => button.text() === '确认购买')!.trigger('click')
    await flushPromises()

    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({
      payment_type: 'alipay',
      order_type: 'subscription',
      plan_id: 3
    }))
    expect(purchasePlanWithCashWallet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('在线支付订单已创建')
    wrapper.unmount()
  })

  it('includes explicit dark-theme and narrow-screen styling', () => {
    expect(plansViewSource).toContain(':global(:root[data-theme="dark"] .plansHero)')
    expect(plansViewSource).toContain('grid-template-columns:repeat(3,minmax(280px,380px))')
    expect(plansViewSource).toContain('@media(max-width:380px)')
  })
})
