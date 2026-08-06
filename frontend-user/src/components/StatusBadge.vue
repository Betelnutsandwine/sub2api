<script setup lang="ts">
const props = defineProps<{ value?: string | null; text?: string }>()

function tone(value?: string | null) {
  const normalized = String(value || '').toLowerCase()
  if (['active', 'operational', 'completed', 'paid', 'success', 'accepted'].includes(normalized)) {
    return 'ok'
  }
  if (['pending', 'degraded', 'recharging', 'suspended'].includes(normalized)) {
    return 'warn'
  }
  if (['disabled', 'inactive', 'failed', 'error', 'expired', 'cancelled', 'closed', 'revoked', 'declined'].includes(normalized)) {
    return 'bad'
  }
  return 'neutral'
}

function label(value?: string | null) {
  const map: Record<string, string> = {
    active: '启用',
    inactive: '停用',
    disabled: '禁用',
    operational: '可用',
    degraded: '降级',
    failed: '失败',
    error: '错误',
    pending: '待支付',
    paid: '已支付',
    completed: '已完成',
    expired: '已过期',
    cancelled: '已取消',
    suspended: '已暂停',
    closed: '已关闭',
    accepted: '已接受',
    declined: '已拒绝',
    revoked: '已撤销'
  }
  const key = String(value || '').toLowerCase()
  return map[key] || value || '未知'
}
</script>

<template>
  <span class="badge" :class="tone(props.value)">{{ props.text || label(props.value) }}</span>
</template>
