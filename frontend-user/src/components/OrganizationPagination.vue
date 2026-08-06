<script setup lang="ts">
import AppIcon from './AppIcon.vue'

const props = defineProps<{ page: number; pageSize: number; total: number; pages: number }>()
const emit = defineEmits<{ page: [value: number]; pageSize: [value: number] }>()

function changeSize(event: Event) {
  emit('pageSize', Number((event.target as HTMLSelectElement).value))
}
</script>

<template>
  <footer class="organizationPagination">
    <span>共 {{ total }} 条</span>
    <div class="paginationButtons">
      <button class="iconButton" :disabled="props.page <= 1" title="上一页" @click="emit('page', props.page - 1)">
        <AppIcon name="chevronLeft" :size="18" />
      </button>
      <b>第 {{ props.page }} / {{ props.pages }} 页</b>
      <button class="iconButton" :disabled="props.page >= props.pages" title="下一页" @click="emit('page', props.page + 1)">
        <AppIcon name="chevronRight" :size="18" />
      </button>
    </div>
    <select :value="props.pageSize" aria-label="每页数量" @change="changeSize">
      <option :value="10">10 条/页</option>
      <option :value="20">20 条/页</option>
      <option :value="50">50 条/页</option>
    </select>
  </footer>
</template>
