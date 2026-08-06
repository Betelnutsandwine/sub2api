import { defineStore } from 'pinia'
import { ref } from 'vue'

export type NotificationType = 'success' | 'error' | 'warning' | 'info'

export interface AppNotification {
  id: number
  type: NotificationType
  message: string
  duration: number
}

let nextId = 0

export const useNotificationStore = defineStore('notifications', () => {
  const notifications = ref<AppNotification[]>([])

  function notify(type: NotificationType, message: string, duration?: number) {
    const id = ++nextId
    const resolvedDuration = duration ?? (type === 'error' || type === 'warning' ? 5000 : 3000)
    notifications.value.push({ id, type, message, duration: resolvedDuration })
    window.setTimeout(() => dismiss(id), resolvedDuration)
    return id
  }

  function success(message: string, duration?: number) { return notify('success', message, duration) }
  function error(message: string, duration?: number) { return notify('error', message, duration) }
  function warning(message: string, duration?: number) { return notify('warning', message, duration) }
  function info(message: string, duration?: number) { return notify('info', message, duration) }
  function dismiss(id: number) { notifications.value = notifications.value.filter((item) => item.id !== id) }
  function clear() { notifications.value = [] }

  return { notifications, notify, success, error, warning, info, dismiss, clear }
})
