<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import OrganizationRemoteSelect from './OrganizationRemoteSelect.vue'
import { organizationsApi } from '@/api'
import { useNotificationStore } from '@/stores/notifications'
import { useOrganizationStore } from '@/stores/organizations'
import type { Organization } from '@/types'
import { errorMessage } from '@/utils/format'

const props = defineProps<{ organization: Organization }>()
const router = useRouter()
const store = useOrganizationStore()
const notification = useNotificationStore()
const saving = ref(false)
const error = ref('')
const transferUserId = ref(0)
const confirmAction = ref<'transfer' | 'leave' | null>(null)
const form = reactive({
  name: props.organization.name,
  budget: props.organization.default_monthly_budget_usd || 0,
  rpm: props.organization.default_rpm_limit || 0
})

const confirmTitle = computed(() => confirmAction.value === 'transfer' ? '转移企业所有权' : '退出企业')
const confirmMessage = computed(() => confirmAction.value === 'transfer'
  ? '确认转移企业所有权？完成后你将成为管理员，新所有者将拥有企业的全部管理权限。'
  : '确认退出企业？你的企业密钥会立即停用，并且你将无法继续访问企业资源。')

const loadMembers = (params: { page: number; page_size: number; search?: string }) => organizationsApi.memberOptions(props.organization.id, params)

async function save() {
  saving.value = true
  try {
    await organizationsApi.update(props.organization.id, {
      name: form.name,
      default_monthly_budget_usd: form.budget,
      default_rpm_limit: form.rpm
    })
    await store.load(true)
    notification.success('企业设置已保存')
  } catch (e) { notification.error(errorMessage(e)) } finally { saving.value = false }
}

function transfer() {
  if (transferUserId.value) confirmAction.value = 'transfer'
}

function leave() { confirmAction.value = 'leave' }

async function executeDangerAction() {
  if (!confirmAction.value) return
  const action = confirmAction.value
  saving.value = true
  try {
    if (action === 'transfer') {
      await organizationsApi.transferOwnership(props.organization.id, transferUserId.value)
      await store.load(true)
      notification.success('所有权已转移')
      confirmAction.value = null
      await router.push(`/organizations/${props.organization.id}/dashboard`)
    } else {
      await organizationsApi.leave(props.organization.id)
      await store.load(true)
      store.setActive(null)
      notification.success('已退出企业')
      confirmAction.value = null
      await router.push('/organizations')
    }
  } catch (e) { notification.error(errorMessage(e)) } finally { saving.value = false }
}

</script>

<template>
  <div v-if="error" class="organizationError">{{ error }}</div>
  <section v-if="organization.role === 'owner'" class="organizationPanel">
    <header class="organizationPanelHead"><div><h2>基础设置</h2><p>设置企业名称和成员默认限制。</p></div></header>
    <form class="organizationDialogForm" style="padding:20px;max-width:640px" @submit.prevent="save">
      <label>企业名称<input v-model="form.name" class="input" maxlength="120" required></label>
      <label>成员默认月预算（0 为不限）<input v-model.number="form.budget" class="input" type="number" min="0" step="0.01"></label>
      <label>成员默认 RPM（0 为不限）<input v-model.number="form.rpm" class="input" type="number" min="0"></label>
      <div class="organizationDialogActions"><button class="primary" :disabled="saving">保存设置</button></div>
    </form>
  </section>
  <section class="organizationPanel organizationDangerZone">
    <header class="organizationPanelHead"><div><h2>危险区域</h2><p>以下操作会改变企业归属或立即停用相关密钥。</p></div></header>
    <div v-if="organization.role === 'owner'" class="organizationToolbar">
      <OrganizationRemoteSelect v-model="transferUserId" :loader="loadMembers" all-label="选择接任成员" placeholder="搜索接任成员" />
      <button class="primary" :disabled="!transferUserId || saving" @click="transfer">转移所有权</button>
    </div>
    <div v-else class="organizationToolbar"><span class="hint">退出后，你的企业密钥会立即停用且无法继续访问企业资源。</span><button class="primary" :disabled="saving" @click="leave">退出企业</button></div>
  </section>
  <ConfirmDialog :open="!!confirmAction" :title="confirmTitle" :message="confirmMessage" :confirm-text="confirmAction === 'transfer' ? '确认转移' : '退出企业'" tone="danger" :busy="saving" @confirm="executeDangerAction" @cancel="confirmAction = null" />
</template>
