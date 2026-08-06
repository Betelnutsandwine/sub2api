<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import AppIcon from './AppIcon.vue'

type DialogSize = 'sm' | 'md' | 'lg' | 'xl'

const props = withDefaults(defineProps<{
  open: boolean
  title: string
  description?: string
  size?: DialogSize
  busy?: boolean
  closeOnBackdrop?: boolean
  closeOnEscape?: boolean
  showClose?: boolean
}>(), {
  description: '',
  size: 'md',
  busy: false,
  closeOnBackdrop: false,
  closeOnEscape: true,
  showClose: true
})

const emit = defineEmits<{ close: [] }>()
const panel = ref<HTMLElement | null>(null)
const titleId = `dialog-title-${Math.random().toString(36).slice(2)}`
const descriptionId = `dialog-description-${Math.random().toString(36).slice(2)}`
let previousFocus: HTMLElement | null = null
let bodyLocked = false

const panelClass = computed(() => `dialogPanel dialogPanel-${props.size}`)

function requestClose() {
  if (!props.busy) emit('close')
}

function lockBody() {
  if (bodyLocked) return
  const count = Number(document.body.dataset.dialogLockCount || 0) + 1
  document.body.dataset.dialogLockCount = String(count)
  document.body.classList.add('dialog-open')
  bodyLocked = true
}

function unlockBody() {
  if (!bodyLocked) return
  const count = Math.max(0, Number(document.body.dataset.dialogLockCount || 1) - 1)
  if (count) document.body.dataset.dialogLockCount = String(count)
  else {
    delete document.body.dataset.dialogLockCount
    document.body.classList.remove('dialog-open')
  }
  bodyLocked = false
}

function onBackdrop() {
  if (props.closeOnBackdrop) requestClose()
}

function focusableElements() {
  if (!panel.value) return []
  return Array.from(panel.value.querySelectorAll<HTMLElement>(
    'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
  )).filter((element) => !element.hasAttribute('hidden') && element.offsetParent !== null)
}

function onKeydown(event: KeyboardEvent) {
  if (!props.open) return
  if (event.key === 'Escape' && props.closeOnEscape) {
    event.preventDefault()
    requestClose()
    return
  }
  if (event.key !== 'Tab') return
  const focusable = focusableElements()
  if (!focusable.length) {
    event.preventDefault()
    panel.value?.focus()
    return
  }
  const first = focusable[0]
  const last = focusable[focusable.length - 1]
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    first.focus()
  }
}

watch(() => props.open, async (open) => {
  if (open) {
    previousFocus = document.activeElement as HTMLElement
    lockBody()
    await nextTick()
    const target = panel.value?.querySelector<HTMLElement>('[autofocus]') || focusableElements()[0] || panel.value
    target?.focus()
  } else {
    unlockBody()
    previousFocus?.focus?.()
    previousFocus = null
  }
}, { immediate: true })

onBeforeUnmount(() => {
  unlockBody()
  previousFocus?.focus?.()
})
</script>

<template>
  <Teleport to="body">
    <Transition name="dialog">
      <div v-if="open" class="dialogLayer" @mousedown.self="onBackdrop">
        <section
          ref="panel"
          :class="panelClass"
          role="dialog"
          aria-modal="true"
          :aria-labelledby="titleId"
          :aria-describedby="description ? descriptionId : undefined"
          tabindex="-1"
          @keydown="onKeydown"
        >
          <header class="dialogHeader">
            <div>
              <h2 :id="titleId">{{ title }}</h2>
              <p v-if="description" :id="descriptionId">{{ description }}</p>
            </div>
            <button
              v-if="showClose"
              type="button"
              class="iconButton dialogClose"
              aria-label="关闭弹窗"
              :disabled="busy"
              @click="requestClose"
            >
              <AppIcon name="close" :size="18" />
            </button>
          </header>
          <div class="dialogBody"><slot /></div>
          <footer v-if="$slots.footer" class="dialogFooter"><slot name="footer" /></footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
