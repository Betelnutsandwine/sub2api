import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
vi.mock('../client', () => ({ default: { get, post } }))

import { createListing, getOrders, purchase } from '../trading'

describe('trading api', () => {
  beforeEach(() => { get.mockReset(); post.mockReset(); get.mockResolvedValue({ data: { items: [] } }); post.mockResolvedValue({ data: {} }) })

  it('keeps listing idempotency and payment password in the create request', async () => {
    const payload = { quantity: '10.5', unit_price_usd: '0.25', payment_password: '123456', idempotency_key: 'key' }
    await createListing(payload)
    expect(post).toHaveBeenCalledWith('/trading/listings', payload)
  })

  it('passes the selected online method through the extension purchase endpoint', async () => {
    const payload = { quantity: '2', payment_method: 'alipay', idempotency_key: 'key' }
    await purchase(9, payload)
    expect(post).toHaveBeenCalledWith('/trading/listings/9/purchase', payload)
  })

  it('queries seller orders without leaking an organization scope', async () => {
    await getOrders('seller', 2, 50, 'COMPLETED')
    expect(get).toHaveBeenCalledWith('/trading/orders', { params: { role: 'seller', page: 2, page_size: 50, status: 'COMPLETED' } })
  })
})
