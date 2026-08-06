<template>
  <AppLayout>
    <TablePageLayout>
      <template #filters>
        <div class="space-y-4">
          <div class="flex flex-col justify-between gap-4 lg:flex-row lg:items-center">
            <div class="flex flex-1 flex-wrap items-center gap-3">
              <div class="relative w-full sm:w-72">
                <Icon name="search" size="md" class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
                <input
                  v-model="searchQuery"
                  class="input pl-10"
                  type="search"
                  :placeholder="t('admin.organizations.searchPlaceholder')"
                />
              </div>
              <Select v-model="statusFilter" class="w-44" :options="statusOptions" />
            </div>
            <button class="btn btn-secondary" :disabled="loading" :title="t('common.refresh')" @click="loadOrganizations">
              <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
            </button>
          </div>
        </div>
      </template>

      <template #table>
        <DataTable :columns="columns" :data="filteredOrganizations" :loading="loading" default-sort-key="created_at" default-sort-order="desc">
          <template #cell-name="{ row }">
            <div>
              <p class="font-medium text-gray-900 dark:text-white">{{ row.name }}</p>
              <p class="text-xs text-gray-500 dark:text-dark-400">{{ row.owner_email || `#${row.created_by}` }}</p>
            </div>
          </template>

          <template #cell-id="{ value }">
            <span class="font-mono text-xs text-gray-500">#{{ value }}</span>
          </template>

          <template #cell-balance="{ value }">
            <span class="font-medium text-gray-900 dark:text-white">${{ formatBalance(value) }}</span>
          </template>

          <template #cell-frozen_balance="{ value }">
            <span class="text-gray-600 dark:text-gray-300">${{ formatBalance(value) }}</span>
          </template>

          <template #cell-member_count="{ row }">
            <span>{{ row.member_count }} / {{ row.max_members }}</span>
          </template>

          <template #cell-status="{ value }">
            <StatusBadge :status="value" :label="t(`admin.organizations.statuses.${value}`)" />
          </template>

          <template #cell-created_at="{ value }">
            <span class="text-gray-500 dark:text-dark-400">{{ formatDate(value) }}</span>
          </template>

          <template #cell-actions="{ row }">
            <div class="flex items-center gap-1">
              <button
                class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-gray-100 hover:text-primary-600 dark:hover:bg-dark-700 dark:hover:text-primary-400"
                @click="openEdit(row)"
              >
                <Icon name="edit" size="sm" />
                <span class="text-xs">{{ t('common.edit') }}</span>
              </button>
              <button
                class="action-menu-trigger flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-900 dark:hover:bg-dark-700 dark:hover:text-white"
                @click="openActionMenu(row, $event)"
              >
                <Icon name="more" size="sm" />
                <span class="text-xs">{{ t('common.more') }}</span>
              </button>
            </div>
          </template>

          <template #empty>
            <div class="flex flex-col items-center py-4">
              <Icon name="inbox" size="xl" class="mb-4 h-12 w-12 text-gray-400" />
              <p class="text-lg font-medium text-gray-900 dark:text-gray-100">{{ t('admin.organizations.empty') }}</p>
              <p class="mt-1 text-sm text-gray-500">{{ t('admin.organizations.emptyDescription') }}</p>
            </div>
          </template>
        </DataTable>
      </template>
    </TablePageLayout>

    <Teleport to="body">
      <div
        v-if="activeOrganization && menuPosition"
        class="action-menu-content fixed z-[9999] w-48 overflow-hidden rounded-xl bg-white py-1 shadow-lg ring-1 ring-black/5 dark:bg-dark-800 dark:ring-white/10"
        :style="{ top: `${menuPosition.top}px`, left: `${menuPosition.left}px` }"
      >
        <button class="flex w-full items-center gap-2 px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700" @click="openRecharge(activeOrganization); closeActionMenu()">
          <Icon name="plus" size="sm" class="text-emerald-500" />
          {{ t('admin.organizations.recharge') }}
        </button>
        <button class="flex w-full items-center gap-2 px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700" @click="openRefund(activeOrganization); closeActionMenu()">
          <svg class="h-4 w-4 text-amber-500" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M20 12H4" /></svg>
          {{ t('admin.organizations.refund') }}
        </button>
        <div class="my-1 border-t border-gray-100 dark:border-dark-700" />
        <button class="flex w-full items-center gap-2 px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700" @click="openPlatformQuotas(activeOrganization); closeActionMenu()">
          <Icon name="chartBar" size="sm" class="text-gray-400" />
          {{ t('admin.organizations.platformQuota.menuItem') }}
        </button>
        <button class="flex w-full items-center gap-2 px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700" @click="openHistory(activeOrganization); closeActionMenu()">
          <Icon name="dollar" size="sm" class="text-gray-400" />
          {{ t('admin.organizations.balanceHistory') }}
        </button>
      </div>
    </Teleport>

    <OrganizationBalanceModal
      :show="showRechargeModal"
      :organization="selectedOrganization"
      :operation="balanceOperation"
      @close="closeRecharge"
      @success="loadOrganizations"
    />
    <OrganizationEditModal
      :show="showEditModal"
      :organization="editingOrganization"
      @close="closeEdit"
      @success="loadOrganizations"
    />
    <OrganizationBalanceHistoryModal
      :show="showHistoryModal"
      :organization="historyOrganization"
      @close="closeHistory"
    />
    <OrganizationPlatformQuotaModal
      :show="showPlatformQuotaModal"
      :organization="platformQuotaOrganization"
      @close="closePlatformQuotas"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { organizationsAPI, type AdminOrganization } from '../api/organizations'
