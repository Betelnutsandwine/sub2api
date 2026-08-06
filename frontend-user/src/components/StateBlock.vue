<script setup lang="ts">
import AppIcon from './AppIcon.vue'

defineProps<{
  type?: 'loading' | 'empty' | 'error'
  title?: string
  message?: string
}>()

defineEmits<{ retry: [] }>()
</script>

<template>
  <div class="stateBlock" :class="type || 'empty'">
    <div class="stateMark">
      <span v-if="type === 'loading'" class="spinner" />
      <AppIcon v-else-if="type === 'error'" name="alert" :size="24" />
      <AppIcon v-else name="dashboard" :size="24" />
    </div>
    <strong>{{ title || (type === 'loading' ? '正在加载' : type === 'error' ? '加载失败' : '暂无数据') }}</strong>
    <p v-if="message">{{ message }}</p>
    <button v-if="type === 'error'" class="secondary tinyAction" @click="$emit('retry')">重试</button>
  </div>
</template>
