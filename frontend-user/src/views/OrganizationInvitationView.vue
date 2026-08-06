<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import UserShell from '@/components/UserShell.vue'
import StateBlock from '@/components/StateBlock.vue'
import AppIcon from '@/components/AppIcon.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import { organizationsApi } from '@/api'
import { useOrganizationStore } from '@/stores/organizations'
import { useNotificationStore } from '@/stores/notifications'
import type { OrganizationInvitation } from '@/types'
import { dateTime, errorMessage } from '@/utils/format'
import { invitationStatusLabel, roleLabel } from '@/utils/organization'

const route = useRoute()
const router = useRouter()
const store = useOrganizationStore()
const notification = useNotificationStore()
const loading = ref(true)
const busy = ref(false)
const error = ref('')
const invitation = ref<OrganizationInvitation | null>(null)

const processedMessage = computed(() => {
  switch (invitation.value?.status) {
    case 'accepted': return '你已接受该邀请。'
    case 'declined': return '你已拒绝该邀请。'
    case 'revoked': return '该邀请已被邀请方撤销。'
    case 'expired': return '该邀请已过期，请联系企业管理员重新邀请。'
    default: return ''
  }
})

onMounted(async () => {
  try {
    invitation.value = await organizationsApi.invitationByToken(String(route.params.token || ''))
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    loading.value = false
  }
})

async function respond(action: 'accept' | 'decline') {
  if (!invitation.value || busy.value) return
  busy.value = true
  try {
    const result = await organizationsApi.respondToInvitation(invitation.value.id, action)
    invitation.value = result.invitation
    await store.refreshPendingInvitationCount().catch(() => undefined)
    if (action === 'decline') {
      notification.success('已拒绝企业邀请')
      return
    }
    await store.load(true)
    const organizationId = result.organization?.id || result.invitation.organization_id
    store.setActive(organizationId)
    notification.success('已加入企业')
    await router.replace(`/organizations/${organizationId}/dashboard`)
  } catch (e) {
    notification.error(errorMessage(e))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <UserShell top-title="加入企业">
    <StateBlock v-if="loading" type="loading" title="正在读取企业邀请" />
    <StateBlock v-else-if="error" title="无法读取邀请" :description="error" />
    <div v-else-if="invitation" class="organizationInvitationPage">
      <section class="organizationPanel organizationInvitationDetail">
        <div class="organizationInvitationHero">
          <span class="organizationInvitationHeroIcon"><AppIcon name="building" :size="30" /></span>
          <span class="eyebrow">ENTERPRISE INVITATION</span>
          <h2>{{ invitation.organization_name || `企业 #${invitation.organization_id}` }}</h2>
          <p>{{ invitation.inviter_name || '企业管理员' }} 邀请你加入企业空间</p>
        </div>
        <dl class="organizationInvitationMeta">
          <div><dt>受邀邮箱</dt><dd>{{ invitation.email }}</dd></div>
          <div><dt>企业角色</dt><dd>{{ roleLabel(invitation.role) }}</dd></div>
          <div><dt>邀请状态</dt><dd><StatusBadge :value="invitation.status" :text="invitationStatusLabel(invitation.status)" /></dd></div>
          <div><dt>有效期至</dt><dd>{{ dateTime(invitation.expires_at) }}</dd></div>
        </dl>
        <div v-if="invitation.status === 'pending'" class="organizationInvitationDecision">
          <p>同意后，你将获得该企业空间内与“{{ roleLabel(invitation.role) }}”角色相应的权限。</p>
          <div>
            <button class="secondary organizationDeclineButton" :disabled="busy" @click="respond('decline')">{{ busy ? '处理中…' : '拒绝邀请' }}</button>
            <button class="primary" :disabled="busy" @click="respond('accept')">{{ busy ? '处理中…' : '同意加入' }}</button>
          </div>
        </div>
        <div v-else class="organizationInvitationProcessed">
          <span class="confirmDialogIcon"><AppIcon :name="invitation.status === 'accepted' ? 'check' : 'alert'" :size="24" /></span>
          <strong>{{ processedMessage }}</strong>
          <RouterLink class="primary" to="/organizations">返回企业空间</RouterLink>
        </div>
      </section>
    </div>
  </UserShell>
</template>
