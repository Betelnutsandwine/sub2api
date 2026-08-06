<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import UserShell from '@/components/UserShell.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import AppIcon from '@/components/AppIcon.vue'
import StateBlock from '@/components/StateBlock.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import OrganizationPagination from '@/components/OrganizationPagination.vue'
import { organizationsApi } from '@/api'
import { useOrganizationStore } from '@/stores/organizations'
import { useNotificationStore } from '@/stores/notifications'
import type { Organization, OrganizationInvitation } from '@/types'
import { dateTime, errorMessage } from '@/utils/format'
import { roleLabel } from '@/utils/organization'

const route = useRoute()
const router = useRouter()
const store = useOrganizationStore()
const notification = useNotificationStore()
const items = ref<Organization[]>([])
const pendingInvitations = ref<OrganizationInvitation[]>([])
const loading = ref(false)
const creating = ref(false)
const dialogOpen = ref(false)
const name = ref('')
const error = ref('')
const total = ref(0)
const pages = ref(1)
const filters = reactive({ search: '', status: '', role: '', page: 1, pageSize: 20 })
const invitationBusyId = ref<number | null>(null)

function readQuery() {
  filters.search = String(route.query.search || '')
  filters.status = String(route.query.status || '')
  filters.role = String(route.query.role || '')
  filters.page = Math.max(1, Number(route.query.page) || 1)
  filters.pageSize = [10, 20, 50].includes(Number(route.query.page_size)) ? Number(route.query.page_size) : 20
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const result = await organizationsApi.list({
      page: filters.page,
      page_size: filters.pageSize,
      search: filters.search || undefined,
      status: filters.status || undefined,
      role: filters.role || undefined,
      sort_by: 'name',
      sort_order: 'asc'
    })
    items.value = result.items
    total.value = result.total
    pages.value = result.pages
    try {
      const invitations = await organizationsApi.myInvitations({ page: 1, page_size: 50 })
      pendingInvitations.value = invitations.items
    } catch (invitationError) {
      const reason = (invitationError as { reason?: string }).reason
      if (reason !== 'VERIFIED_EMAIL_REQUIRED') throw invitationError
      pendingInvitations.value = []
    }
    await store.load()
    await store.refreshPendingInvitationCount()
  } catch (e) { error.value = errorMessage(e) } finally { loading.value = false }
}

async function respondToInvitation(invitation: OrganizationInvitation, action: 'accept' | 'decline') {
  if (invitationBusyId.value) return
  invitationBusyId.value = invitation.id
  try {
    const result = await organizationsApi.respondToInvitation(invitation.id, action)
    pendingInvitations.value = pendingInvitations.value.filter((item) => item.id !== invitation.id)
    await store.refreshPendingInvitationCount()
    if (action === 'decline') {
      notification.success('已拒绝企业邀请')
      return
    }
    await store.load(true)
    const organizationId = result.organization?.id || invitation.organization_id
    store.setActive(organizationId)
    notification.success('已加入企业')
    await router.push(`/organizations/${organizationId}/dashboard`)
  } catch (e) {
    notification.error(errorMessage(e))
    await store.refreshPendingInvitationCount().catch(() => undefined)
  } finally {
    invitationBusyId.value = null
  }
}

function apply(resetPage = true) {
  router.push({ query: {
    ...(filters.search ? { search: filters.search } : {}),
    ...(filters.status ? { status: filters.status } : {}),
    ...(filters.role ? { role: filters.role } : {}),
    page: resetPage ? 1 : filters.page,
    page_size: filters.pageSize
  } })
}

function resetFilters() {
  filters.search = ''
  filters.status = ''
  filters.role = ''
  filters.pageSize = 20
  apply()
}

async function createOrganization() {
  if (!name.value.trim()) return
  creating.value = true
  error.value = ''
  try {
    const organization = await organizationsApi.create(name.value.trim())
    name.value = ''
    dialogOpen.value = false
    await store.load(true)
    store.setActive(organization.id)
    notification.success('企业已创建')
    await router.push(`/organizations/${organization.id}/dashboard`)
  } catch (e) { notification.error(errorMessage(e)) } finally { creating.value = false }
}

watch(() => route.fullPath, () => { readQuery(); load() }, { immediate: true })
</script>

