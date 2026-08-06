<template>
  <div class="card">
    <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
        {{ t('admin.organizations.featureSettings.title') }}
      </h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
        {{ t('admin.organizations.featureSettings.description') }}
      </p>
    </div>
    <div class="p-6">
      <div class="flex items-center justify-between gap-4">
        <div>
          <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.organizations.featureSettings.enabled') }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.organizations.featureSettings.enabledHint') }}
          </p>
        </div>
        <Toggle
          :model-value="organizationEnabled"
          :disabled="loading || saving"
          :aria-label="t('admin.organizations.featureSettings.enabled')"
          :aria-busy="loading || saving"
          @update:model-value="updateOrganizationEnabled"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { settingsAPI } from '@/api/admin/settings'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import Toggle from '@/components/common/Toggle.vue'

const { t } = useI18n()
const appStore = useAppStore()
const organizationEnabled = ref(true)
const loading = ref(true)
const saving = ref(false)

const loadSettings = async () => {
  loading.value = true
  try {
    const settings = await settingsAPI.getSettings()
    organizationEnabled.value = settings.organization_enabled ?? true
  } catch (error: unknown) {
    appStore.showError(extractApiErrorMessage(error, t('admin.organizations.featureSettings.loadFailed')))
  } finally {
    loading.value = false
  }
}

const updateOrganizationEnabled = async (value: boolean) => {
  if (loading.value || saving.value) return

  const previousValue = organizationEnabled.value
  organizationEnabled.value = value
  saving.value = true
  try {
    const settings = await settingsAPI.updateSettings({ organization_enabled: value })
    organizationEnabled.value = settings.organization_enabled ?? value
    appStore.showSuccess(t('admin.organizations.featureSettings.saved'))
  } catch (error: unknown) {
    organizationEnabled.value = previousValue
    appStore.showError(extractApiErrorMessage(error, t('admin.organizations.featureSettings.saveFailed')))
  } finally {
    saving.value = false
  }
}

onMounted(loadSettings)
</script>
