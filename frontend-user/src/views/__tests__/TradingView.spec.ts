// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import TradingView from '../TradingView.vue'
import { useNotificationStore } from '@/stores/notifications'

const { getConfig, getMarket, getMyListings, getOrders, createListing, getWalletSummary } = vi.hoisted(() => ({
  getConfig: vi.fn(),
  getMarket: vi.fn(),
  getMyListings: vi.fn(),
  getOrders: vi.fn(),
  createListing: vi.fn(),
  getWalletSummary: vi.fn()
}))

vi.mock('@/api', () => ({
  financeApi: { getWalletSummary },
  tradingApi: {
    getConfig,
    getMarket,
    getMyListings,
    getOrders,
    createListing,
    purchase: vi.fn(),
    cancelListing: vi.fn(),
    cancelOrder: vi.fn(),
    getOrder: vi.fn()
  }
}))

const listing = {
  id: 1,
  listing_no: '11111111-1111-4111-8111-111111111111',
  seller_display: '卖***',
  total_quantity: '5',
  available_quantity: '5',
  reserved_quantity: '0',
  sold_quantity: '1',
  released_quantity: '0',
  unit_price_usd: '0.8',
  status: 'ACTIVE',
  created_at: '2026-08-03T00:00:00Z',
  updated_at: '2026-08-03T00:00:00Z'
}

async function mountTrading() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/trading', component: TradingView }]
  })
  await router.push('/trading')
  await router.isReady()
  const wrapper = mount(TradingView, {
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
        },
        ConfirmDialog: true
      }
    }
  })
  await flushPromises()
  return wrapper
}

describe('TradingView Token balance listings', () => {
  beforeEach(() => {
    getConfig.mockReset()
    getConfig.mockResolvedValue({ enabled: true, seller_fee_rate: '2', usd_to_cny_rate: '7.2', online_payment_enabled: false, online_payment_methods: [], gateway_fee_rate: 0 })
    getMarket.mockReset()
    getMarket.mockResolvedValue({ items: [listing], total: 1, page: 1, page_size: 50, pages: 1 })
    getMyListings.mockReset()
    getMyListings.mockResolvedValue({ items: [listing], total: 1, page: 1, page_size: 50, pages: 1 })
    getOrders.mockReset()
    getOrders.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 50, pages: 1 })
    getWalletSummary.mockReset()
    getWalletSummary.mockResolvedValue({
      cash_wallet: { available: '0', frozen: '0', currency: 'USD' },
      token_wallet: { available: '12.5', frozen: '0', currency: 'USD' },
      withdrawable_amount: '0',
      withdrawal_currency: 'CNY',
      withdrawal_exchange_rate: '7.15',
      withdrawal_min_amount: '1',
      withdrawal_max_amount: '50000'
    })
    createListing.mockReset()
    createListing.mockResolvedValue(listing)
  })

  it('uses wallet-balance terminology and prevents selling more than the available balance', async () => {
    const wrapper = await mountTrading()

    expect(wrapper.text()).toContain('可购 Token 余额')
    expect(wrapper.text()).toContain('售价总额')
    expect(wrapper.text()).toContain('预计人民币 ¥28.80')
    expect(wrapper.text()).not.toContain('Token 数量')

    const openButton = wrapper.findAll('button').find((button) => button.text().includes('出售 Token 余额'))
    expect(openButton).toBeDefined()
    await openButton!.trigger('click')

    expect(wrapper.text()).toContain('当前可用 Token 余额：$12.5')
    expect(wrapper.get('.priceInputRow').find('input[type="number"]').exists()).toBe(true)
    expect(wrapper.get('.priceInputRow').text()).toContain('预计人民币')
    const numberInputs = wrapper.findAll('.dialog input[type="number"]')
    expect(numberInputs[0].attributes('max')).toBe('12.5')
    await numberInputs[0].setValue('13')
    await numberInputs[1].setValue('10.4')
    await wrapper.get('.dialog input[type="password"]').setValue('123456')
    expect(wrapper.text()).toContain('预计人民币 ¥74.88')
    const submitButton = wrapper.findAll('.dialog button').find((button) => button.text().includes('确认上架'))
    await submitButton!.trigger('click')

    expect(createListing).not.toHaveBeenCalled()
    expect(useNotificationStore().notifications.at(-1)?.message).toBe('出售余额必须大于 0 且不能超过可用 Token 余额')
    wrapper.unmount()
  })

  it('submits numeric balance and unit-price inputs as decimal strings', async () => {
    const wrapper = await mountTrading()
    const openButton = wrapper.findAll('button').find((button) => button.text().includes('出售 Token 余额'))
    await openButton!.trigger('click')
    const numberInputs = wrapper.findAll('.dialog input[type="number"]')
    await numberInputs[0].setValue('10.25')
    await numberInputs[1].setValue('8.2')
    await wrapper.get('.dialog input[type="password"]').setValue('123456')
    const submitButton = wrapper.findAll('.dialog button').find((button) => button.text().includes('确认上架'))
    await submitButton!.trigger('click')
    await flushPromises()

    expect(createListing).toHaveBeenCalledWith({
      quantity: '10.25',
      unit_price_usd: '0.8',
      payment_password: '123456',
      idempotency_key: expect.stringMatching(/^[0-9a-f-]{36}$/i)
    })
    wrapper.unmount()
  })
})
