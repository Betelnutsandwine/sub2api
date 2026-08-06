import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { announcementsApi } from '@/api'
import type { UserAnnouncement } from '@/types'
import { errorMessage } from '@/utils/format'

export const useAnnouncementStore = defineStore('userAnnouncements', () => {
  const announcements = ref<UserAnnouncement[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref('')

  const unreadCount = computed(() => announcements.value.filter((item) => !item.read_at).length)

  async function fetchAnnouncements(force = false) {
    if (loading.value) {
      return announcements.value
    }
    if (loaded.value && !force) {
      return announcements.value
    }

    loading.value = true
    error.value = ''
    try {
      announcements.value = await announcementsApi.list(false)
      loaded.value = true
      return announcements.value
    } catch (err) {
      loaded.value = false
      error.value = errorMessage(err, '公告加载失败')
      throw err
    } finally {
      loading.value = false
    }
  }

  async function markAsRead(id: number) {
    await announcementsApi.markRead(id)
    const item = announcements.value.find((announcement) => announcement.id === id)
    if (item && !item.read_at) {
      item.read_at = new Date().toISOString()
    }
  }

  async function markAllAsRead() {
    const unread = announcements.value.filter((item) => !item.read_at)
    if (!unread.length) {
      return
    }
    loading.value = true
    error.value = ''
    try {
      await Promise.all(unread.map((item) => announcementsApi.markRead(item.id)))
      const readAt = new Date().toISOString()
      announcements.value.forEach((item) => {
        if (!item.read_at) {
          item.read_at = readAt
        }
      })
    } catch (err) {
      error.value = errorMessage(err, '公告更新失败')
      throw err
    } finally {
      loading.value = false
    }
  }

  function reset() {
    announcements.value = []
    loading.value = false
    loaded.value = false
    error.value = ''
  }

  return {
    announcements,
    loading,
    error,
    unreadCount,
    fetchAnnouncements,
    markAsRead,
    markAllAsRead,
    reset
  }
})