<template>
  <UserShell top-title="企业空间">
    <div class="organizationPage">
      <div v-if="error" class="organizationError">{{ error }}</div>
      <section v-if="pendingInvitations.length" class="organizationPanel organizationInvitationPanel">
        <header class="organizationPanelHead">
          <div><h2>待处理邀请</h2><p>确认是否加入以下企业空间。</p></div>
          <span class="organizationInvitationCount">{{ pendingInvitations.length }} 个待处理</span>
        </header>
        <div class="organizationInvitationList">
          <article v-for="invitation in pendingInvitations" :key="invitation.id" class="organizationInvitationCard">
            <div class="organizationInvitationIcon"><AppIcon name="building" :size="22" /></div>
            <div class="organizationInvitationContent">
              <strong>{{ invitation.organization_name || `企业 #${invitation.organization_id}` }}</strong>
              <p>{{ invitation.inviter_name || '企业管理员' }} 邀请你以“{{ roleLabel(invitation.role) }}”身份加入</p>
              <small>有效期至 {{ dateTime(invitation.expires_at) }}</small>
            </div>
            <div class="organizationInvitationActions">
              <button class="secondary organizationDeclineButton" :disabled="invitationBusyId !== null" @click="respondToInvitation(invitation, 'decline')">
                {{ invitationBusyId === invitation.id ? '处理中…' : '拒绝' }}
              </button>
              <button class="primary" :disabled="invitationBusyId !== null" @click="respondToInvitation(invitation, 'accept')">
                {{ invitationBusyId === invitation.id ? '处理中…' : '同意加入' }}
              </button>
            </div>
          </article>
        </div>
      </section>
      <section class="organizationPanel">
        <header class="organizationPanelHead">
          <div><h2>我的企业</h2><p>管理已加入的企业空间、成员和共享资源。</p></div>
          <button class="primary" @click="dialogOpen = true"><AppIcon name="plus" :size="18" />创建企业</button>
        </header>
        <div class="organizationToolbar">
          <label class="searchField">
            <AppIcon name="search" :size="18" />
            <input v-model="filters.search" placeholder="搜索企业名称" @keyup.enter="apply()">
          </label>
          <select v-model="filters.role" @change="apply()">
            <option value="">全部角色</option><option value="owner">所有者</option><option value="admin">管理员</option><option value="member">成员</option>
          </select>
          <select v-model="filters.status" @change="apply()">
            <option value="">全部状态</option><option value="active">启用</option><option value="suspended">已暂停</option>
          </select>
          <button class="secondary" @click="resetFilters">重置</button>
          <button class="primary" @click="apply()">查询</button>
        </div>
        <StateBlock v-if="loading" type="loading" title="正在加载企业空间" />
        <StateBlock v-else-if="!items.length" title="暂无匹配的企业" message="调整查询条件，或通过右上角创建一个新的企业空间。" />
        <template v-else>
          <div class="tableWrap">
            <table class="table organizationTable">
              <thead><tr><th>企业名称</th><th>我的角色</th><th>成员</th><th>状态</th><th>创建时间</th><th>操作</th></tr></thead>
              <tbody><tr v-for="organization in items" :key="organization.id">
                <td><div class="primaryCell"><strong>{{ organization.name }}</strong><small>#{{ organization.id }}</small></div></td>
                <td>{{ roleLabel(organization.role) }}</td>
                <td>{{ organization.member_count }} / {{ organization.max_members }}</td>
                <td><StatusBadge :value="organization.status" /></td>
                <td>{{ dateTime(organization.created_at) }}</td>
                <td><div class="organizationRowActions"><RouterLink :to="`/organizations/${organization.id}/dashboard`" title="进入企业"><AppIcon name="chevronRight" :size="18" /></RouterLink></div></td>
              </tr></tbody>
            </table>
          </div>
          <OrganizationPagination :page="filters.page" :page-size="filters.pageSize" :total="total" :pages="pages" @page="value => { filters.page = value; apply(false) }" @page-size="value => { filters.pageSize = value; apply() }" />
        </template>
      </section>
    </div>
    <BaseDialog :open="dialogOpen" title="创建企业" description="创建独立的企业空间并集中管理成员与共享资源。" size="md" :busy="creating" @close="dialogOpen = false">
      <form class="organizationDialogForm" @submit.prevent="createOrganization">
        <label>企业名称<input v-model="name" class="input" maxlength="120" placeholder="请输入企业名称" required></label>
        <p class="hint">创建企业要求账户已有经过验证的邮箱，默认席位上限为 20。</p>
        <div class="organizationDialogActions"><button type="button" class="secondary" :disabled="creating" @click="dialogOpen = false">取消</button><button class="primary" :disabled="creating">{{ creating ? '创建中…' : '创建企业' }}</button></div>
      </form>
    </BaseDialog>
  </UserShell>
</template>
