<script setup lang="ts">
import AppIcon from './AppIcon.vue'

defineProps<{
  label: string
  value: string | number
  hint?: string
  detail?: string
  icon: 'dashboard' | 'key' | 'usage' | 'wallet' | 'user' | 'alert'
  tone?: 'blue' | 'green' | 'orange' | 'red' | 'purple'
}>()
</script>

<template>
  <article class="statCard">
    <div class="statIcon" :class="tone || 'blue'">
      <AppIcon :name="icon" :size="26" />
    </div>
    <div class="statText">
      <span>{{ label }}</span>
      <strong>{{ value }}</strong>
      <small v-if="hint || detail">{{ hint || detail }}</small>
    </div>
  </article>
</template>
