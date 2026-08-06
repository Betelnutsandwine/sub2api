// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import OrganizationUsageSection from '../OrganizationUsageSection.vue'
import type { Organization, OrganizationUsageAnalytics, OrganizationUsageRecordsResponse } from '@/types'

const { usageAnalytics, usageRecords } = vi.hoisted(() => ({
  usageAnalytics: vi.fn(),
  usageRecords: vi.fn()
}))

vi.mock('@/api', () => ({ organizationsApi: { usageAnalytics, usageRecords } }))
vi.mock('@/stores/notifications', () => ({ useNotificationStore: () => ({ error: vi.fn() }) }))
vi.mock('vue-router', () => ({
  useRoute: () => ({ query: {}, fullPath: '/organizations/1/usage' }),
  useRouter: () => ({ push: vi.fn() })
}))

const organization: Organization = { id: 1, name: '示例企业', status: 'active', default_monthly_budget_usd: 100, default_rpm_limit: 60, max_members: 20, member_count: 3, role: 'owner', created_at: '2026-07-01T00:00:00Z' }
const stats = { successful_requests: 2, failed_requests: 0, total_requests: 2, success_rate: 100, quality_available: true, input_tokens: 100, output_tokens: 50, cache_tokens: 0, total_tokens: 150, actual_cost_usd: 2, average_duration_ms: 100, p95_duration_ms: 180 }

describe('OrganizationUsageSection', () => {
  beforeEach(() => {
    usageAnalytics.mockReset()
    usageRecords.mockReset()
    usageAnalytics.mockResolvedValue({ start: '2026-07-16T00:00:00Z', end: '2026-07-23T00:00:00Z', stats, trend: [], top_models: [], top_api_keys: [], top_members: [], quality_available: true } satisfies OrganizationUsageAnalytics)
    usageRecords.mockResolvedValue({
      items: [
        { kind: 'success', id: 1, request_id: 'req-1', api_key_name: 'Key 1', member_name: '张三', model: 'gpt-test', status: 'success', input_tokens: 100, output_tokens: 50, total_tokens: 150, cost_usd: 1, duration_ms: 1500, created_at: '2026-07-22T00:00:00Z' },
        { kind: 'success', id: 2, request_id: 'req-2', api_key_name: 'Key 2', member_name: '李四', model: 'gpt-test', status: 'success', input_tokens: 100, output_tokens: 50, total_tokens: 150, cost_usd: 1, duration_ms: 12340, created_at: '2026-07-22T00:00:00Z' }
      ],
      total: 2,
      page: 1,
      page_size: 20,
      pages: 1,
      quality_available: true
    } satisfies OrganizationUsageRecordsResponse)
  })

  it('以秒展示调用记录耗时', async () => {
    const wrapper = mount(OrganizationUsageSection, {
      props: { organization },
      global: { stubs: { AppIcon: true, BaseDialog: true, OrganizationPagination: true, OrganizationRemoteSelect: true, OrganizationTrendChart: true, StateBlock: true, StatCard: true } }
    })
    await flushPromises()

    const rows = wrapper.findAll('.desktopRecordTable tbody tr')
    expect(rows[0].findAll('td')[5].text()).toBe('1.5s')
    expect(rows[1].findAll('td')[5].text()).toBe('12.3s')
  })
})
