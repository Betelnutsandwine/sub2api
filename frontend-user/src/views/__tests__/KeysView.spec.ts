// @vitest-environment jsdom

import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import KeysView from '../KeysView.vue'
import keysViewSource from '../KeysView.vue?raw'

const {
  createKey,
  getApiKeysUsage,
  listAvailableGroups,
  listKeys,
  publicSettings,
  updateKey
} = vi.hoisted(() => ({
  createKey: vi.fn(),
  getApiKeysUsage: vi.fn(),
  listAvailableGroups: vi.fn(),
  listKeys: vi.fn(),
  publicSettings: vi.fn(),
  updateKey: vi.fn()
}))

vi.mock('@/api', () => ({
  authApi: { publicSettings },
  keysApi: {
    createKey,
    deleteKey: vi.fn(),
    getApiKeysUsage,
    listAvailableGroups,
    listKeys,
    updateKey
  }
}))

vi.mock('@/stores/notifications', () => ({
  useNotificationStore: () => ({
    error: vi.fn(),
    success: vi.fn()
  })
}))

const BaseDialogStub = {
  props: ['open'],
  emits: ['close'],
  template: '<div v-if="open" data-test="dialog"><slot /></div>'
}

describe('KeysView', () => {
  beforeEach(() => {
    createKey.mockReset()
    getApiKeysUsage.mockReset()
    listAvailableGroups.mockReset()
    listKeys.mockReset()
    publicSettings.mockReset()
    updateKey.mockReset()

    listKeys.mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      page_size: 10,
      pages: 0
    })
    listAvailableGroups.mockResolvedValue([
      { id: 12, name: '按量套餐', platform: 'openai' },
      { id: 18, name: '月套餐', platform: 'anthropic' }
    ])
    getApiKeysUsage.mockResolvedValue({})
    publicSettings.mockResolvedValue({})
  })

  it('创建密钥成功后关闭创建弹窗', async () => {
    createKey.mockResolvedValue({ id: 1, key: 'sk-created-key' })
    const wrapper = mount(KeysView, {
      global: {
        stubs: {
          AppIcon: true,
          BaseDialog: BaseDialogStub,
          ConfirmDialog: true,
          StateBlock: true,
          StatusBadge: true,
          UserShell: { template: '<div><slot /></div>' }
        }
      }
    })
    await flushPromises()

    await wrapper.get('.listCreateButton').trigger('click')
    await wrapper.get('input[placeholder="New Project Key"]').setValue('测试密钥')
    await wrapper.get('form.keyForm').trigger('submit')
    await flushPromises()

    expect(createKey).toHaveBeenCalledWith(expect.objectContaining({ name: '测试密钥', group_id: 12 }))
    expect(wrapper.find('[data-test="dialog"]').exists()).toBe(false)
  })

  it('创建和编辑密钥时不提供全部模型选项', async () => {
    listKeys.mockResolvedValue({
      items: [{ id: 7, name: '未分组密钥', key_prefix: 'sk-test', status: 'active', group_id: null }],
      total: 1,
      page: 1,
      page_size: 10,
      pages: 1
    })
    updateKey.mockResolvedValue({ id: 7, name: '未分组密钥', status: 'active', group_id: 12 })
    const wrapper = mount(KeysView, {
      global: {
        stubs: {
          AppIcon: true,
          BaseDialog: BaseDialogStub,
          ConfirmDialog: true,
          StateBlock: true,
          StatusBadge: true,
          UserShell: { template: '<div><slot /></div>' }
        }
      }
    })
    await flushPromises()

    await wrapper.get('button[title="编辑"]').trigger('click')

    expect(wrapper.findAll('.groupPicker strong').map((item) => item.text())).toEqual(['按量套餐', '月套餐'])
    expect(wrapper.get('.groupPicker button.active').text()).toContain('按量套餐')

    await wrapper.get('form.keyForm').trigger('submit')
    await flushPromises()

    expect(updateKey).toHaveBeenCalledWith(7, expect.objectContaining({ group_id: 12 }))
  })

  it('没有可用分组时阻止创建未分组密钥', async () => {
    listAvailableGroups.mockResolvedValue([])
    const wrapper = mount(KeysView, {
      global: {
        stubs: {
          AppIcon: true,
          BaseDialog: BaseDialogStub,
          ConfirmDialog: true,
          StateBlock: true,
          StatusBadge: true,
          UserShell: { template: '<div><slot /></div>' }
        }
      }
    })
    await flushPromises()

    await wrapper.get('.listCreateButton').trigger('click')
    await wrapper.get('input[placeholder="New Project Key"]').setValue('测试密钥')
    await wrapper.get('form.keyForm').trigger('submit')

    expect(createKey).not.toHaveBeenCalled()
    expect(wrapper.get('.authError').text()).toContain('暂无可用模型分组')
  })

  it('深色筛选下拉框保持紧凑的自定义箭头', () => {
    expect(keysViewSource).not.toContain(':global(:root[data-theme="dark"]) .filters select')
    expect(keysViewSource).toContain(':global(:root[data-theme="dark"] .filters select)')
    expect(keysViewSource).toContain('background-repeat: no-repeat;')
    expect(keysViewSource).toContain('background-size: 5px 5px;')
  })
})
