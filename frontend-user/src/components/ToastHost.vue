<script setup lang="ts">
import { storeToRefs } from 'pinia'
import AppIcon from './AppIcon.vue'
import { useNotificationStore, type NotificationType } from '@/stores/notifications'

const store = useNotificationStore()
const { notifications } = storeToRefs(store)

function icon(type: NotificationType): 'check' | 'alert' {
  return type === 'success' ? 'check' : 'alert'
}
</script>

<template>
  <Teleport to="body">
    <div class="toastHost" aria-live="polite" aria-atomic="false">
      <TransitionGroup name="toast">
        <article
          v-for="item in notifications"
          :key="item.id"
          class="toastItem"
          :class="`toastItem-${item.type}`"
          :role="item.type === 'error' ? 'alert' : 'status'"
        >
          <span class="toastIcon"><AppIcon :name="icon(item.type)" :size="19" /></span>
          <p>{{ item.message }}</p>
          <button type="button" aria-label="关闭提示" @click="store.dismiss(item.id)">
            <AppIcon name="close" :size="16" />
          </button>
          <span class="toastProgress" :style="{ animationDuration: `${item.duration}ms` }" />
        </article>
      </TransitionGroup>
    </div>
  </Teleport>
</template>
