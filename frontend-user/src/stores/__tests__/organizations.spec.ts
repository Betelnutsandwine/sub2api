// @vitest-environment jsdom
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Organization, PaginatedResponse } from '@/types'
import { useOrganizationStore } from '../organizations'

const { list, get } = vi.hoisted(() => ({ list: vi.fn(), get: vi.fn() }))
vi.mock('@/api', () => ({ organizationsApi: { list, get } }))

const organization: Organization = {
  id: 1,
  name: '融都科技',
  status: 'active',
  default_monthly_budget_usd: 100,
  default_rpm_limit: 60,
  max_members: 20,
  member_count: 3,
  role: 'owner',
  created_at: '2026-07-22T00:00:00Z'
}

function page(items: Organization[]): PaginatedResponse<Organization> {
  return { items, total: items.length, page: 1, page_size: 20, pages: 1 }
}

describe('organization store loading', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    list.mockReset()
    get.mockReset()
  })

  it('shares the initial request between concurrent consumers', async () => {
    let resolveList!: (value: PaginatedResponse<Organization>) => void
    list.mockReturnValue(new Promise((resolve) => { resolveList = resolve }))
    const store = useOrganizationStore()

    const workspaceLoad = store.load()
    const shellLoad = store.load()
    expect(list).toHaveBeenCalledTimes(1)

    resolveList(page([organization]))
    await expect(Promise.all([workspaceLoad, shellLoad])).resolves.toEqual([[organization], [organization]])
    expect(store.loaded).toBe(true)
    expect(store.items).toEqual([organization])
  })

  it('allows retrying after a failed initial request', async () => {
    list.mockRejectedValueOnce(new Error('网络异常')).mockResolvedValueOnce(page([organization]))
    const store = useOrganizationStore()

    await expect(store.load()).rejects.toThrow('网络异常')
    await expect(store.load()).resolves.toEqual([organization])
    expect(list).toHaveBeenCalledTimes(2)
  })
})
