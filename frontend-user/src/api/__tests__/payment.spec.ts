import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))

vi.mock('../client', () => ({
  apiClient: { get, post },
}))

import { checkoutInfo, purchasePlanWithCashWallet } from '../payment'

describe('payment checkoutInfo', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    get.mockResolvedValue({ data: { plans: [] } })
  })

  it('requests organization plans when an organization is the billing subject', async () => {
    await checkoutInfo(42)

    expect(get).toHaveBeenCalledWith('/payment/checkout-info', {
      params: { organization_id: 42 },
    })
  })

  it('keeps personal checkout free of an organization scope', async () => {
    await checkoutInfo()

    expect(get).toHaveBeenCalledWith('/payment/checkout-info', {
      params: undefined,
    })
  })

  it('purchases a plan with a caller-provided idempotency key', async () => {
    post.mockResolvedValue({ data: { order_id: 9 } })

    await purchasePlanWithCashWallet(12, 'plan-purchase-12345678')

    expect(post).toHaveBeenCalledWith('/payment/plans/12/purchase-with-cash-wallet', {
      idempotency_key: 'plan-purchase-12345678',
    })
  })
})
