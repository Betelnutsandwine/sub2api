<script setup lang="ts">
defineProps<{
  name: 'dashboard' | 'home' | 'key' | 'usage' | 'user' | 'building' | 'wallet' | 'currency' | 'shield' | 'book' | 'moon' | 'sun' | 'menu' | 'close' | 'bell' | 'copy' | 'download' | 'upload' | 'plus' | 'trash' | 'edit' | 'refresh' | 'logout' | 'check' | 'alert' | 'search' | 'chevronLeft' | 'chevronRight' | 'chevronDown' | 'chevronDoubleLeft' | 'chevronDoubleRight'
  size?: number
}>()
</script>

<template>
  <svg
    :width="size || 20"
    :height="size || 20"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="2"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <template v-if="name === 'dashboard'">
      <rect x="3" y="3" width="7" height="8" rx="1.5" />
      <rect x="14" y="3" width="7" height="5" rx="1.5" />
      <rect x="14" y="12" width="7" height="9" rx="1.5" />
      <rect x="3" y="15" width="7" height="6" rx="1.5" />
    </template>
    <template v-else-if="name === 'home'">
      <path d="M3 11.5 12 4l9 7.5" />
      <path d="M5 10.5V20h14v-9.5" />
      <path d="M9.5 20v-6h5v6" />
    </template>
    <template v-else-if="name === 'key'">
      <circle cx="7.5" cy="14.5" r="3.5" />
      <path d="M10 12l9-9 2 2-2 2 2 2-2 2-2-2-4.5 4.5" />
    </template>
    <template v-else-if="name === 'usage'">
      <path d="M4 19V5" />
      <path d="M4 19h16" />
      <path d="M8 16l3-5 3 3 5-8" />
    </template>
    <template v-else-if="name === 'user'">
      <circle cx="12" cy="8" r="4" />
      <path d="M4 21a8 8 0 0 1 16 0" />
    </template>
    <template v-else-if="name === 'building'">
      <path d="M4 21V5a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v16" />
      <path d="M17 9h2a2 2 0 0 1 2 2v10M8 7h2M13 7h1M8 11h2M13 11h1M8 15h2M13 15h1M3 21h19" />
    </template>
    <template v-else-if="name === 'wallet'">
      <path d="M4 7a3 3 0 0 1 3-3h12v16H6a2 2 0 0 1-2-2z" />
      <path d="M16 12h4" />
      <path d="M4 8h16" />
    </template>
    <template v-else-if="name === 'currency'">
      <circle cx="12" cy="12" r="9" />
      <path d="M8 8h8M9 12h6M12 8v9M9 17h6" />
    </template>
    <template v-else-if="name === 'shield'">
      <path d="M12 3 20 6v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z" />
      <path d="m9 12 2 2 4-5" />
    </template>
    <template v-else-if="name === 'book'">
      <path d="M4 5.5A2.5 2.5 0 0 1 6.5 3H20v17H6.5A2.5 2.5 0 0 1 4 17.5z" />
      <path d="M8 7h8M8 11h8M8 15h5" />
    </template>
    <template v-else-if="name === 'moon'">
      <path d="M20.5 14.5A8.5 8.5 0 0 1 9.5 3.5 8.5 8.5 0 1 0 20.5 14.5Z" />
    </template>
    <template v-else-if="name === 'sun'">
      <circle cx="12" cy="12" r="4" />
      <path d="M12 2v2M12 20v2M4.93 4.93l1.42 1.42M17.65 17.65l1.42 1.42M2 12h2M20 12h2M4.93 19.07l1.42-1.42M17.65 6.35l1.42-1.42" />
    </template>
    <template v-else-if="name === 'menu'">
      <path d="M4 6h16M4 12h16M4 18h16" />
    </template>
    <template v-else-if="name === 'close'">
      <path d="M18 6 6 18M6 6l12 12" />
    </template>
    <template v-else-if="name === 'bell'">
      <path d="M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9" />
      <path d="M10 21h4" />
    </template>
    <template v-else-if="name === 'copy'">
      <rect x="9" y="9" width="11" height="11" rx="2" />
      <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
    </template>
    <template v-else-if="name === 'download'">
      <path d="M12 3v12" />
      <path d="m7 10 5 5 5-5" />
      <path d="M5 21h14" />
    </template>
    <template v-else-if="name === 'upload'">
      <path d="M12 21V9" />
      <path d="m7 14 5-5 5 5" />
      <path d="M5 3h14" />
    </template>
    <template v-else-if="name === 'plus'">
      <path d="M12 5v14M5 12h14" />
    </template>
    <template v-else-if="name === 'trash'">
      <path d="M3 6h18M8 6V4h8v2M7 6l1 15h8l1-15" />
    </template>
    <template v-else-if="name === 'edit'">
      <path d="M12 20h9" />
      <path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z" />
    </template>
    <template v-else-if="name === 'refresh'">
      <path d="M21 12a9 9 0 0 1-15.5 6.2" />
      <path d="M3 12A9 9 0 0 1 18.5 5.8" />
      <path d="M18 2v4h-4M6 22v-4h4" />
    </template>
    <template v-else-if="name === 'logout'">
      <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" />
      <path d="M16 17l5-5-5-5M21 12H9" />
    </template>
    <template v-else-if="name === 'check'">
      <path d="m5 12 4 4L19 6" />
    </template>
    <template v-else-if="name === 'alert'">
      <path d="M12 9v4M12 17h.01" />
      <path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0Z" />
    </template>
    <template v-else-if="name === 'chevronLeft'">
      <path d="m15 18-6-6 6-6" />
    </template>
    <template v-else-if="name === 'chevronRight'">
      <path d="m9 18 6-6-6-6" />
    </template>
    <template v-else-if="name === 'chevronDown'">
      <path d="m6 9 6 6 6-6" />
    </template>
    <template v-else-if="name === 'chevronDoubleLeft'">
      <path d="m18.75 4.5-7.5 7.5 7.5 7.5" />
      <path d="m12.75 4.5-7.5 7.5 7.5 7.5" />
    </template>
    <template v-else-if="name === 'chevronDoubleRight'">
      <path d="m5.25 4.5 7.5 7.5-7.5 7.5" />
      <path d="m11.25 4.5 7.5 7.5-7.5 7.5" />
    </template>
    <template v-else>
      <circle cx="11" cy="11" r="7" />
      <path d="m21 21-4.3-4.3" />
    </template>
  </svg>
</template>
