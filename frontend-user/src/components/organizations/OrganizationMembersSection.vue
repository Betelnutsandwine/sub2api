<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppIcon from '@/components/AppIcon.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import OrganizationPagination from '@/components/OrganizationPagination.vue'
import OrganizationLimitProgress from './OrganizationLimitProgress.vue'
import StateBlock from '@/components/StateBlock.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import { organizationsApi } from '@/api'
import { useNotificationStore } from '@/stores/notifications'
import type { Organization, OrganizationInvitation, OrganizationMember, PaginatedResponse } from '@/types'
import { dateTime, errorMessage, money } from '@/utils/format'
import { invitationStatusLabel, roleLabel } from '@/utils/organization'

const props = defineProps<{ organization: Organization }>()
const notification = useNotificationStore()
const route = useRoute(), router = useRouter()
const loading = ref(false), saving = ref(false), actionBusy = ref(false), error = ref('')
const memberResult = ref<PaginatedResponse<OrganizationMember>>({ items: [], total: 0, page: 1, page_size: 20, pages: 1 })
const invitationResult = ref<PaginatedResponse<OrganizationInvitation>>({ items: [], total: 0, page: 1, page_size: 20, pages: 1 })
const memberFilters = reactive({ search: '', role: '', page: 1, pageSize: 20 })
const invitationFilters = reactive({ search: '', role: '', status: '', page: 1, pageSize: 20 })
const inviteOpen = ref(false), editOpen = ref(false), latestInviteLink = ref('')
const memberDeleteTarget = ref<OrganizationMember | null>(null)
const inviteRevokeTarget = ref<OrganizationInvitation | null>(null)
const inviteDraft = reactive({ email: '', role: 'member' as 'member' | 'admin' })
const memberDraft = reactive<{ userId: number; name: string; role: 'owner'|'admin'|'member'; budget: number|null|''; rpm: number|null|'' }>({ userId: 0, name: '', role: 'member', budget: null, rpm: null })

