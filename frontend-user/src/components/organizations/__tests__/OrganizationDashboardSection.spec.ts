// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import OrganizationDashboardSection from '../OrganizationDashboardSection.vue'
import type { Organization, OrganizationDashboard } from '@/types'

const { dashboard } = vi.hoisted(() => ({ dashboard: vi.fn() }))
vi.mock('@/api', () => ({ organizationsApi: { dashboard } }))

const baseOrganization: Organization = { id: 1, name: '示例企业', status: 'active', default_monthly_budget_usd: 100, default_rpm_limit: 60, max_members: 20, member_count: 3, role: 'owner', created_at: '2026-07-01T00:00:00Z' }
const limit = { source: 'organization', limit_usd: 100, used_usd: 20, remaining_usd: 80, percentage: 20, window_start: '2026-07-01T00:00:00Z', resets_at: '2026-08-01T00:00:00Z' } as const
function response(role: Organization['role']): OrganizationDashboard {
  const stats = { successful_requests: 8, failed_requests: 2, total_requests: 10, success_rate: 80, quality_available: true, input_tokens: 100, output_tokens: 50, cache_tokens: 0, total_tokens: 150, actual_cost_usd: 2, average_duration_ms: 100, p95_duration_ms: 180 }
  return { organization: { ...baseOrganization, role }, role, scope: role === 'member' ? 'self' : 'organization', range: '7d', current: stats, previous: stats, trend: [], top_models: [], top_api_keys: [], top_members: role === 'member' ? [] : [{ id: 2, name: '张三', successful_requests: 1, failed_requests: 0, total_requests: 1, total_tokens: 1, actual_cost_usd: 1, quality_available: true }], member_count: role === 'member' ? 0 : 3, api_key_count: 1, member_budget: role === 'member' ? limit : undefined, platform_quotas: [], alerts: [], collected_at: '2026-07-22T00:00:00Z' }
}

describe('OrganizationDashboardSection role scope', () => {
  beforeEach(() => dashboard.mockReset())
  it('shows self budget and hides member ranking for members', async () => {
    dashboard.mockResolvedValue(response('member'))
    const wrapper = mount(OrganizationDashboardSection, { props: { organization: { ...baseOrganization, role: 'member' } }, global: { stubs: { RouterLink: { template: '<a><slot /></a>' }, OrganizationTrendChart: true, AppIcon: true } } })
    await flushPromises()
    expect(wrapper.text()).toContain('我的月度预算')
    expect(wrapper.text()).not.toContain('Top 成员')
    expect(wrapper.text()).not.toContain('企业余额')
    expect(wrapper.text()).not.toContain('共享平台额度')
  })

  it('shows organization member ranking for owners', async () => {
    dashboard.mockResolvedValue(response('owner'))
    const wrapper = mount(OrganizationDashboardSection, { props: { organization: baseOrganization }, global: { stubs: { RouterLink: { template: '<a><slot /></a>' }, OrganizationTrendChart: true, AppIcon: true } } })
    await flushPromises()
    expect(wrapper.text()).toContain('Top 成员')
    expect(wrapper.text()).not.toContain('我的月度预算')
    expect(wrapper.text()).not.toContain('共享平台额度')
    expect(wrapper.findAll('.healthGrid article')[1].text()).toContain('P95 延迟0.18s')
  })
})
