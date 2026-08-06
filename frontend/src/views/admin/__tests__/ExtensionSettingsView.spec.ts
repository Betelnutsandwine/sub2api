import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({
  getWithdrawalSettings: vi.fn(),
  updateWithdrawalSettings: vi.fn(),
  getTradingSettings: vi.fn(),
  updateTradingSettings: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

vi.mock('@/api/admin/finance', () => ({
  default: {
    getSettings: mocks.getWithdrawalSettings,
    updateSettings: mocks.updateWithdrawalSettings,
  },
}))

vi.mock('@/api/admin/trading', () => ({
  default: {
    getSettings: mocks.getTradingSettings,
    updateSettings: mocks.updateTradingSettings,
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError: mocks.showError, showSuccess: mocks.showSuccess }),
}))

vi.mock('@/composables/useStepUp', () => ({
  useStepUp: () => ({ run: <T>(callback: () => Promise<T>) => callback() }),
  isStepUpCancelled: () => false,
}))

vi.mock('@/utils/apiError', () => ({
  extractApiErrorMessage: (_error: unknown, fallback: string) => fallback,
}))

vi.mock('@/extensions/tokenhub/admin/components/OrganizationFeatureSettings.vue', () => ({
  default: { template: '<div data-testid="organization-settings" />' },
}))

import ExtensionSettingsView from '../ExtensionSettingsView.vue'

describe('ExtensionSettingsView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mocks.getWithdrawalSettings.mockResolvedValue({ enabled: true, exchange_rate: '7.15' })
    mocks.updateWithdrawalSettings.mockResolvedValue({ enabled: true, exchange_rate: '7.20' })
    mocks.getTradingSettings.mockResolvedValue({ enabled: true, seller_fee_rate: '2.5000', usd_to_cny_rate: '7.20000000' })
    mocks.updateTradingSettings.mockResolvedValue({ enabled: true, seller_fee_rate: '1.2500', usd_to_cny_rate: '' })
  })

  it('loads all extension settings in the centralized page', async () => {
    const wrapper = mount(ExtensionSettingsView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          TotpStepUpDialog: true,
        },
      },
    })

    await flushPromises()

    expect(wrapper.find('[data-testid="organization-settings"]').exists()).toBe(true)
    expect(mocks.getWithdrawalSettings).toHaveBeenCalledOnce()
    expect(mocks.getTradingSettings).toHaveBeenCalledOnce()
    expect((wrapper.findAll('input[type="number"]')[0].element as HTMLInputElement).value).toBe('7.15')
    expect((wrapper.findAll('input[type="number"]')[1].element as HTMLInputElement).value).toBe('2.5000')
  })

  it('saves withdrawal and trading settings with values produced by number inputs', async () => {
    const wrapper = mount(ExtensionSettingsView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          TotpStepUpDialog: true,
        },
      },
    })
    await flushPromises()

    const numberInputs = wrapper.findAll('input[type="number"]')
    await numberInputs[0].setValue('7.2')
    await numberInputs[1].setValue('1.25')
    await numberInputs[2].setValue('')

    const saveButtons = wrapper.findAll('button').filter((button) => button.text() === 'common.save')
    await saveButtons[0].trigger('click')
    await flushPromises()
    await saveButtons[1].trigger('click')
    await flushPromises()

    expect(mocks.updateWithdrawalSettings).toHaveBeenCalledWith(true, 7.2)
    expect(mocks.updateTradingSettings).toHaveBeenCalledWith({
      enabled: true,
      seller_fee_rate: 1.25,
      usd_to_cny_rate: '',
    })
    expect(mocks.showSuccess).toHaveBeenCalledWith('admin.extensionSettings.withdrawal.saved')
    expect(mocks.showSuccess).toHaveBeenCalledWith('admin.extensionSettings.trading.saved')
  })
})