function queryNumber(name: string, fallback: number) { const value = Number(route.query[name]); return Number.isFinite(value) && value > 0 ? value : fallback }
function readQuery() {
  memberFilters.search = String(route.query.member_search || ''); memberFilters.role = String(route.query.member_role || '')
  memberFilters.page = queryNumber('member_page', 1); memberFilters.pageSize = [10,20,50].includes(queryNumber('member_page_size',20)) ? queryNumber('member_page_size',20) : 20
  invitationFilters.search = String(route.query.invite_search || ''); invitationFilters.role = String(route.query.invite_role || ''); invitationFilters.status = String(route.query.invite_status || '')
  invitationFilters.page = queryNumber('invite_page',1); invitationFilters.pageSize = [10,20,50].includes(queryNumber('invite_page_size',20)) ? queryNumber('invite_page_size',20) : 20
}
async function load() {
  readQuery(); loading.value = true; error.value = ''
  try {
    const [members, invitations] = await Promise.all([
      organizationsApi.members(props.organization.id, { page: memberFilters.page, page_size: memberFilters.pageSize, search: memberFilters.search || undefined, role: memberFilters.role || undefined, sort_by: 'joined_at', sort_order: 'desc' }),
      organizationsApi.invitations(props.organization.id, { page: invitationFilters.page, page_size: invitationFilters.pageSize, search: invitationFilters.search || undefined, role: invitationFilters.role || undefined, status: invitationFilters.status || undefined, sort_by: 'created_at', sort_order: 'desc' })
    ])
    memberResult.value = members; invitationResult.value = invitations
  } catch (e) { error.value = errorMessage(e) } finally { loading.value = false }
}
function updateQuery(values: Record<string, string|number|undefined>) {
  const next = { ...route.query, ...values }
  Object.keys(next).forEach((key) => { if (next[key] === '' || next[key] === undefined) delete next[key] })
  router.push({ query: next })
}
function applyMembers(reset = true) { updateQuery({ member_search: memberFilters.search, member_role: memberFilters.role, member_page: reset ? 1 : memberFilters.page, member_page_size: memberFilters.pageSize }) }
function applyInvites(reset = true) { updateQuery({ invite_search: invitationFilters.search, invite_role: invitationFilters.role, invite_status: invitationFilters.status, invite_page: reset ? 1 : invitationFilters.page, invite_page_size: invitationFilters.pageSize }) }
function openEdit(member: OrganizationMember) {
  memberDraft.userId = member.user_id; memberDraft.name = member.username || member.email; memberDraft.role = member.role
  memberDraft.budget = member.monthly_budget_usd; memberDraft.rpm = member.rpm_limit; editOpen.value = true
}
async function saveMember() {
  saving.value = true; error.value = ''
  try {
    const clearBudget = memberDraft.budget === null || memberDraft.budget === ''
    const clearRPM = memberDraft.rpm === null || memberDraft.rpm === ''
    await organizationsApi.updateMember(props.organization.id, memberDraft.userId, {
      role: memberDraft.role,
      ...(clearBudget ? { clear_budget: true } : { monthly_budget_usd: memberDraft.budget }),
      ...(clearRPM ? { clear_rpm_limit: true } : { rpm_limit: memberDraft.rpm })
    })
    notification.success('成员配置已保存'); editOpen.value = false; await load()
  } catch (e) { notification.error(errorMessage(e)) } finally { saving.value = false }
}
function removeMember(member: OrganizationMember) { memberDeleteTarget.value = member }
async function confirmRemoveMember() {
  if (!memberDeleteTarget.value) return
  const member = memberDeleteTarget.value; actionBusy.value = true
  try { await organizationsApi.removeMember(props.organization.id, member.user_id); memberDeleteTarget.value = null; notification.success('成员已移除'); await load() } catch (e) { notification.error(errorMessage(e)) } finally { actionBusy.value = false }
}
function openInvite() {
  latestInviteLink.value = ''; inviteDraft.email = ''; inviteDraft.role = 'member'; inviteOpen.value = true
}
async function sendInvite() {
  saving.value = true; error.value = ''
  try {
    const invitation = await organizationsApi.invite(props.organization.id, inviteDraft.email, inviteDraft.role)
    latestInviteLink.value = `${location.origin}/organizations/invitations/${invitation.token}`
    inviteDraft.email = ''; await load()
  } catch (e) { notification.error(errorMessage(e)) } finally { saving.value = false }
}
async function copyInvite() { if (latestInviteLink.value) { try { await navigator.clipboard.writeText(latestInviteLink.value); notification.success('邀请链接已复制') } catch { notification.error('复制失败，请手动复制邀请链接') } } }
function revokeInvite(invitation: OrganizationInvitation) { inviteRevokeTarget.value = invitation }
async function confirmRevokeInvite() {
  if (!inviteRevokeTarget.value) return
  const invitation = inviteRevokeTarget.value; actionBusy.value = true
  try { await organizationsApi.revokeInvitation(props.organization.id, invitation.id); inviteRevokeTarget.value = null; notification.success('邀请已撤销'); await load() } catch (e) { notification.error(errorMessage(e)) } finally { actionBusy.value = false }
}
watch(() => route.fullPath, load, { immediate: true })
</script>

