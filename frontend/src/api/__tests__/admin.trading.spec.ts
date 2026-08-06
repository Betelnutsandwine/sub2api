import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get, put, post } = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn(), post: vi.fn() }))
vi.mock('../client', () => ({ apiClient: { get, put, post } }))

import tradingAPI from '../admin/trading'

describe('admin trading api', () => {
  beforeEach(() => { get.mockReset(); put.mockReset(); post.mockReset(); get.mockResolvedValue({ data: {} }); put.mockResolvedValue({ data: {} }); post.mockResolvedValue({ data: {} }) })

  it('serializes numeric form values as strings when updating marketplace settings', async () => {
    const payload = { enabled: true, seller_fee_rate: 3, usd_to_cny_rate: 7.2 }
    await tradingAPI.updateSettings(payload)
    expect(put).toHaveBeenCalledWith('/admin/trading/settings', {
      enabled: true,
      seller_fee_rate: '3',
      usd_to_cny_rate: '7.2'
    })
  })

  it('requires an explicit reason when calling the force-removal endpoint', async () => {
    await tradingAPI.removeListing(12, '异常挂单')
    expect(post).toHaveBeenCalledWith('/admin/trading/listings/12/remove', { reason: '异常挂单' })
  })
})
