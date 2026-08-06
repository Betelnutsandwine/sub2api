// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import RegisterView from '../RegisterView.vue'

const { publicSettings, register, sendVerifyCode, updateProfile } = vi.hoisted(() => ({
  publicSettings: vi.fn(),
  register: vi.fn(),
  sendVerifyCode: vi.fn(),
  updateProfile: vi.fn()
}))

vi.mock('@/api', () => ({
  authApi: {
    publicSettings,
    register,
    sendVerifyCode
  },
  userApi: { updateProfile }
}))

async function mountRegister() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/home', component: { template: '<div>home</div>' } },
      { path: '/register', component: RegisterView },
      { path: '/login', component: { template: '<div>login</div>' } },
      { path: '/dashboard', component: { template: '<div>dashboard</div>' } }
    ]
  })
  await router.push('/register')
  await router.isReady()
  const wrapper = mount(RegisterView, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return wrapper
}

describe('RegisterView', () => {
  beforeEach(() => {
    localStorage.clear()
    window.__APP_CONFIG__ = {}
    publicSettings.mockReset()
    register.mockReset()
    sendVerifyCode.mockReset()
    updateProfile.mockReset()
  })

  it('shows email verification when the remote public settings enable it', async () => {
    publicSettings.mockResolvedValue({
      site_name: 'Example Hub',
      site_subtitle: '统一接入',
      registration_enabled: true,
      email_verify_enabled: true
    })

    const wrapper = await mountRegister()

    expect(publicSettings).toHaveBeenCalledOnce()
    expect(wrapper.text()).toContain('邮箱验证码')
    expect(wrapper.get('input[autocomplete="one-time-code"]').attributes('required')).toBeDefined()
    expect(wrapper.get('.homeBrand').attributes('href')).toBe('/home')
    expect(wrapper.get('.homeBrandCopy strong').text()).toBe('Example Hub')
    expect(wrapper.find('.homeBrandCopy small').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('统一接入')
    expect(wrapper.find('.authIntro').exists()).toBe(false)
    wrapper.unmount()
  })

  it('keeps the injected email verification setting when the remote request fails', async () => {
    window.__APP_CONFIG__ = { email_verify_enabled: true }
    publicSettings.mockRejectedValue(new Error('offline'))

    const wrapper = await mountRegister()

    expect(wrapper.text()).toContain('邮箱验证码')
    wrapper.unmount()
  })

  it('does not display an English success message returned by the verification API', async () => {
    publicSettings.mockResolvedValue({
      registration_enabled: true,
      email_verify_enabled: true
    })
    sendVerifyCode.mockResolvedValue({ message: 'Verification code sent', countdown: 60 })

    const wrapper = await mountRegister()
    await wrapper.get('input[type="email"]').setValue('user@example.com')
    await wrapper.get('.copyBox button').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('验证码已发送')
    expect(wrapper.text()).not.toContain('Verification code sent')
    wrapper.unmount()
  })
})
