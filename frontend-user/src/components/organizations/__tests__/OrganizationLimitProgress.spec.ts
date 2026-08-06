// @vitest-environment jsdom
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import OrganizationLimitProgress from '../OrganizationLimitProgress.vue'
import type { OrganizationLimitProgress as Progress } from '@/types'

function progress(percentage: number | null): Progress {
  return { source: 'member', limit_usd: percentage == null ? null : 100, used_usd: percentage || 0, remaining_usd: percentage == null ? null : Math.max(100 - percentage, 0), percentage, window_start: '2026-07-01T00:00:00Z', resets_at: '2026-08-01T00:00:00Z' }
}

describe('OrganizationLimitProgress', () => {
  it('renders unlimited without a fake progress bar', () => {
    const wrapper = mount(OrganizationLimitProgress, { props: { progress: progress(null) } })
    expect(wrapper.text()).toContain('不限额')
    expect(wrapper.find('[role="progressbar"]').exists()).toBe(false)
  })

  it('uses warning and critical states at exact boundaries', async () => {
    const wrapper = mount(OrganizationLimitProgress, { props: { progress: progress(80) } })
    expect(wrapper.classes()).toContain('is-warning')
    await wrapper.setProps({ progress: progress(100) })
    expect(wrapper.classes()).toContain('is-critical')
  })
})
