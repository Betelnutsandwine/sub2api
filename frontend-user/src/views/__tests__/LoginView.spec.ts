// @vitest-environment jsdom
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import LoginView from '../LoginView.vue'

const { publicSettings, login, login2FA, updateProfile } = vi.hoisted(() => ({
  publicSettings: vi.fn(),
  login: vi.fn(),
  login2FA: vi.fn(),
  updateProfile: vi.fn()
}))

vi.mock('@/api', () => ({
  authApi: { publicSettings, login, login2FA },
  userApi: { updateProfile }
}))

const globalStyles = readFileSync(resolve(process.cwd(), 'src/styles.css'), 'utf8')

async function mountLogin() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/home', component: { template: '<div>home</div>' } },
      { path: '/login', component: LoginView },
      { path: '/register', component: { template: '<div>register</div>' } },
      { path: '/dashboard', component: { template: '<div>dashboard</div>' } }
    ]
  })
  await router.push('/login')
  await router.isReady()
  const wrapper = mount(LoginView, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return { router, wrapper }
}

describe('LoginView', () => {
  beforeEach(() => {
    localStorage.clear()
    window.__APP_CONFIG__ = {}
    publicSettings.mockReset()
    login.mockReset()
    login2FA.mockReset()
    updateProfile.mockReset()
  })

  it('shows the shared header, centers the form and links the brand to home', async () => {
    publicSettings.mockResolvedValue({
      site_name: 'Example Hub',
      site_subtitle: '统一接入',
      site_logo: '/brand.png',
      registration_enabled: true
    })

    const { router, wrapper } = await mountLogin()

    expect(wrapper.get('.homeBrand').attributes('href')).toBe('/home')
    expect(wrapper.get('.headerPrimary').attributes('href')).toBe('/register')
    expect(wrapper.find('.authIntro').exists()).toBe(false)
    expect(wrapper.find('.authContent > .authShell > .authCard').exists()).toBe(true)
    expect(wrapper.get('.homeBrandCopy strong').text()).toBe('Example Hub')
    expect(wrapper.find('.homeBrandCopy small').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('统一接入')

    await wrapper.get('.homeBrand').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/home')
    wrapper.unmount()
  })

  it('keeps the centered card readable in both themes', () => {
    expect(globalStyles).toContain('.authContent {')
    expect(globalStyles).toContain('.authShell { width: min(460px, 100%); }')
    expect(globalStyles).toContain(':root[data-theme="dark"] .authCard {')
    expect(globalStyles).not.toContain('.authIntro')
  })

  it('uses the public brand fallback when no site name is configured', async () => {
    publicSettings.mockResolvedValue({})

    const { wrapper } = await mountLogin()

    expect(wrapper.get('.homeBrandCopy strong').text()).toBe('童木TokenRong')
    wrapper.unmount()
  })

  it('shows a localized message when invalid credentials have no useful backend message', async () => {
    publicSettings.mockResolvedValue({})
    login.mockRejectedValue({ status: 401, message: 'No message available' })

    const { wrapper } = await mountLogin()
    await wrapper.get('input[type="email"]').setValue('user@example.com')
    await wrapper.get('input[type="password"]').setValue('wrong-password')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('.authError').text()).toBe('邮箱或密码错误，请检查后重试。')
    expect(wrapper.get('.authError').attributes('role')).toBe('alert')
    wrapper.unmount()
  })

  it('prefers the structured login error reason over a generic backend message', async () => {
    publicSettings.mockResolvedValue({})
    login.mockRejectedValue({
      status: 403,
      reason: 'USER_NOT_ACTIVE',
      message: 'No message available'
    })

    const { wrapper } = await mountLogin()
    await wrapper.get('input[type="email"]').setValue('disabled@example.com')
    await wrapper.get('input[type="password"]').setValue('password')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('.authError').text()).toBe('账号已被禁用，请联系管理员。')
    wrapper.unmount()
  })
})
