<template>
  <BaseDialog
    :show="show"
    :title="operation === 'add' ? t('admin.organizations.recharge') : t('admin.organizations.refund')"
    width="narrow"
    @close="emit('close')"
  >
    <form v-if="organization" id="organization-balance-form" class="space-y-5" @submit.prevent="submit">
      <div class="flex items-center gap-3 rounded-xl bg-gray-50 p-4 dark:bg-dark-700">
        <div class="flex h-10 w-10 items-center justify-center rounded-full bg-emerald-100 text-lg font-medium text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300">
          {{ organization.name.charAt(0).toUpperCase() }}
        </div>
        <div class="min-w-0 flex-1">
          <p class="truncate font-medium text-gray-900 dark:text-white">{{ organization.name }}</p>
          <p class="text-sm text-gray-500 dark:text-dark-400">
            {{ t('admin.organizations.currentBalance') }}: ${{ formatBalance(organization.balance) }}
          </p>
        </div>
      </div>

      <div>
        <label class="input-label">{{ operation === 'add' ? t('admin.organizations.rechargeAmount') : t('admin.organizations.refundAmount') }}</label>
        <div class="flex gap-2">
          <div class="relative flex-1">
            <span class="absolute left-3 top-1/2 -translate-y-1/2 font-medium text-gray-500">$</span>
            <input v-model.number="form.amount" class="input pl-8" type="number" min="0" step="any" required />
          </div>
          <button v-if="operation === 'subtract'" type="button" class="btn btn-secondary" @click="form.amount = organization.balance">
            {{ t('admin.organizations.refundAll') }}
          </button>
        </div>
      </div>

      <div>
        <label class="input-label">{{ t('admin.organizations.notes') }}</label>
        <textarea
          v-model="form.notes"
          rows="3"
          class="input"
          :placeholder="t('admin.organizations.notesPlaceholder')"
        />
      </div>

      <div v-if="form.amount > 0" class="rounded-xl border border-emerald-200 bg-emerald-50 p-4 dark:border-emerald-800 dark:bg-emerald-950/30">
        <div class="flex items-center justify-between text-sm">
          <span class="text-gray-700 dark:text-gray-300">{{ t('admin.organizations.newBalance') }}</span>
          <span class="font-bold text-gray-900 dark:text-white">
            ${{ formatBalance(operation === 'add' ? organization.balance + form.amount : organization.balance - form.amount) }}
          </span>
        </div>
      </div>
    </form>

    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button
          type="submit"
          form="organization-balance-form"
          class="btn text-white"
          :class="operation === 'add' ? 'bg-emerald-600 hover:bg-emerald-700' : 'bg-amber-600 hover:bg-amber-700'"
          :disabled="submitting || form.amount <= 0"
        >
          {{ submitting ? t('common.processing') : operation === 'add' ? t('admin.organizations.confirmRecharge') : t('admin.organizations.confirmRefund') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { organizationsAPI, type AdminOrganization } from '../api/organizations'
import { useAppStore } from '@/stores/app'
import BaseDialog from '@/components/common/BaseDialog.vue'

const props = defineProps<{ show: boolean; organization: AdminOrganization | null; operation: 'add' | 'subtract' }>()
const emit = defineEmits<{ close: []; success: [] }>()
const { t } = useI18n()
const appStore = useAppStore()
const submitting = ref(false)
const form = reactive({ amount: 0, notes: '' })

watch(
  () => props.show,
  (show) => {
    if (show) {
      form.amount = 0
      form.notes = ''
    }
  },
)

const formatBalance = (value: number) => {
  const formatted = value.toFixed(8).replace(/\.?0+$/, '')
  const parts = formatted.split('.')
  if (parts.length === 1) return `${formatted}.00`
  return parts[1].length === 1 ? `${formatted}0` : formatted
}

const submit = async () => {
  if (!props.organization || !Number.isFinite(form.amount) || form.amount <= 0) {
    appStore.showError(t('admin.organizations.amountRequired'))
    return
  }
  if (props.operation === 'subtract' && form.amount > props.organization.balance) {
    appStore.showError(t('admin.organizations.insufficientBalance'))
    return
  }
  submitting.value = true
  try {
    if (props.operation === 'add') {
      await organizationsAPI.recharge(props.organization.id, form.amount, form.notes)
      appStore.showSuccess(t('admin.organizations.rechargeSuccess'))
    } else {
      await organizationsAPI.refund(props.organization.id, form.amount, form.notes)
      appStore.showSuccess(t('admin.organizations.refundSuccess'))
    }
    emit('success')
    emit('close')
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || (props.operation === 'add' ? t('admin.organizations.rechargeFailed') : t('admin.organizations.refundFailed')))
  } finally {
    submitting.value = false
  }
}
</script>
