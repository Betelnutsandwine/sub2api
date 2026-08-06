import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))

vi.mock('../client', () => ({
  apiClient: { get, post },
}))

import { history, redeem } from '../redeem'

describe('redeem API', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    get.mockResolvedValue({ data: { items: [] } })
    post.mockResolvedValue({ data: { id: 1, type: 'balance', value: 20, status: 'used', validity_days: 0 } })
  })

  it('submits a personal redemption code', async () => {
    const result = await redeem('PERSONAL-CODE')

    expect(post).toHaveBeenCalledWith('/redeem', { code: 'PERSONAL-CODE' })
    expect(result).toMatchObject({ type: 'balance', value: 20 })
  })

  it('loads recent personal redemptions from the user console endpoint', async () => {
    const result = await history(8)

    expect(get).toHaveBeenCalledWith('/user-console/redemptions', { params: { limit: 8 } })
    expect(result).toEqual({ items: [] })
  })
})