import { useAppStore } from '@/stores/app'
import type { Column } from '@/components/common/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import Select from '@/components/common/Select.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import Icon from '@/components/icons/Icon.vue'
import OrganizationBalanceModal from '../components/OrganizationBalanceModal.vue'
import OrganizationEditModal from '../components/OrganizationEditModal.vue'
import OrganizationBalanceHistoryModal from '../components/OrganizationBalanceHistoryModal.vue'
import OrganizationPlatformQuotaModal from '../components/OrganizationPlatformQuotaModal.vue'

const { t, locale } = useI18n()
const appStore = useAppStore()
const loading = ref(false)
const organizations = ref<AdminOrganization[]>([])
const searchQuery = ref('')
const statusFilter = ref('')
const showRechargeModal = ref(false)
const selectedOrganization = ref<AdminOrganization | null>(null)
const balanceOperation = ref<'add' | 'subtract'>('add')
const showEditModal = ref(false)
const editingOrganization = ref<AdminOrganization | null>(null)
const showHistoryModal = ref(false)
const historyOrganization = ref<AdminOrganization | null>(null)
const showPlatformQuotaModal = ref(false)
const platformQuotaOrganization = ref<AdminOrganization | null>(null)
const activeMenuId = ref<number | null>(null)
const menuPosition = ref<{ top: number; left: number } | null>(null)
const activeOrganization = computed(() => organizations.value.find((item) => item.id === activeMenuId.value) || null)

const columns = computed<Column[]>(() => [
  { key: 'name', label: t('admin.organizations.columns.name'), sortable: true },
  { key: 'id', label: t('admin.organizations.columns.id'), sortable: true },
  { key: 'balance', label: t('admin.organizations.columns.balance'), sortable: true },
  { key: 'frozen_balance', label: t('admin.organizations.columns.frozenBalance'), sortable: true },
  { key: 'member_count', label: t('admin.organizations.columns.members'), sortable: true },
  { key: 'status', label: t('admin.organizations.columns.status'), sortable: true },
  { key: 'created_at', label: t('admin.organizations.columns.createdAt'), sortable: true },
  { key: 'actions', label: t('admin.organizations.columns.actions') },
])

const statusOptions = computed(() => [
  { value: '', label: t('admin.organizations.allStatuses') },
  { value: 'active', label: t('admin.organizations.statuses.active') },
  { value: 'suspended', label: t('admin.organizations.statuses.suspended') },
  { value: 'closed', label: t('admin.organizations.statuses.closed') },
])

const filteredOrganizations = computed(() => {
  const query = searchQuery.value.trim().toLowerCase()
  return organizations.value.filter((item) => {
    const matchesStatus = !statusFilter.value || item.status === statusFilter.value
    const matchesQuery = !query
      || item.name.toLowerCase().includes(query)
      || item.owner_email.toLowerCase().includes(query)
      || String(item.id).includes(query)
    return matchesStatus && matchesQuery
  })
})

const formatBalance = (value: number) => Number(value || 0).toFixed(2)
const formatDate = (value: string) => new Intl.DateTimeFormat(locale.value === 'zh' ? 'zh-CN' : 'en-US', {
  year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
}).format(new Date(value))

const loadOrganizations = async () => {
  loading.value = true
  try {
    organizations.value = await organizationsAPI.list()
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.organizations.loadFailed'))
  } finally {
    loading.value = false
  }
}

const openRecharge = (organization: AdminOrganization) => {
  selectedOrganization.value = organization
  balanceOperation.value = 'add'
  showRechargeModal.value = true
}

const openRefund = (organization: AdminOrganization) => {
  selectedOrganization.value = organization
  balanceOperation.value = 'subtract'
  showRechargeModal.value = true
}

const closeRecharge = () => {
  showRechargeModal.value = false
  selectedOrganization.value = null
}

const openEdit = (organization: AdminOrganization) => {
  editingOrganization.value = organization
  showEditModal.value = true
}

const closeEdit = () => {
  showEditModal.value = false
  editingOrganization.value = null
}

const openHistory = (organization: AdminOrganization) => {
  historyOrganization.value = organization
  showHistoryModal.value = true
}
const closeHistory = () => { showHistoryModal.value = false; historyOrganization.value = null }

const openPlatformQuotas = (organization: AdminOrganization) => {
  platformQuotaOrganization.value = organization
  showPlatformQuotaModal.value = true
}
const closePlatformQuotas = () => { showPlatformQuotaModal.value = false; platformQuotaOrganization.value = null }

const closeActionMenu = () => { activeMenuId.value = null; menuPosition.value = null }
const openActionMenu = (organization: AdminOrganization, event: MouseEvent) => {
  if (activeMenuId.value === organization.id) {
    closeActionMenu()
    return
  }
  const target = event.currentTarget as HTMLElement
  const rect = target.getBoundingClientRect()
  const width = 192
  const height = 180
  const left = Math.max(8, Math.min(rect.right - width, window.innerWidth - width - 8))
  const top = Math.max(8, Math.min(rect.bottom + 4, window.innerHeight - height - 8))
  activeMenuId.value = organization.id
  menuPosition.value = { top, left }
}

const handleOutsideClick = (event: MouseEvent) => {
  const target = event.target as HTMLElement
  if (!target.closest('.action-menu-trigger') && !target.closest('.action-menu-content')) closeActionMenu()
}

onMounted(() => {
  loadOrganizations()
  document.addEventListener('click', handleOutsideClick)
  window.addEventListener('scroll', closeActionMenu, true)
})

onUnmounted(() => {
  document.removeEventListener('click', handleOutsideClick)
  window.removeEventListener('scroll', closeActionMenu, true)
})
</script>
