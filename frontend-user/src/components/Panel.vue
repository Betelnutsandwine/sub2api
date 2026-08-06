<template>
  <section class="panel">
    <div v-if="$slots.title || title" class="panelHead">
      <h2><slot name="title">{{ title }}</slot></h2>
      <slot name="actions" />
    </div>
    <slot />
  </section>
</template>

<script setup lang="ts">
defineProps<{ title?: string }>()
</script>
