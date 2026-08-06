// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import WalletView from '../WalletView.vue'
import { useNotificationStore } from '@/stores/notifications'

const { getPaymentPasswordStatus, getWalletSummary, getWalletTransactions, getWithdrawals, allocateToToken, createWithdrawal, redeem, me } = vi.hoisted(() => ({
  getPaymentPasswordStatus: vi.fn(),
  getWalletSummary: vi.fn(),
  getWalletTransactions: vi.fn(),
  getWithdrawals: vi.fn(),
  allocateToToken: vi.fn(),
  createWithdrawal: vi.fn(),
  redeem: vi.fn(),
  me: vi.fn()
}))

vi.mock('@/api', () => ({
  financeApi: {
    getPaymentPasswordStatus,
    getWalletSummary,
    getWalletTransactions,
    getWithdrawals,
    sendPaymentPasswordCode: vi.fn(),
    setPaymentPassword: vi.fn(),
    resetPaymentPassword: vi.fn(),
    changePaymentPassword: vi.fn(),
    allocateToToken,
    createWithdrawal,
    cancelWithdrawal: vi.fn()
  },
  redeemApi: { redeem },
  authApi: { me }
}))

function summary(tokenBalance: string) {
  return {
    cash_wallet: { available: '0', frozen: '0', currency: 'USD' },
    token_wallet: { available: tokenBalance, frozen: '0', currency: 'USD' },
    withdrawable_amount: '0',
    withdrawal_enabled: true,
    withdrawal_currency: 'CNY',
    withdrawal_exchange_rate: '7.15',
    withdrawal_min_amount: '1',
    withdrawal_max_amount: '50000'
  }
}

async function mountWallet() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/wallet', component: WalletView },
      { path: '/plans', component: { template: '<div />' } },
      { path: '/recharge', component: { template: '<div />' } },
      { path: '/usage', component: { template: '<div />' } }
    ]
  })
  await router.push('/wallet')
  await router.isReady()

  const wrapper = mount(WalletView, {
    global: {
      plugins: [pinia, router],
      stubs: {
        AppIcon: true,
        Panel: { template: '<section><slot /></section>' },
        StateBlock: true,
        StatusBadge: true,
        UserShell: { template: '<div><slot name="topbar-actions" /><slot /></div>' },
        BaseDialog: {
          props: ['open'],
          template: '<div v-if="open" class="dialog"><slot /><slot name="footer" /></div>'
        }
      }
    }
  })
  await flushPromises()
  return wrapper
}

