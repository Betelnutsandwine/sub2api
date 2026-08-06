<template>
  <component
    :is="contribution.component"
    v-for="(contribution, index) in contributions"
    :key="`${name}:${index}`"
    v-bind="$attrs"
  />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { getUIContributions } from './index'

defineOptions({ inheritAttrs: false })

const props = defineProps<{ name: string }>()
const contributions = computed(() => getUIContributions(props.name))
</script>
