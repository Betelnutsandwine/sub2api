import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get, patch, post, put } = vi.hoisted(() => ({
  get: vi.fn(),
  patch: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
}))

vi.mock('@/api/client', () => ({
  apiClient: { get, patch, post, put },
}))

import {
  balanceHistory,
  list,
  platformQuotas,
  recharge,
  refund,
  update,
  updatePlatformQuotas,
  type AdminOrganization,
} from '../organizations'

const organization: AdminOrganization = {
  id: 7,
  name: 'Acme',
  status: 'active',
  balance: 32.5,
  frozen_balance: 1,
  member_count: 3,
  max_members: 20,
  created_by: 9,
  owner_email: 'owner@example.com',
  created_at: '2026-07-17T00:00:00Z',
}

describe('admin organizations api', () => {
  beforeEach(() => {
    get.mockReset()
    patch.mockReset()
    post.mockReset()
    put.mockReset()
  })

  it('refunds an organization and loads balance history', async () => {
    post.mockResolvedValueOnce({ data: { ...organization, balance: 22.5 } })
    get.mockResolvedValueOnce({ data: { items: [], total: 0, page: 1, page_size: 20, pages: 0 } })

    await refund(7, 10, 'manual refund')
    await balanceHistory(7)

    expect(post).toHaveBeenCalledWith('/admin/organizations/7/refund', { balance: 10, notes: 'manual refund' })
    expect(get).toHaveBeenCalledWith('/admin/organizations/7/balance-history', { params: { page: 1, page_size: 20 } })
  })

  it('reads and updates platform quotas', async () => {
    const platform_quotas = [{
      platform: 'openai' as const,
      daily_limit_usd: 10,
      weekly_limit_usd: null,
      monthly_limit_usd: 100,
      daily_usage_usd: 1,
      weekly_usage_usd: 2,
      monthly_usage_usd: 3,
    }]
    get.mockResolvedValueOnce({ data: { platform_quotas } })
    put.mockResolvedValueOnce({ data: { platform_quotas } })

    await platformQuotas(7)
    await updatePlatformQuotas(7, platform_quotas)

    expect(get).toHaveBeenCalledWith('/admin/organizations/7/platform-quotas')
    expect(put).toHaveBeenCalledWith('/admin/organizations/7/platform-quotas', { quotas: platform_quotas })
  })

  it('loads the organization management list', async () => {
    get.mockResolvedValue({ data: [organization] })

    await expect(list()).resolves.toEqual([organization])
    expect(get).toHaveBeenCalledWith('/admin/organizations')
  })

  it('recharges an organization with notes', async () => {
    post.mockResolvedValue({ data: { ...organization, balance: 42.5 } })

    await expect(recharge(7, 10, 'offline payment')).resolves.toMatchObject({ balance: 42.5 })
    expect(post).toHaveBeenCalledWith('/admin/organizations/7/balance', {
      balance: 10,
      notes: 'offline payment',
    })
  })

  it('updates the organization name and seat limit', async () => {
    patch.mockResolvedValue({ data: { ...organization, name: 'Acme Enterprise', max_members: 50 } })

    await expect(update(7, { name: 'Acme Enterprise', max_members: 50 })).resolves.toMatchObject({
      name: 'Acme Enterprise',
      max_members: 50,
    })
    expect(patch).toHaveBeenCalledWith('/admin/organizations/7', {
      name: 'Acme Enterprise',
      max_members: 50,
    })
  })
})
