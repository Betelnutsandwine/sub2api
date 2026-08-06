<template>
  <BaseDialog
    :show="show"
    :title="t('admin.organizations.editTitle')"
    width="normal"
    @close="emit('close')"
  >
    <form v-if="organization" id="organization-edit-form" class="space-y-5" @submit.prevent="submit">
      <div>
        <label class="input-label">{{ t('admin.organizations.name') }}</label>
        <input
          v-model="form.name"
          class="input"
          type="text"
          maxlength="120"
          required
          :placeholder="t('admin.organizations.namePlaceholder')"
        />
      </div>

      <div>
        <label class="input-label">{{ t('admin.organizations.seats') }}</label>
        <input
          v-model.number="form.maxMembers"
          class="input"
          type="number"
          step="1"
          :min="organization.member_count || 1"
          required
        />
        <p class="input-hint">
          {{ t('admin.organizations.seatsHint', { count: organization.member_count }) }}
        </p>
      </div>
    </form>

    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button type="submit" form="organization-edit-form" class="btn btn-primary" :disabled="submitting">
          {{ submitting ? t('admin.organizations.updating') : t('common.update') }}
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

const props = defineProps<{ show: boolean; organization: AdminOrganization | null }>()
const emit = defineEmits<{ close: []; success: [] }>()
const { t } = useI18n()
const appStore = useAppStore()
const submitting = ref(false)
const form = reactive({ name: '', maxMembers: 1 })

watch(
  () => props.organization,
  (organization) => {
    if (!organization) return
    form.name = organization.name
    form.maxMembers = organization.max_members
  },
  { immediate: true },
)

const submit = async () => {
  if (!props.organization) return
  const name = form.name.trim()
  if (!name) {
    appStore.showError(t('admin.organizations.nameRequired'))
    return
  }
  if (!Number.isInteger(form.maxMembers) || form.maxMembers < props.organization.member_count) {
    appStore.showError(t('admin.organizations.seatsTooSmall', { count: props.organization.member_count }))
    return
  }

  submitting.value = true
  try {
    await organizationsAPI.update(props.organization.id, {
      name,
      max_members: form.maxMembers,
    })
    appStore.showSuccess(t('admin.organizations.updateSuccess'))
    emit('success')
    emit('close')
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.organizations.updateFailed'))
  } finally {
    submitting.value = false
  }
}
</script>
