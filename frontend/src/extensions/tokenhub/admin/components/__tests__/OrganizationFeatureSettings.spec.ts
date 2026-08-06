import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({
  getSettings: vi.fn(),
  updateSettings: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/api/admin/settings', () => ({
  settingsAPI: {
    getSettings: mocks.getSettings,
    updateSettings: mocks.updateSettings,
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: mocks.showError,
    showSuccess: mocks.showSuccess,
  }),
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}))

import OrganizationFeatureSettings from '../OrganizationFeatureSettings.vue'

describe('OrganizationFeatureSettings', () => {
  beforeEach(() => {
    Object.values(mocks).forEach((mock) => mock.mockReset())
    mocks.getSettings.mockResolvedValue({ organization_enabled: false })
    mocks.updateSettings.mockResolvedValue({ organization_enabled: true })
  })

  it('loads and updates the enterprise workspace switch', async () => {
    const wrapper = mount(OrganizationFeatureSettings)
    await flushPromises()

    const toggle = wrapper.get('button[role="switch"]')
    expect(toggle.attributes('aria-checked')).toBe('false')

    await toggle.trigger('click')
    await flushPromises()

    expect(mocks.updateSettings).toHaveBeenCalledWith({ organization_enabled: true })
    expect(toggle.attributes('aria-checked')).toBe('true')
    expect(mocks.showSuccess).toHaveBeenCalledWith('admin.organizations.featureSettings.saved')
  })

  it('restores the previous value when updating fails', async () => {
    mocks.updateSettings.mockRejectedValue({ message: 'save failed' })
    const wrapper = mount(OrganizationFeatureSettings)
    await flushPromises()

    const toggle = wrapper.get('button[role="switch"]')
    await toggle.trigger('click')
    await flushPromises()

    expect(toggle.attributes('aria-checked')).toBe('false')
    expect(mocks.showError).toHaveBeenCalledWith('save failed')
  })
})