<template>
  <div v-if="error" class="organizationError">{{ error }}</div>
  <StateBlock v-if="loading" type="loading" title="正在加载成员数据" />
  <template v-else>
    <section class="organizationPanel">
      <header class="organizationPanelHead"><div><h2>成员列表</h2><p>配置角色、月度预算和 RPM 限制。</p></div></header>
      <div class="organizationToolbar">
        <label class="searchField"><AppIcon name="search" :size="18" /><input v-model="memberFilters.search" placeholder="搜索姓名或邮箱" @keyup.enter="applyMembers()"></label>
        <select v-model="memberFilters.role" @change="applyMembers()"><option value="">全部角色</option><option value="owner">所有者</option><option value="admin">管理员</option><option value="member">成员</option></select>
        <button class="secondary" @click="memberFilters.search=''; memberFilters.role=''; applyMembers()">重置</button><button class="primary" @click="applyMembers()">查询</button>
      </div>
      <StateBlock v-if="!memberResult.items.length" title="暂无匹配成员" />
      <template v-else><div class="tableWrap desktopOrganizationList"><table class="table organizationTable"><thead><tr><th>成员</th><th>角色</th><th>生效预算 / 进度</th><th>生效 RPM</th><th>加入时间</th><th>操作</th></tr></thead><tbody>
        <tr v-for="member in memberResult.items" :key="member.id"><td><div class="primaryCell"><strong>{{ member.username || member.email }}</strong><small>{{ member.email }}</small></div></td><td>{{ roleLabel(member.role) }}</td><td><OrganizationLimitProgress :progress="member.monthly_budget_progress" compact /></td><td><div class="primaryCell"><strong>{{ member.effective_rpm_limit==null?'不限额':member.effective_rpm_limit }}</strong><small>{{ member.rpm_limit_source==='organization'?'继承企业设置':'成员设置' }}</small></div></td><td>{{ dateTime(member.joined_at) }}</td><td><div class="organizationRowActions"><button v-if="member.role !== 'owner'" title="编辑" @click="openEdit(member)"><AppIcon name="edit" :size="16" /></button><button v-if="member.role !== 'owner'" class="danger" title="移除" @click="removeMember(member)"><AppIcon name="trash" :size="16" /></button></div></td></tr>
      </tbody></table></div><div class="mobileOrganizationCards"><article v-for="member in memberResult.items" :key="member.id"><header><div><strong>{{ member.username||member.email }}</strong><small>{{ member.email }}</small></div><span>{{ roleLabel(member.role) }}</span></header><OrganizationLimitProgress :progress="member.monthly_budget_progress"/><div class="cardMeta"><span>生效 RPM：{{ member.effective_rpm_limit==null?'不限额':member.effective_rpm_limit }}</span><span>{{ member.rpm_limit_source==='organization'?'继承企业设置':'成员设置' }}</span></div><footer v-if="member.role!=='owner'"><button class="secondary" @click="openEdit(member)"><AppIcon name="edit" :size="16"/>编辑</button><button class="secondary danger" @click="removeMember(member)"><AppIcon name="trash" :size="16"/>移除</button></footer></article></div><OrganizationPagination :page="memberResult.page" :page-size="memberResult.page_size" :total="memberResult.total" :pages="memberResult.pages" @page="value=>{memberFilters.page=value;applyMembers(false)}" @page-size="value=>{memberFilters.pageSize=value;applyMembers()}" /></template>
    </section>
    <section class="organizationPanel">
      <header class="organizationPanelHead"><div><h2>邀请记录</h2><p>查看和管理企业成员邀请。</p></div><button class="primary" @click="openInvite"><AppIcon name="plus" :size="18" />邀请成员</button></header>
      <div class="organizationToolbar"><label class="searchField"><AppIcon name="search" :size="18" /><input v-model="invitationFilters.search" placeholder="搜索邀请邮箱" @keyup.enter="applyInvites()"></label><select v-model="invitationFilters.role" @change="applyInvites()"><option value="">全部角色</option><option value="admin">管理员</option><option value="member">成员</option></select><select v-model="invitationFilters.status" @change="applyInvites()"><option value="">全部状态</option><option value="pending">待接受</option><option value="accepted">已接受</option><option value="declined">已拒绝</option><option value="revoked">已撤销</option><option value="expired">已过期</option></select><button class="primary" @click="applyInvites()">查询</button></div>
      <StateBlock v-if="!invitationResult.items.length" title="暂无邀请记录" />
      <template v-else><div class="tableWrap desktopOrganizationList"><table class="table organizationTable"><thead><tr><th>邮箱</th><th>角色</th><th>状态</th><th>到期时间</th><th>操作</th></tr></thead><tbody><tr v-for="invitation in invitationResult.items" :key="invitation.id"><td>{{ invitation.email }}</td><td>{{ roleLabel(invitation.role) }}</td><td><StatusBadge :value="invitation.status" :text="invitationStatusLabel(invitation.status)" /></td><td>{{ dateTime(invitation.expires_at) }}</td><td><div class="organizationRowActions"><button v-if="invitation.status==='pending'" class="danger" title="撤销" @click="revokeInvite(invitation)"><AppIcon name="close" :size="16" /></button></div></td></tr></tbody></table></div><div class="mobileOrganizationCards"><article v-for="invitation in invitationResult.items" :key="invitation.id"><header><div><strong>{{ invitation.email }}</strong><small>{{ dateTime(invitation.expires_at) }} 到期</small></div><StatusBadge :value="invitation.status" :text="invitationStatusLabel(invitation.status)"/></header><div class="cardMeta"><span>{{ roleLabel(invitation.role) }}</span></div><footer v-if="invitation.status==='pending'"><button class="secondary danger" @click="revokeInvite(invitation)"><AppIcon name="close" :size="16"/>撤销邀请</button></footer></article></div><OrganizationPagination :page="invitationResult.page" :page-size="invitationResult.page_size" :total="invitationResult.total" :pages="invitationResult.pages" @page="value=>{invitationFilters.page=value;applyInvites(false)}" @page-size="value=>{invitationFilters.pageSize=value;applyInvites()}" /></template>
    </section>
  </template>
  <BaseDialog :open="inviteOpen" title="邀请成员" size="md" :busy="saving" @close="inviteOpen=false">
    <div v-if="latestInviteLink" class="organizationSecretResult"><span class="confirmDialogIcon"><AppIcon name="check" :size="24" /></span><strong>邀请已创建</strong><p class="hint">请复制邀请链接并通过安全渠道发送给成员。</p><div class="organizationSecret"><code>{{ latestInviteLink }}</code><button type="button" class="secondary" @click="copyInvite"><AppIcon name="copy" :size="16" />复制链接</button></div></div>
    <form v-else class="organizationDialogForm" @submit.prevent="sendInvite"><label>成员邮箱<input v-model="inviteDraft.email" class="input" type="email" required></label><label>企业角色<select v-model="inviteDraft.role"><option value="member">成员</option><option v-if="organization.role==='owner'" value="admin">管理员</option></select></label><div class="organizationDialogActions"><button type="button" class="secondary" :disabled="saving" @click="inviteOpen=false">取消</button><button class="primary" :disabled="saving">发送邀请</button></div></form>
    <template v-if="latestInviteLink" #footer><button type="button" class="primary" @click="inviteOpen=false">完成</button></template>
  </BaseDialog>
  <BaseDialog :open="editOpen" title="编辑成员" size="md" :busy="saving" @close="editOpen=false"><form class="organizationDialogForm" @submit.prevent="saveMember"><p class="hint">{{ memberDraft.name }}</p><label>角色<select v-model="memberDraft.role" :disabled="organization.role!=='owner'"><option value="admin">管理员</option><option value="member">成员</option></select></label><label>本月预算（留空继承）<input v-model.number="memberDraft.budget" class="input" type="number" min="0" step="0.01"></label><label>RPM（留空继承）<input v-model.number="memberDraft.rpm" class="input" type="number" min="0"></label><div class="organizationDialogActions"><button type="button" class="secondary" :disabled="saving" @click="editOpen=false">取消</button><button class="primary" :disabled="saving">保存配置</button></div></form></BaseDialog>
  <ConfirmDialog :open="!!memberDeleteTarget" title="移除企业成员" :message="memberDeleteTarget ? `确认移除 ${memberDeleteTarget.email}？该成员的企业密钥会立即停用。` : ''" confirm-text="移除成员" tone="danger" :busy="actionBusy" @confirm="confirmRemoveMember" @cancel="memberDeleteTarget=null" />
  <ConfirmDialog :open="!!inviteRevokeTarget" title="撤销企业邀请" :message="inviteRevokeTarget ? `确认撤销发送给 ${inviteRevokeTarget.email} 的邀请？链接将立即失效。` : ''" confirm-text="撤销邀请" tone="danger" :busy="actionBusy" @confirm="confirmRevokeInvite" @cancel="inviteRevokeTarget=null" />
</template>

<style scoped>
.mobileOrganizationCards{display:none}@media(max-width:640px){.desktopOrganizationList{display:none}.mobileOrganizationCards{padding:10px;display:grid;gap:9px}.mobileOrganizationCards article{min-height:148px;padding:14px;display:grid;gap:12px;border:1px solid var(--line);border-radius:10px;background:var(--panel)}.mobileOrganizationCards header{display:flex;align-items:flex-start;justify-content:space-between;gap:10px}.mobileOrganizationCards header>div{min-width:0;display:grid;gap:3px}.mobileOrganizationCards header strong,.mobileOrganizationCards header small{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.mobileOrganizationCards small,.cardMeta{color:#7186a6}.cardMeta{display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:12px}.mobileOrganizationCards footer{display:flex;gap:8px}.mobileOrganizationCards footer button{min-height:44px;flex:1}.mobileOrganizationCards footer .danger{color:#c03945}}
</style>