describe('WalletView redemption', () => {
  beforeEach(() => {
    localStorage.clear()
    getPaymentPasswordStatus.mockReset()
    getPaymentPasswordStatus.mockResolvedValue({ is_set: false, is_locked: false })
    getWalletSummary.mockReset()
    getWalletSummary.mockResolvedValue(summary('111'))
    getWalletTransactions.mockReset()
    getWalletTransactions.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20, pages: 1 })
    getWithdrawals.mockReset()
    getWithdrawals.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20, pages: 1 })
    allocateToToken.mockReset()
    allocateToToken.mockResolvedValue({})
    createWithdrawal.mockReset()
    redeem.mockReset()
    me.mockReset()
    me.mockResolvedValue({ id: 2, email: 'user@example.com', username: 'user', role: 'user', balance: 131, concurrency: 1, status: 'active' })
  })

  it('redeems a balance code from the Token wallet and refreshes wallet balances', async () => {
    getWalletSummary
      .mockResolvedValueOnce(summary('111'))
      .mockResolvedValueOnce(summary('131'))
    redeem.mockResolvedValue({ id: 1, type: 'balance', value: 20, status: 'used', validity_days: 0 })

    const wrapper = await mountWallet()

    expect(wrapper.text()).toContain('$111.00')
    expect(wrapper.text()).toContain('约 ¥0.00')
    expect(wrapper.get('a[href="/plans"]').text()).toContain('购买套餐')
    const withdrawalButton = wrapper.findAll('button').find((button) => button.text().includes('申请提现'))
    const allocationButton = wrapper.findAll('button').find((button) => button.text().includes('转入 Token'))
    expect(withdrawalButton?.attributes('disabled')).toBeUndefined()
    expect(allocationButton?.attributes('disabled')).toBeUndefined()
    expect(withdrawalButton?.attributes('title')).toContain('设置支付密码')
    expect(allocationButton?.attributes('title')).toContain('设置支付密码')
    const openButton = wrapper.findAll('button').find((button) => button.text().includes('兑换码'))
    expect(openButton).toBeDefined()
    await openButton!.trigger('click')
    await wrapper.get('input[placeholder="请输入个人兑换码"]').setValue('BALANCE-CODE')
    const submitButton = wrapper.findAll('.dialog button').find((button) => button.text().includes('立即兑换'))
    expect(submitButton).toBeDefined()
    await submitButton!.trigger('click')
    await flushPromises()

    expect(redeem).toHaveBeenCalledWith('BALANCE-CODE')
    expect(getWalletSummary).toHaveBeenCalledTimes(2)
    expect(me).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('$131.00')
    expect(useNotificationStore().notifications.at(-1)?.message).toContain('已进入 Token 钱包')

    await allocationButton!.trigger('click')
    expect(wrapper.find('input[autocomplete="one-time-code"]').exists()).toBe(true)
    expect(useNotificationStore().notifications.at(-1)?.message).toContain('设置支付密码')
    wrapper.unmount()
  })

  it('accepts a CNY payout amount and previews the USD wallet debit', async () => {
    getPaymentPasswordStatus.mockResolvedValue({ is_set: true, is_locked: false, status: 'active' })
    const wrapper = await mountWallet()

    const withdrawalButton = wrapper.findAll('button').find((button) => button.text().includes('申请提现'))
    expect(withdrawalButton).toBeDefined()
    await withdrawalButton!.trigger('click')

    expect(wrapper.text()).toContain('到账金额（CNY）')
    expect(wrapper.text()).toContain('1 USD = ¥7.15')
    await wrapper.get('input[placeholder="0.00"]').setValue('100')
    expect(wrapper.text()).toContain('预计扣减 $13.99')
    wrapper.unmount()
  })

  it('hides the withdrawal action when manual withdrawals are disabled', async () => {
    getWalletSummary.mockResolvedValue({ ...summary('111'), withdrawal_enabled: false })

    const wrapper = await mountWallet()

    expect(wrapper.findAll('button').some((button) => button.text().includes('申请提现'))).toBe(false)
    expect(wrapper.text()).not.toContain('提现记录')
    expect(wrapper.text()).not.toContain('暂无提现申请')
    expect(wrapper.text()).not.toContain('约 ¥0.00')
    wrapper.unmount()
  })

  it('shows which withdrawal recipient field is invalid before submitting', async () => {
    getPaymentPasswordStatus.mockResolvedValue({ is_set: true, is_locked: false, status: 'active' })
    const wrapper = await mountWallet()

    const withdrawalButton = wrapper.findAll('button').find((button) => button.text().includes('申请提现'))
    expect(withdrawalButton).toBeDefined()
    await withdrawalButton!.trigger('click')
    await wrapper.get('input[placeholder="0.00"]').setValue('20')
    const textInputs = wrapper.findAll('.dialog input.input')
    await textInputs[1].setValue('15134554432')
    await textInputs[2].setValue('rdkj@qq.com')
    await textInputs[3].setValue('123456')
    const submitButton = wrapper.findAll('.dialog button').find((button) => button.text().includes('提交提现'))
    expect(submitButton).toBeDefined()
    await submitButton!.trigger('click')

    expect(createWithdrawal).not.toHaveBeenCalled()
    expect(useNotificationStore().notifications.at(-1)?.message).toBe('收款人真实姓名格式无效，请输入 2-64 个中文、英文字母或姓名常用符号')
    wrapper.unmount()
  })

  it('submits a numeric allocation amount as a string', async () => {
    getPaymentPasswordStatus.mockResolvedValue({ is_set: true, is_locked: false, status: 'active' })
    const wrapper = await mountWallet()

    const allocationButton = wrapper.findAll('button').find((button) => button.text().includes('转入 Token'))
    expect(allocationButton).toBeDefined()
    await allocationButton!.trigger('click')
    await wrapper.get('input[type="number"]').setValue('11')
    await wrapper.get('input[type="password"]').setValue('123456')
    const submitButton = wrapper.findAll('.dialog button').find((button) => button.text().includes('确认转入'))
    expect(submitButton).toBeDefined()
    await submitButton!.trigger('click')
    await flushPromises()

    expect(allocateToToken).toHaveBeenCalledWith({
      amount: '11',
      payment_password: '123456',
      idempotency_key: expect.stringMatching(/^[0-9a-f-]{36}$/i)
    })
    expect(useNotificationStore().notifications.at(-1)?.message).toContain('资金已转入 Token 钱包')
    wrapper.unmount()
  })

  it('displays trading wallet transaction types in Chinese', async () => {
    getWalletTransactions.mockResolvedValue({
      items: [
        ['trade_listing_freeze', '交易挂单冻结'],
        ['trade_listing_release', '交易挂单解冻'],
        ['trade_token_settlement', '交易 Token 结算'],
        ['trade_cash_settlement', '交易资金结算']
      ].map(([businessType], index) => ({
        journal_no: `journal-${index}`,
        business_type: businessType,
        business_reference: `trade-${index}`,
        wallet_kind: index === 3 ? 'cash' : 'token',
        balance_bucket: 'available',
        amount: '1',
        available_after: '10',
        frozen_after: '0',
        posted_at: '2026-08-03T14:25:29+08:00'
      })),
      total: 4,
      page: 1,
      page_size: 20,
      pages: 1
    })

    const wrapper = await mountWallet()

    for (const label of ['交易挂单冻结', '交易挂单解冻', '交易 Token 结算', '交易资金结算']) {
      expect(wrapper.text()).toContain(label)
    }
    for (const businessType of ['trade_listing_freeze', 'trade_listing_release', 'trade_token_settlement', 'trade_cash_settlement']) {
      expect(wrapper.text()).not.toContain(businessType)
    }
    wrapper.unmount()
  })
})
