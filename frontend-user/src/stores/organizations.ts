import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { organizationsApi } from '@/api'
import type { Organization } from '@/types'

export const useOrganizationStore = defineStore('organizations', () => {
  const items = ref<Organization[]>([])
  const loaded = ref(false)
  const enabled = ref(false)
  const page = ref(1)
  const pages = ref(1)
  const total = ref(0)
  const searching = ref(false)
  const searchQuery = ref('')
  const pendingInvitationCount = ref(0)
  const activeId = ref<number | null>(Number(localStorage.getItem('active_organization_id')) || null)
  const active = computed(() => items.value.find((item) => item.id === activeId.value) || null)
  let requestController: AbortController | null = null
  let loadPromise: Promise<Organization[]> | null = null

  async function search(search = '', reset = true) {
    if (reset) {
      requestController?.abort()
      requestController = new AbortController()
      page.value = 1
      searchQuery.value = search.trim()
      searching.value = true
    } else if (page.value >= pages.value || searching.value) return items.value
    const targetPage = reset ? 1 : page.value + 1
    const signal = requestController?.signal
    try {
      const result = await organizationsApi.list({ page: targetPage, page_size: 20, search: searchQuery.value || undefined, sort_by: 'name', sort_order: 'asc' }, signal)
      if (signal?.aborted) return items.value
      const activeItem = activeId.value ? items.value.find(item => item.id === activeId.value) : undefined
      const next = reset ? result.items : [...items.value, ...result.items]
      if (activeItem && !next.some(item => item.id === activeItem.id)) next.unshift(activeItem)
      const seen = new Set<number>()
      items.value = next.filter(item => !seen.has(item.id) && seen.add(item.id))
      page.value = result.page
      pages.value = result.pages
      total.value = result.total
      enabled.value = true
      return items.value
    } finally {
      if (!signal?.aborted) searching.value = false
    }
  }

  function load(force = false): Promise<Organization[]> {
    if (loaded.value && !force) return Promise.resolve(items.value)
    if (loadPromise && !force) return loadPromise

    const pending = (async () => {
      try {
        await search('', true)
        if (activeId.value && !items.value.some((item) => item.id === activeId.value)) {
          try { items.value.unshift(await organizationsApi.get(activeId.value)) }
          catch { setActive(null) }
        }
      } catch (error) {
        const reason = (error as { reason?: string }).reason
        if (reason !== 'ORGANIZATION_DISABLED') throw error
        items.value = []
        enabled.value = false
      }
      loaded.value = true
      return items.value
    })()
    loadPromise = pending
    return pending.finally(() => {
      if (loadPromise === pending) loadPromise = null
    })
  }

  function setActive(id: number | null) {
    activeId.value = id
    if (id) localStorage.setItem('active_organization_id', String(id))
    else localStorage.removeItem('active_organization_id')
  }

  async function refreshActive() {
    if (!activeId.value) return null
    const next = await organizationsApi.get(activeId.value)
    const index = items.value.findIndex((item) => item.id === next.id)
    if (index >= 0) items.value[index] = next
    else items.value.push(next)
    return next
  }

  async function refreshPendingInvitationCount() {
    if (!enabled.value) {
      pendingInvitationCount.value = 0
      return 0
    }
    try {
      const result = await organizationsApi.myInvitations({ page: 1, page_size: 10 })
      pendingInvitationCount.value = result.total
    } catch (error) {
      const reason = (error as { reason?: string }).reason
      if (reason !== 'ORGANIZATION_DISABLED' && reason !== 'VERIFIED_EMAIL_REQUIRED') throw error
      pendingInvitationCount.value = 0
    }
    return pendingInvitationCount.value
  }

  return { items, loaded, enabled, page, pages, total, searching, searchQuery, pendingInvitationCount, activeId, active, load, search, setActive, refreshActive, refreshPendingInvitationCount }
})
