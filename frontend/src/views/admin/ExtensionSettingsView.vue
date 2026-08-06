<template>
  <AppLayout>
    <div class="space-y-6">
      <OrganizationFeatureSettings />

      <section class="card">
        <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
          <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
            {{ t('admin.extensionSettings.withdrawal.title') }}
          </h2>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
            {{ t('admin.extensionSettings.withdrawal.description') }}
          </p>
        </div>
        <div class="space-y-5 p-6">
          <div class="flex items-center justify-between gap-4">
            <div>
              <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                {{ t('admin.extensionSettings.withdrawal.enabled') }}
              </label>
              <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.extensionSettings.withdrawal.enabledHint') }}
              </p>
            </div>
            <Toggle
              v-model="withdrawalForm.enabled"
              :disabled="withdrawalLoading || withdrawalSaving"
              :aria-label="t('admin.extensionSettings.withdrawal.enabled')"
            />
          </div>
          <label class="block text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.extensionSettings.withdrawal.exchangeRate') }}
            <input
              v-model="withdrawalForm.exchangeRate"
              class="input mt-2 w-full sm:max-w-sm"
              type="number"
              min="0"
              step="0.01"
              :placeholder="t('admin.extensionSettings.withdrawal.exchangeRatePlaceholder')"
              :disabled="withdrawalLoading || withdrawalSaving"
            />
            <span class="mt-1 block text-xs font-normal text-gray-500 dark:text-gray-400">
              {{ t('admin.extensionSettings.withdrawal.exchangeRateHint') }}
            </span>
          </label>
          <div class="flex justify-end">
            <button type="button" class="btn btn-primary" :disabled="withdrawalLoading || withdrawalSaving" @click="saveWithdrawalSettings">
              {{ withdrawalSaving ? t('common.saving') : t('common.save') }}
            </button>
          </div>
        </div>
      </section>

      <section class="card">
        <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
          <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
            {{ t('admin.extensionSettings.trading.title') }}
          </h2>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
            {{ t('admin.extensionSettings.trading.description') }}
          </p>
        </div>
        <div class="space-y-5 p-6">
          <div class="flex items-center justify-between gap-4">
            <div>
              <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                {{ t('admin.trading.enabled') }}
              </label>
              <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.extensionSettings.trading.enabledHint') }}
              </p>
            </div>
            <Toggle
              v-model="tradingForm.enabled"
              :disabled="tradingLoading || tradingSaving"
              :aria-label="t('admin.trading.enabled')"
            />
          </div>
          <div class="grid gap-5 lg:grid-cols-2">
            <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t('admin.trading.sellerFee') }}
              <input
                v-model="tradingForm.sellerFeeRate"
                class="input mt-2 w-full"
                type="number"
                min="0"
                max="99.9999"
                step="0.0001"
                :disabled="tradingLoading || tradingSaving"
              />
              <span class="mt-1 block text-xs font-normal text-gray-500 dark:text-gray-400">
                {{ t('admin.extensionSettings.trading.sellerFeeHint') }}
              </span>
            </label>
            <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t('admin.trading.exchangeRate') }}
              <input
                v-model="tradingForm.exchangeRate"
                class="input mt-2 w-full"
                type="number"
                min="0"
                step="0.00000001"
                placeholder="7.20000000"
                :disabled="tradingLoading || tradingSaving"
              />
              <span class="mt-1 block text-xs font-normal text-gray-500 dark:text-gray-400">
                {{ t('admin.extensionSettings.trading.exchangeRateHint') }}
              </span>
            </label>
          </div>
          <div class="flex justify-end">
            <button type="button" class="btn btn-primary" :disabled="tradingLoading || tradingSaving" @click="saveTradingSettings">
              {{ tradingSaving ? t('common.saving') : t('common.save') }}
            </button>
          </div>
        </div>
      </section>
    </div>

    <TotpStepUpDialog :controller="stepUp" />
  </AppLayout>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Toggle from '@/components/common/Toggle.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import OrganizationFeatureSettings from '@/extensions/tokenhub/admin/components/OrganizationFeatureSettings.vue'
