// @vitest-environment jsdom
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import OrganizationRemoteSelect from '../OrganizationRemoteSelect.vue'

describe('OrganizationRemoteSelect', () => {
  it('loads 20 items per page and debounces remote searches', async () => {
    vi.useFakeTimers()
    const loader = vi.fn().mockResolvedValue({ items: [{ id: 1, name: '成员一', status: 'active' }], total: 1, page: 1, page_size: 20, pages: 1 })
    const wrapper = mount(OrganizationRemoteSelect, { props: { modelValue: 0, loader }, global: { stubs: { AppIcon: true } } })
    await wrapper.get('.remoteSelectTrigger').trigger('click')
    expect(loader).toHaveBeenCalledWith({ page: 1, page_size: 20, search: undefined })
    await wrapper.get('input').setValue('成员')
    vi.advanceTimersByTime(249)
    expect(loader).toHaveBeenCalledTimes(1)
    vi.advanceTimersByTime(1)
    await vi.runAllTimersAsync()
    expect(loader).toHaveBeenLastCalledWith({ page: 1, page_size: 20, search: '成员' })
    vi.useRealTimers()
  })
})
