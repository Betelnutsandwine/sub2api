<script setup lang="ts">
import { computed } from 'vue'
import type { OrganizationLimitProgress } from '@/types'
import { dateTime, money } from '@/utils/format'

const props = withDefaults(defineProps<{ progress: OrganizationLimitProgress; compact?: boolean; label?: string }>(), { compact: false, label: '' })
const state = computed(() => props.progress.percentage == null ? 'unlimited' : props.progress.percentage >= 100 ? 'critical' : props.progress.percentage >= 80 ? 'warning' : 'normal')
const sourceLabel = computed(() => ({ organization: '继承企业设置', member: '成员设置', key: '密钥额度', group: '套餐额度', platform: '平台额度' } as Record<string, string>)[props.progress.source] || props.progress.source)
const limitText = computed(() => props.progress.limit_usd == null ? '不限额' : `${money(props.progress.used_usd)} / ${money(props.progress.limit_usd)}`)
</script>

<template>
  <div class="limitProgress" :class="[`is-${state}`, { compact }]">
    <div class="limitProgressHead">
      <span>{{ label || sourceLabel }}</span>
      <strong>{{ limitText }}</strong>
    </div>
    <div v-if="progress.percentage != null" class="limitProgressTrack" role="progressbar" :aria-valuenow="Math.min(progress.percentage, 100)" aria-valuemin="0" aria-valuemax="100">
      <span :style="{ width: `${Math.min(progress.percentage, 100)}%` }" />
    </div>
    <div v-if="!compact" class="limitProgressMeta">
      <span v-if="progress.remaining_usd != null">剩余 {{ money(progress.remaining_usd) }}</span>
      <span v-else>不限制可用额度</span>
      <span v-if="progress.resets_at">{{ dateTime(progress.resets_at) }} 重置</span>
    </div>
  </div>
</template>

<style scoped>
.limitProgress { min-width: 150px; display: grid; gap: 7px; }
.limitProgressHead,.limitProgressMeta { display:flex;align-items:center;justify-content:space-between;gap:10px; }
.limitProgressHead span,.limitProgressMeta { color:#7186a6;font-size:12px; }
.limitProgressHead strong { color:var(--text);font-size:13px; }
.limitProgressTrack { height:7px;overflow:hidden;border-radius:999px;background:#e6edf6; }
.limitProgressTrack span { height:100%;display:block;border-radius:inherit;background:#1aa899;transition:width .2s ease; }
.is-warning .limitProgressTrack span { background:#ee9b27; }
.is-critical .limitProgressTrack span { background:#df4d57; }
.is-warning .limitProgressHead strong { color:#bd7212; }
.is-critical .limitProgressHead strong { color:#cb3441; }
.is-unlimited .limitProgressHead strong { color:#168c82; }
.compact { gap:5px; }
:root[data-theme="dark"] .limitProgressTrack { background:#263d57; }
@media (max-width:640px){.limitProgress{min-width:0;width:100%;}.limitProgressMeta{align-items:flex-start;flex-direction:column;gap:3px;}}
</style>
