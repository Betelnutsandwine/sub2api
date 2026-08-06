<template>
  <BaseDialog :show="show" :title="t('admin.organizations.platformQuota.title')" width="wide" @close="emit('close')">
    <div v-if="organization" class="space-y-4">
      <p class="text-sm text-gray-600 dark:text-gray-400">
        {{ t('admin.organizations.platformQuota.subtitle', { name: organization.name }) }}
      </p>
      <div v-if="loading" class="py-10 text-center text-gray-500">{{ t('common.loading') }}</div>
      <div v-else class="overflow-x-auto">
        <table class="min-w-full text-sm">
          <thead>
            <tr class="border-b border-gray-200 text-gray-700 dark:border-dark-700 dark:text-gray-300">
              <th class="px-3 py-2 text-left font-medium">{{ t('admin.organizations.platformQuota.platform') }}</th>
              <th class="px-3 py-2 text-left font-medium">{{ t('admin.organizations.platformQuota.daily') }}</th>
              <th class="px-3 py-2 text-left font-medium">{{ t('admin.organizations.platformQuota.weekly') }}</th>
              <th class="px-3 py-2 text-left font-medium">{{ t('admin.organizations.platformQuota.monthly') }}</th>
              <th class="px-3 py-2 text-left font-medium">{{ t('admin.organizations.platformQuota.usage') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in quotas" :key="row.platform" class="border-b border-gray-100 dark:border-dark-800">
              <td class="px-3 py-2 font-mono text-gray-900 dark:text-white">{{ row.platform }}</td>
              <td v-for="window in windows" :key="window" class="px-3 py-2">
                <div class="flex items-center gap-1">
                  <input
                    v-model.number="row[`${window}_limit_usd`]"
                    type="number"
                    min="0"
                    step="0.01"
                    class="input w-24"
                    :placeholder="t('admin.organizations.platformQuota.unlimited')"
                  />
                  <button
                    type="button"
                    class="text-xs text-gray-400 hover:text-amber-500 disabled:opacity-50"
                    :disabled="resetting === `${row.platform}.${window}`"
                    :title="t('admin.organizations.platformQuota.reset')"
                    @click="reset(row.platform, window)"
                  >↻</button>
                </div>
              </td>
              <td class="whitespace-nowrap px-3 py-2 text-xs text-gray-500">
                {{ usage(row.daily_usage_usd) }} / {{ usage(row.weekly_usage_usd) }} / {{ usage(row.monthly_usage_usd) }}
              </td>
            </tr>
          </tbody>
        </table>
        <p class="mt-3 text-xs text-gray-500">{{ t('admin.organizations.platformQuota.hint') }}</p>
        <button type="button" class="btn btn-secondary mt-3 text-sm" @click="clearAll">
          {{ t('admin.organizations.platformQuota.clearAll') }}
        </button>
      </div>
    </div>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button type="button" class="btn btn-primary" :disabled="loading || submitting" @click="save">
          {{ submitting ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  organizationsAPI,
  type AdminOrganization,
  type AdminOrganizationPlatformQuota,
  type OrganizationQuotaPlatform,
  type OrganizationQuotaWindow,
} from '../api/organizations'
import { useAppStore } from '@/stores/app'
import BaseDialog from '@/components/common/BaseDialog.vue'

type QuotaRow = AdminOrganizationPlatformQuota & Record<`${OrganizationQuotaWindow}_limit_usd`, number | null>

const props = defineProps<{ show: boolean; organization: AdminOrganization | null }>()
const emit = defineEmits<{ close: []; success: [] }>()
const { t } = useI18n()
const appStore = useAppStore()
const windows: OrganizationQuotaWindow[] = ['daily', 'weekly', 'monthly']
const loading = ref(false)
const submitting = ref(false)
const resetting = ref('')
const quotas = ref<QuotaRow[]>([])

const load = async () => {
  if (!props.organization) return
  loading.value = true
  try {
    const data = await organizationsAPI.platformQuotas(props.organization.id)
    quotas.value = data.platform_quotas as QuotaRow[]
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.organizations.platformQuota.loadFailed'))
  } finally {
    loading.value = false
  }
}

watch(() => props.show, (show) => { if (show) load() })

const usage = (value: number) => Number(value || 0).toFixed(2)
const normalize = (value: number | null) => typeof value === 'number' && Number.isFinite(value) && value >= 0 ? value : null

const save = async () => {
  if (!props.organization) return
  for (const row of quotas.value) {
    for (const window of windows) {
      const value = row[`${window}_limit_usd`]
      if (typeof value === 'number' && (!Number.isFinite(value) || value < 0)) {
        appStore.showError(t('admin.organizations.platformQuota.invalidNumber'))
        return
      }
    }
  }
  submitting.value = true
  try {
    await organizationsAPI.updatePlatformQuotas(props.organization.id, quotas.value.map((row) => ({
      platform: row.platform,
      daily_limit_usd: normalize(row.daily_limit_usd),
      weekly_limit_usd: normalize(row.weekly_limit_usd),
      monthly_limit_usd: normalize(row.monthly_limit_usd),
    })))
    appStore.showSuccess(t('admin.organizations.platformQuota.updateSuccess'))
    emit('success')
    emit('close')
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.organizations.platformQuota.updateFailed'))
  } finally {
    submitting.value = false
  }
}

const clearAll = () => {
  for (const row of quotas.value) {
    row.daily_limit_usd = null
    row.weekly_limit_usd = null
    row.monthly_limit_usd = null
  }
}

const reset = async (platform: OrganizationQuotaPlatform, window: OrganizationQuotaWindow) => {
  if (!props.organization) return
  resetting.value = `${platform}.${window}`
  try {
    const data = await organizationsAPI.resetPlatformQuota(props.organization.id, platform, window)
    quotas.value = data.platform_quotas as QuotaRow[]
    appStore.showSuccess(t('admin.organizations.platformQuota.resetSuccess'))
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.organizations.platformQuota.resetFailed'))
  } finally {
    resetting.value = ''
  }
}
</script>
