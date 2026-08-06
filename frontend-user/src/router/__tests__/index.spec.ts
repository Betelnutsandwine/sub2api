// @vitest-environment jsdom
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import router from '../index'

function authenticatedUser() {
  return {
    id: 1,
    email: 'user@example.com',
    username: 'tester',
    role: 'user',
    balance: 0,
    concurrency: 1,
    status: 'active'
  }
}

describe('user router home entry', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.stubGlobal('scrollTo', vi.fn())
    setActivePinia(createPinia())
  })

  it('always redirects the root path to the public home page', async () => {
    await router.replace('/')
    expect(router.currentRoute.value.path).toBe('/home')

    localStorage.setItem('auth_token', 'token')
    localStorage.setItem('auth_user', JSON.stringify(authenticatedUser()))
    setActivePinia(createPinia())
    await router.replace('/')
    expect(router.currentRoute.value.path).toBe('/home')
  })

  it('allows guests to open home but still protects the dashboard', async () => {
    await router.replace('/home')
    expect(router.currentRoute.value.path).toBe('/home')

    await router.replace('/dashboard')
    expect(router.currentRoute.value.path).toBe('/login')
    expect(router.currentRoute.value.query.redirect).toBe('/dashboard')
  })

  it('keeps authenticated users on home and redirects login to dashboard', async () => {
    localStorage.setItem('auth_token', 'token')
    localStorage.setItem('auth_user', JSON.stringify(authenticatedUser()))
    setActivePinia(createPinia())

    await router.replace('/home')
    expect(router.currentRoute.value.path).toBe('/home')

    await router.replace('/login')
    expect(router.currentRoute.value.path).toBe('/dashboard')
  })
})
