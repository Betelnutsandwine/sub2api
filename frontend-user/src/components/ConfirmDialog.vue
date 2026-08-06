<script setup lang="ts">
import BaseDialog from './BaseDialog.vue'
import AppIcon from './AppIcon.vue'

withDefaults(defineProps<{
  open: boolean
  title: string
  message: string
  confirmText?: string
  cancelText?: string
  tone?: 'default' | 'warning' | 'danger'
  busy?: boolean
}>(), {
  confirmText: '确认',
  cancelText: '取消',
  tone: 'default',
  busy: false
})

defineEmits<{ confirm: []; cancel: [] }>()
</script>

<template>
  <BaseDialog
    :open="open"
    :title="title"
    size="sm"
    :busy="busy"
    :close-on-escape="!busy"
    @close="$emit('cancel')"
  >
    <div class="confirmDialogBody" :class="`confirmDialogBody-${tone}`">
      <span class="confirmDialogIcon"><AppIcon :name="tone === 'default' ? 'check' : 'alert'" :size="24" /></span>
      <p>{{ message }}</p>
    </div>
    <template #footer>
      <button type="button" class="secondary" :disabled="busy" @click="$emit('cancel')">{{ cancelText }}</button>
      <button
        type="button"
        :class="tone === 'danger' ? 'dangerButton' : 'primary'"
        :disabled="busy"
        @click="$emit('confirm')"
      >
        {{ busy ? '处理中…' : confirmText }}
      </button>
    </template>
  </BaseDialog>
</template>
