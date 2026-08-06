// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { setThemePreference } from '@/composables/useTheme'
import HomeView from '../HomeView.vue'
import homeViewSource from '../HomeView.vue?raw'

const { publicSettings, updateProfile } = vi.hoisted(() => ({
  publicSettings: vi.fn(),
  updateProfile: vi.fn()
}))

vi.mock('@/api', () => ({
  authApi: { publicSettings },
  userApi: { updateProfile }
}))

function user(theme: 'light' | 'dark' = 'light') {
  return {
    id: 1,
    email: 'user@example.com',
    username: 'tester',
    role: 'user',
    balance: 0,
    concurrency: 1,
    status: 'active',
    ui_theme: theme
  }
}

async function mountHome() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/home', component: HomeView },
      { path: '/login', component: { template: '<div>login</div>' } },
      { path: '/register', component: { template: '<div>register</div>' } },
      { path: '/dashboard', component: { template: '<div>dashboard</div>' } },
      { path: '/keys', component: { template: '<div>keys</div>' } },
      { path: '/usage', component: { template: '<div>usage</div>' } },
      { path: '/recharge', component: { template: '<div>recharge</div>' } }
    ]
  })
  await router.push('/home')
  await router.isReady()
  const wrapper = mount(HomeView, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return wrapper
}

describe('HomeView', () => {
  beforeEach(() => {
    localStorage.clear()
    window.__APP_CONFIG__ = {}
    publicSettings.mockReset()
    updateProfile.mockReset()
    setThemePreference('light', false)
  })

  it('loads public branding and sends a guest to login', async () => {
    publicSettings.mockResolvedValue({
      site_name: 'Example Hub',
      site_subtitle: '模型服务',
      site_logo: 'https://cdn.example.com/logo.png',
      doc_url: 'https://docs.example.com/guide',
      registration_enabled: true
    })

    const wrapper = await mountHome()

    expect(wrapper.text()).toContain('Example Hub')
    expect(wrapper.get('.heroEyebrow').text()).toBe('Example Hub')
    expect(wrapper.get('.homeBrandCopy strong').text()).toBe('Example Hub')
    expect(wrapper.get('.homeBrandCopy strong').attributes('title')).toBe('Example Hub')
    expect(wrapper.find('.homeBrandCopy small').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('模型服务')
    expect(wrapper.get('.homePrimary').attributes('href')).toBe('/login')
    expect(wrapper.get('.headerPrimary').attributes('href')).toBe('/login')
    expect(wrapper.get('a[href="https://docs.example.com/guide"]').attributes('rel')).toBe('noopener noreferrer')
    expect(wrapper.find('.homeBrandImage').exists()).toBe(true)
    expect(document.body.classList.contains('home-route-active')).toBe(true)

    await wrapper.get('.homeBrandImage').trigger('error')
    expect(wrapper.find('.homeBrandLogo').exists()).toBe(true)
    wrapper.unmount()
    expect(document.body.classList.contains('home-route-active')).toBe(false)
  })

  it('falls back to injected settings and hides an unsafe document link', async () => {
    window.__APP_CONFIG__ = {
      site_name: 'Injected Hub',
      site_subtitle: '统一接入',
      registration_enabled: false,
      doc_url: 'javascript:alert(1)'
    }
    publicSettings.mockRejectedValue(new Error('offline'))

    const wrapper = await mountHome()

    expect(wrapper.text()).toContain('Injected Hub')
    expect(wrapper.get('.heroEyebrow').text()).toBe('Injected Hub')
    expect(wrapper.get('.homePrimary').attributes('href')).toBe('/login')
    expect(wrapper.text()).not.toContain('开发文档')
    expect(wrapper.find('.homeBrandLogo').exists()).toBe(true)
    wrapper.unmount()
  })

  it('shows console actions and syncs theme for an authenticated user', async () => {
    const currentUser = user()
    localStorage.setItem('auth_token', 'token')
    localStorage.setItem('auth_user', JSON.stringify(currentUser))
    publicSettings.mockResolvedValue({ registration_enabled: true })
    updateProfile.mockResolvedValue(user('dark'))

    const wrapper = await mountHome()

    expect(wrapper.get('.heroEyebrow').text()).toBe('童木TokenRong')
    expect(wrapper.get('.homeBrandCopy strong').text()).toBe('童木TokenRong')
    expect(wrapper.get('.homePrimary').attributes('href')).toBe('/dashboard')
    expect(wrapper.get('.headerPrimary').attributes('href')).toBe('/dashboard')
    expect(wrapper.find('.headerSecondary').exists()).toBe(false)
    expect(wrapper.find('.homeNav').exists()).toBe(false)
    expect(wrapper.findAll('.modelNode')).toHaveLength(6)
    expect(wrapper.find('.routingStage').exists()).toBe(true)

    await wrapper.get('.themeToggle').trigger('click')
    await flushPromises()
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(updateProfile).toHaveBeenCalledWith({ ui_theme: 'dark' })
    wrapper.unmount()
  })

  it('keeps the local theme change when account synchronization fails', async () => {
    localStorage.setItem('auth_token', 'token')
    localStorage.setItem('auth_user', JSON.stringify(user()))
    publicSettings.mockResolvedValue({})
    updateProfile.mockRejectedValue(new Error('sync failed'))

    const wrapper = await mountHome()
    await wrapper.get('.themeToggle').trigger('click')
    await flushPromises()

    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(wrapper.get('.homeThemeNotice').text()).toContain('账户同步失败')
    wrapper.unmount()
  })

  it('keeps dark-theme selectors attached to home elements', () => {
    expect(homeViewSource).not.toContain(':global(:root[data-theme="dark"]) .homePage')
    expect(homeViewSource).toContain(':global(:root[data-theme="dark"] .homePage)')
    expect(homeViewSource).toContain(':global(:root[data-theme="dark"] .modelNode)')
    expect(homeViewSource).not.toContain(':global(:root[data-theme="dark"] .homePage)::before')
    expect(homeViewSource).toContain('--home-grid-opacity: .36')
    expect(homeViewSource).toContain('opacity: var(--home-grid-opacity)')
    expect(homeViewSource).toContain(':global(body.home-route-active)')
  })
})
