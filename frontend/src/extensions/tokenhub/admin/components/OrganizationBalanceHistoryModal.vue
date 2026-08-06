<template>
  <BaseDialog :show="show" :title="t('admin.organizations.balanceHistory')" width="wide" @close="emit('close')">
    <div v-if="organization" class="space-y-4">
      <div class="flex items-center justify-between rounded-xl bg-gray-50 p-4 dark:bg-dark-700">
        <div>
          <p class="font-medium text-gray-900 dark:text-white">{{ organization.name }}</p>
          <p class="text-sm text-gray-500">{{ t('admin.organizations.currentBalance') }}</p>
        </div>
        <span class="text-xl font-bold text-gray-900 dark:text-white">${{ formatAmount(organization.balance) }}</span>
      </div>

      <div v-if="loading" class="py-12 text-center text-gray-500">{{ t('common.loading') }}</div>
      <div v-else-if="!items.length" class="py-12 text-center text-gray-500">{{ t('admin.organizations.noBalanceHistory') }}</div>
      <div v-else class="overflow-x-auto rounded-lg border border-gray-200 dark:border-dark-700">
        <table class="min-w-full divide-y divide-gray-200 text-sm dark:divide-dark-700">
          <thead class="bg-gray-50 dark:bg-dark-800">
            <tr>
              <th class="px-4 py-3 text-left font-medium text-gray-500">{{ t('admin.organizations.historyColumns.time') }}</th>
              <th class="px-4 py-3 text-left font-medium text-gray-500">{{ t('admin.organizations.historyColumns.type') }}</th>
              <th class="px-4 py-3 text-right font-medium text-gray-500">{{ t('admin.organizations.historyColumns.amount') }}</th>
              <th class="px-4 py-3 text-right font-medium text-gray-500">{{ t('admin.organizations.historyColumns.balance') }}</th>
              <th class="px-4 py-3 text-left font-medium text-gray-500">{{ t('admin.organizations.historyColumns.notes') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-gray-100 bg-white dark:divide-dark-800 dark:bg-dark-900">
            <tr v-for="item in items" :key="item.id">
              <td class="whitespace-nowrap px-4 py-3 text-gray-500">{{ formatDate(item.created_at) }}</td>
              <td class="whitespace-nowrap px-4 py-3 text-gray-700 dark:text-gray-300">{{ typeLabel(item.type) }}</td>
              <td class="whitespace-nowrap px-4 py-3 text-right font-medium" :class="item.amount >= 0 ? 'text-emerald-600' : 'text-amber-600'">
                {{ item.amount >= 0 ? '+' : '' }}${{ formatAmount(item.amount) }}
              </td>
              <td class="whitespace-nowrap px-4 py-3 text-right text-gray-700 dark:text-gray-300">${{ formatAmount(item.balance_after) }}</td>
              <td class="max-w-64 truncate px-4 py-3 text-gray-500" :title="item.notes">{{ item.notes || '-' }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <Pagination
        v-if="total > pageSize"
        :page="page"
        :total="total"
        :page-size="pageSize"
        @update:page="changePage"
        @update:pageSize="changePageSize"
      />
    </div>
    <template #footer>
      <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.close') }}</button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { organizationsAPI, type AdminOrganization, type AdminOrganizationBalanceTransaction } from '../api/organizations'
import { useAppStore } from '@/stores/app'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Pagination from '@/components/common/Pagination.vue'

const props = defineProps<{ show: boolean; organization: AdminOrganization | null }>()
const emit = defineEmits<{ close: [] }>()
const { t, locale } = useI18n()
const appStore = useAppStore()
const loading = ref(false)
const items = ref<AdminOrganizationBalanceTransaction[]>([])
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)

const load = async () => {
  if (!props.organization) return
  loading.value = true
  try {
    const data = await organizationsAPI.balanceHistory(props.organization.id, page.value, pageSize.value)
    items.value = data.items
    total.value = data.total
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.organizations.historyLoadFailed'))
  } finally {
    loading.value = false
  }
}

watch(() => props.show, (show) => {
  if (!show) return
  page.value = 1
  load()
})

const changePage = (value: number) => { page.value = value; load() }
const changePageSize = (value: number) => { pageSize.value = value; page.value = 1; load() }
const formatAmount = (value: number) => Math.abs(Number(value || 0)).toFixed(2)
const formatDate = (value: string) => new Intl.DateTimeFormat(locale.value.startsWith('zh') ? 'zh-CN' : 'en-US', {
  year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
}).format(new Date(value))
const typeLabel = (type: string) => t(`admin.organizations.transactionTypes.${type}`, type)
</script>
