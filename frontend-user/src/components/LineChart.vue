<script setup lang="ts">
import { computed } from 'vue'
import type { TrendDataPoint } from '@/types'

const props = defineProps<{
  points: TrendDataPoint[]
}>()

const maxValue = computed(() => Math.max(1, ...props.points.map((p) => Math.max(p.requests || 0, p.total_tokens || 0))))

function pathFor(key: 'requests' | 'total_tokens') {
  if (!props.points.length) {
    return ''
  }
  const width = 100
  const height = 46
  const step = props.points.length > 1 ? width / (props.points.length - 1) : width
  return props.points
    .map((point, index) => {
      const x = index * step
      const y = height - ((point[key] || 0) / maxValue.value) * height
      return `${index === 0 ? 'M' : 'L'}${x.toFixed(2)} ${y.toFixed(2)}`
    })
    .join(' ')
}

const labels = computed(() => {
  if (props.points.length <= 4) {
    return props.points.map((p) => p.date)
  }
  return [props.points[0]?.date, props.points[Math.floor(props.points.length / 2)]?.date, props.points[props.points.length - 1]?.date].filter(Boolean)
})
</script>

<template>
  <div class="chartBox">
    <div class="chartLegend">
      <span><i class="blue" />请求</span>
      <span><i class="green" />Token</span>
    </div>
    <svg viewBox="0 0 100 50" preserveAspectRatio="none">
      <line x1="0" y1="8" x2="100" y2="8" />
      <line x1="0" y1="25" x2="100" y2="25" />
      <line x1="0" y1="42" x2="100" y2="42" />
      <path class="blueLine" :d="pathFor('requests')" />
      <path class="greenLine" :d="pathFor('total_tokens')" />
    </svg>
    <div class="chartAxis">
      <span v-for="labelItem in labels" :key="labelItem">{{ labelItem }}</span>
    </div>
  </div>
</template>
