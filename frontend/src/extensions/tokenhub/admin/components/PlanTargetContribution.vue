<template>
  <div>
    <label class="input-label">{{ t('payment.admin.targetType') }} <span class="text-red-500">*</span></label>
    <Select :model-value="targetType" :options="targetTypeOptions" @update:model-value="updateTarget" />
    <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('payment.admin.targetTypeHint') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/components/common/Select.vue'

defineProps<{ targetType: 'personal' | 'organization' }>()
const emit = defineEmits<{ 'update:targetType': [value: 'personal' | 'organization'] }>()
const { t } = useI18n()
const targetTypeOptions = computed(() => [
  { value: 'personal', label: t('payment.admin.targetTypePersonal') },
  { value: 'organization', label: t('payment.admin.targetTypeOrganization') },
])

function updateTarget(value: string | number | boolean | null) {
  emit('update:targetType', value === 'organization' ? 'organization' : 'personal')
}
</script>