import financeAPI from '@/api/admin/finance'
import tradingAPI from '@/api/admin/trading'
import { useAppStore } from '@/stores/app'
import { useStepUp, isStepUpCancelled } from '@/composables/useStepUp'
import { extractApiErrorMessage } from '@/utils/apiError'

type NumericInput = string | number

const { t } = useI18n()
const appStore = useAppStore()
const stepUp = useStepUp()
const withdrawalLoading = ref(true)
const withdrawalSaving = ref(false)
const tradingLoading = ref(true)
const tradingSaving = ref(false)
const withdrawalForm = reactive<{ enabled: boolean; exchangeRate: NumericInput }>({ enabled: false, exchangeRate: '' })
const tradingForm = reactive<{ enabled: boolean; sellerFeeRate: NumericInput; exchangeRate: NumericInput }>({
  enabled: false,
  sellerFeeRate: '0',
  exchangeRate: '',
})

function showError(error: unknown, fallback: string) {
  if (isStepUpCancelled(error)) return
  appStore.showError(extractApiErrorMessage(error, fallback))
}

async function loadWithdrawalSettings() {
  withdrawalLoading.value = true
  try {
    const settings = await financeAPI.getSettings()
    withdrawalForm.enabled = settings.enabled
    withdrawalForm.exchangeRate = Number(settings.exchange_rate) > 0 ? settings.exchange_rate : ''
  } catch (error) {
    showError(error, t('admin.extensionSettings.withdrawal.loadFailed'))
  } finally {
    withdrawalLoading.value = false
  }
}

async function saveWithdrawalSettings() {
  const exchangeRate = Number(withdrawalForm.exchangeRate || 0)
  if (!Number.isFinite(exchangeRate) || exchangeRate < 0 || (withdrawalForm.enabled && exchangeRate <= 0)) {
    appStore.showError(t('admin.extensionSettings.withdrawal.invalidExchangeRate'))
    return
  }

  withdrawalSaving.value = true
  try {
    const settings = await stepUp.run(() => financeAPI.updateSettings(withdrawalForm.enabled, exchangeRate))
    withdrawalForm.enabled = settings.enabled
    withdrawalForm.exchangeRate = Number(settings.exchange_rate) > 0 ? settings.exchange_rate : ''
    appStore.showSuccess(t('admin.extensionSettings.withdrawal.saved'))
  } catch (error) {
    showError(error, t('admin.extensionSettings.withdrawal.saveFailed'))
  } finally {
    withdrawalSaving.value = false
  }
}

async function loadTradingSettings() {
  tradingLoading.value = true
  try {
    const settings = await tradingAPI.getSettings()
    tradingForm.enabled = settings.enabled
    tradingForm.sellerFeeRate = settings.seller_fee_rate
    tradingForm.exchangeRate = settings.usd_to_cny_rate || ''
  } catch (error) {
    showError(error, t('admin.extensionSettings.trading.loadFailed'))
  } finally {
    tradingLoading.value = false
  }
}

async function saveTradingSettings() {
  const sellerFeeRate = Number(tradingForm.sellerFeeRate)
  const exchangeRate = tradingForm.exchangeRate === '' ? 0 : Number(tradingForm.exchangeRate)
  if (!Number.isFinite(sellerFeeRate) || sellerFeeRate < 0 || sellerFeeRate >= 100 || !Number.isFinite(exchangeRate) || exchangeRate < 0) {
    appStore.showError(t('admin.extensionSettings.trading.invalidSettings'))
    return
  }

  tradingSaving.value = true
  try {
    const settings = await stepUp.run(() => tradingAPI.updateSettings({
      enabled: tradingForm.enabled,
      seller_fee_rate: tradingForm.sellerFeeRate,
      usd_to_cny_rate: tradingForm.exchangeRate,
    }))
    tradingForm.enabled = settings.enabled
    tradingForm.sellerFeeRate = settings.seller_fee_rate
    tradingForm.exchangeRate = settings.usd_to_cny_rate || ''
    appStore.showSuccess(t('admin.extensionSettings.trading.saved'))
  } catch (error) {
    showError(error, t('admin.extensionSettings.trading.saveFailed'))
  } finally {
    tradingSaving.value = false
  }
}

onMounted(() => {
  void loadWithdrawalSettings()
  void loadTradingSettings()
})
</script>
