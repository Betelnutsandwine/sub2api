<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppIcon from '@/components/AppIcon.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import OrganizationPagination from '@/components/OrganizationPagination.vue'
import OrganizationLimitProgress from './OrganizationLimitProgress.vue'
import OrganizationRemoteSelect from './OrganizationRemoteSelect.vue'
import StateBlock from '@/components/StateBlock.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import { authApi, organizationsApi } from '@/api'
import { DEFAULT_SITE_NAME } from '@/constants/branding'
import { useAuthStore } from '@/stores/auth'
import { useNotificationStore } from '@/stores/notifications'
import type {
  CreateOrganizationAPIKeyPayload,
  Organization,
  OrganizationAPIKey,
  OrganizationGroup,
  PaginatedResponse,
  PublicSettings,
  UpdateOrganizationAPIKeyPayload
} from '@/types'
import { dateTime, errorMessage, money } from '@/utils/format'
import { buildCcSwitchImportDeeplink, resolveCcSwitchUsageUrl, type CcSwitchClientType } from '@/utils/ccswitchImport'

const props = defineProps<{ organization: Organization }>()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const notification = useNotificationStore()
const canManageAll = computed(() => props.organization.role !== 'member')
const result = ref<PaginatedResponse<OrganizationAPIKey>>({ items: [], total: 0, page: 1, page_size: 20, pages: 1 })
const groups = ref<OrganizationGroup[]>([])
const loading = ref(false)
const saving = ref(false)
const busyKeyId = ref(0)
const error = ref('')
const createOpen = ref(false)
const editOpen = ref(false)
const transferOpen = ref(false)
const createdKey = ref('')
const deleteTarget = ref<OrganizationAPIKey | null>(null)
const pendingCcsKey = ref<OrganizationAPIKey | null>(null)
const publicSettings = ref<PublicSettings | null>(null)
const endpointCopied = ref(false)
const resetQuotaConfirmOpen = ref(false)
const filters = reactive({ search: '', status: '', groupId: 0, ownerId: 0, page: 1, pageSize: 20 })
const createDraft = reactive({ name: '', ownerId: 0, groupId: 0, quota: 0 })
const editDraft = reactive({ keyId: 0, name: '', groupId: 0, quota: 0, quotaUsed: 0 })
const transferDraft = reactive({ keyId: 0, keyName: '', currentOwnerId: 0, targetUserId: 0 })
const clientApiBaseUrl = computed(() =>
  (publicSettings.value?.api_base_url?.trim() || window.location.origin).replace(/\/+$/, '')
)

function readQuery() {
  filters.search = String(route.query.search || '')
  filters.status = String(route.query.status || '')
  filters.groupId = Number(route.query.group_id) || 0
  filters.ownerId = Number(route.query.owner_id) || 0
  filters.page = Math.max(1, Number(route.query.page) || 1)
  filters.pageSize = [10, 20, 50].includes(Number(route.query.page_size)) ? Number(route.query.page_size) : 20
}

async function load() {
  readQuery()
  loading.value = true
  error.value = ''
  try {
    const tasks: Promise<unknown>[] = [
      organizationsApi.keys(props.organization.id, {
        page: filters.page,
        page_size: filters.pageSize,
        search: filters.search || undefined,
        status: filters.status || undefined,
        group_id: filters.groupId || undefined,
        owner_id: filters.ownerId || undefined,
        sort_by: 'created_at',
        sort_order: 'desc'
      }),
      organizationsApi.groups(props.organization.id)
    ]
    const values = await Promise.all(tasks)
    result.value = values[0] as PaginatedResponse<OrganizationAPIKey>
    groups.value = values[1] as OrganizationGroup[]
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

function apply(reset = true) {
  router.push({
    query: {
      ...(filters.search ? { search: filters.search } : {}),
      ...(filters.status ? { status: filters.status } : {}),
      ...(filters.groupId ? { group_id: filters.groupId } : {}),
      ...(filters.ownerId ? { owner_id: filters.ownerId } : {}),
      page: reset ? 1 : filters.page,
      page_size: filters.pageSize
    }
  })
}

function reset() {
  filters.search = ''
  filters.status = ''
  filters.groupId = 0
  filters.ownerId = 0
  filters.pageSize = 20
  apply()
}

function openCreate() {
  createDraft.name = ''
  createDraft.ownerId = auth.user?.id || 0
  createDraft.groupId = 0
  createDraft.quota = 0
  createdKey.value = ''
  createOpen.value = true
}

function closeCreate() {
  if (saving.value) return
  createOpen.value = false
  createdKey.value = ''
}

async function createKey() {
  if (!createDraft.name.trim() || createDraft.quota < 0 || (canManageAll.value && !createDraft.ownerId)) return
  saving.value = true
  error.value = ''
  try {
    const payload: CreateOrganizationAPIKeyPayload = {
      name: createDraft.name.trim(),
      group_id: createDraft.groupId || null,
      quota: createDraft.quota
    }
    if (canManageAll.value) payload.owner_id = createDraft.ownerId
    const key = await organizationsApi.createKey(props.organization.id, payload)
    createdKey.value = key.key
    await load()
  } catch (e) {
    notification.error(errorMessage(e))
  } finally {
    saving.value = false
  }
}

function openEdit(key: OrganizationAPIKey) {
  editDraft.keyId = key.id
  editDraft.name = key.name
  editDraft.groupId = key.group_id || 0
  editDraft.quota = key.quota
  editDraft.quotaUsed = key.quota_used
  editOpen.value = true
}

async function saveEdit() {
  if (!editDraft.name.trim() || editDraft.quota < 0) return
  saving.value = true
  error.value = ''
  try {
    const payload: UpdateOrganizationAPIKeyPayload = {
      name: editDraft.name.trim(),
      quota: editDraft.quota,
      ...(editDraft.groupId ? { group_id: editDraft.groupId } : { clear_group: true })
    }
    await organizationsApi.updateKey(props.organization.id, editDraft.keyId, payload)
    editOpen.value = false
    notification.success('密钥配置已保存')
    await load()
  } catch (e) {
    notification.error(errorMessage(e))
  } finally {
    saving.value = false
  }
}

function resetQuota() {
  resetQuotaConfirmOpen.value = true
}

async function confirmResetQuota() {
  saving.value = true
  try {
    await organizationsApi.updateKey(props.organization.id, editDraft.keyId, { reset_quota: true })
    editDraft.quotaUsed = 0
    resetQuotaConfirmOpen.value = false
    notification.success('密钥已用配额已清零')
    await load()
  } catch (e) {
    notification.error(errorMessage(e))
  } finally {
    saving.value = false
  }
}

function openTransfer(key: OrganizationAPIKey) {
  transferDraft.keyId = key.id
  transferDraft.keyName = key.name
  transferDraft.currentOwnerId = key.user_id
  transferDraft.targetUserId = 0
  transferOpen.value = true
}

async function transferKey() {
  if (!transferDraft.targetUserId || transferDraft.targetUserId === transferDraft.currentOwnerId) return
  saving.value = true
  error.value = ''
  try {
    await organizationsApi.transferKey(props.organization.id, transferDraft.keyId, transferDraft.targetUserId)
    transferOpen.value = false
    notification.success('密钥责任人已变更，密钥已自动停用')
    await load()
  } catch (e) {
    notification.error(errorMessage(e))
  } finally {
    saving.value = false
  }
}

async function copy(value: string, successMessage = '密钥已复制'): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(value)
    notification.success(successMessage)
    return true
  } catch {
    notification.error('复制失败，请手动复制')
    return false
  }
}

async function copyEndpoint() {
  if (!(await copy(clientApiBaseUrl.value, 'API 端点已复制'))) return
  endpointCopied.value = true
  window.setTimeout(() => { endpointCopied.value = false }, 1400)
}

function importToCcs(key: OrganizationAPIKey) {
  if (!key.group?.platform) {
    notification.error('请先为密钥绑定权限分组')
    return
  }
  if (key.group.platform === 'antigravity') {
    pendingCcsKey.value = key
    return
  }
  executeCcsImport(key, key.group?.platform === 'gemini' ? 'gemini' : 'claude')
}

function executeCcsImport(key: OrganizationAPIKey, clientType: CcSwitchClientType) {
  if (!key.key) {
    notification.error('无法获取完整密钥，请刷新页面后重试')
    return
  }
  const baseUrl = clientApiBaseUrl.value
  const usageUrl = resolveCcSwitchUsageUrl(baseUrl)
  const usageScript = `({
    request: { url: ${JSON.stringify(usageUrl)}, method: "GET", headers: { "Authorization": "Bearer {{apiKey}}" } },
    extractor: function(response) {
      const remaining = response?.remaining ?? response?.quota?.remaining ?? response?.balance;
      const unit = response?.unit ?? response?.quota?.unit ?? "USD";
      return { isValid: response?.is_active ?? response?.isValid ?? true, remaining, unit };
    }
  })`
  const deeplink = buildCcSwitchImportDeeplink({
    baseUrl,
    platform: key.group?.platform || (clientType === 'codex' ? 'openai' : clientType === 'gemini' ? 'gemini' : 'anthropic'),
    clientType,
    providerName: publicSettings.value?.site_name?.trim() || DEFAULT_SITE_NAME,
    apiKey: key.key,
    usageScript
  })
  window.location.href = deeplink
  pendingCcsKey.value = null
}

async function toggle(key: OrganizationAPIKey) {
  busyKeyId.value = key.id
  error.value = ''
  try {
    await organizationsApi.updateKey(props.organization.id, key.id, { status: key.status === 'active' ? 'disabled' : 'active' })
    notification.success(key.status === 'active' ? '密钥已停用' : '密钥已启用')
    await load()
  } catch (e) {
    notification.error(errorMessage(e))
  } finally {
    busyKeyId.value = 0
  }
}

function remove(key: OrganizationAPIKey) {
  deleteTarget.value = key
}

async function confirmRemove() {
  if (!deleteTarget.value) return
  const key = deleteTarget.value
  busyKeyId.value = key.id
  try {
    await organizationsApi.deleteKey(props.organization.id, key.id)
    deleteTarget.value = null
    notification.success('密钥已删除')
    await load()
  } catch (e) {
    notification.error(errorMessage(e))
  } finally {
    busyKeyId.value = 0
  }
}

const loadMembers = (params: { page: number; page_size: number; search?: string }) => organizationsApi.memberOptions(props.organization.id, params)

function mask(key: string) {
  return key.length > 12 ? `${key.slice(0, 12)}••••` : key
}

watch(() => route.fullPath, load, { immediate: true })
onMounted(() => {
  authApi.publicSettings().then((settings) => { publicSettings.value = settings }).catch(() => {})
})
</script>

<template>
  <div v-if="error" class="organizationError">{{ error }}</div>

  <section class="organizationPanel">
    <header class="organizationPanelHead">
      <div class="organizationPanelTitle">
        <h2>企业密钥</h2>
        <div class="organizationApiEndpoint" aria-label="API 端点">
          <span class="organizationApiEndpointLabel">API 端点</span>
          <span class="organizationApiEndpointDefault">默认</span>
          <span class="organizationApiEndpointDivider" aria-hidden="true"></span>
          <button
            type="button"
            class="organizationApiEndpointCopy"
            :class="{ copied: endpointCopied }"
            :title="endpointCopied ? '已复制 API 端点' : '复制 API 端点'"
            @click="copyEndpoint"
          >
            <code>{{ clientApiBaseUrl }}</code>
            <AppIcon :name="endpointCopied ? 'check' : 'copy'" :size="14" />
          </button>
        </div>
      </div>
      <button class="primary" @click="openCreate"><AppIcon name="plus" :size="18" />创建密钥</button>
    </header>
    <div class="organizationToolbar">
      <label class="searchField"><AppIcon name="search" :size="18" /><input v-model="filters.search" placeholder="搜索名称、密钥或责任人" @keyup.enter="apply()"></label>
      <select v-model="filters.status" @change="apply()"><option value="">全部状态</option><option value="active">启用</option><option value="disabled">停用</option></select>
      <select v-model.number="filters.groupId" @change="apply()"><option :value="0">全部分组</option><option v-for="group in groups" :key="group.id" :value="group.id">{{ group.name }}</option></select>
      <OrganizationRemoteSelect v-if="canManageAll" v-model="filters.ownerId" :loader="loadMembers" all-label="全部责任人" placeholder="搜索责任人" @change="apply()" />
      <button class="secondary" @click="reset">重置</button><button class="primary" @click="apply()">查询</button>
    </div>
    <StateBlock v-if="loading" type="loading" title="正在加载企业密钥" />
    <StateBlock v-else-if="!result.items.length" title="暂无匹配密钥" message="调整查询条件或创建新的企业密钥。" />
    <template v-else>
      <div class="tableWrap desktopOrganizationList">
        <table class="table organizationTable">
          <thead><tr><th>名称</th><th>API Key</th><th>责任人</th><th>分组</th><th>状态</th><th>配额</th><th>创建时间</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="key in result.items" :key="key.id">
              <td><div class="primaryCell"><strong>{{ key.name }}</strong><small>#{{ key.id }}</small></div></td>
              <td><code>{{ mask(key.key) }}</code></td>
              <td>{{ key.owner?.username || key.owner?.email || `#${key.user_id}` }}</td>
              <td>{{ key.group?.name || '未分组' }}</td>
              <td><StatusBadge :value="key.status" /></td>
              <td><OrganizationLimitProgress :progress="key.quota_progress" compact /></td>
              <td>{{ dateTime(key.created_at) }}</td>
              <td>
                <div class="organizationRowActions">
                  <button v-if="!publicSettings?.hide_ccs_import_button" class="ccsAction" title="导入到 CCS" :disabled="busyKeyId === key.id" @click="importToCcs(key)"><AppIcon name="upload" :size="16" /></button>
                  <button title="复制" :disabled="busyKeyId === key.id" @click="copy(key.key)"><AppIcon name="copy" :size="16" /></button>
                  <button title="编辑配置" :disabled="busyKeyId === key.id" @click="openEdit(key)"><AppIcon name="edit" :size="16" /></button>
                  <button v-if="canManageAll" title="分配责任人" :disabled="busyKeyId === key.id" @click="openTransfer(key)"><AppIcon name="user" :size="16" /></button>
                  <button :title="key.status === 'active' ? '停用' : '启用'" :disabled="busyKeyId === key.id" @click="toggle(key)"><AppIcon :name="key.status === 'active' ? 'close' : 'check'" :size="16" /></button>
                  <button class="danger" title="删除" :disabled="busyKeyId === key.id" @click="remove(key)"><AppIcon name="trash" :size="16" /></button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div><div class="mobileOrganizationCards"><article v-for="key in result.items" :key="key.id"><header><div><strong>{{ key.name }}</strong><small>{{ key.owner?.username||key.owner?.email||`#${key.user_id}` }} · {{ key.group?.name||'未分组' }}</small></div><StatusBadge :value="key.status"/></header><OrganizationLimitProgress :progress="key.quota_progress"/><code>{{ mask(key.key) }}</code><footer><button class="secondary" @click="copy(key.key)"><AppIcon name="copy" :size="16"/>复制</button><button class="secondary" @click="openEdit(key)"><AppIcon name="edit" :size="16"/>编辑</button><button class="secondary" @click="toggle(key)"><AppIcon :name="key.status==='active'?'close':'check'" :size="16"/>{{ key.status==='active'?'停用':'启用' }}</button><button class="secondary danger" @click="remove(key)"><AppIcon name="trash" :size="16"/></button></footer></article></div>
      <OrganizationPagination :page="result.page" :page-size="result.page_size" :total="result.total" :pages="result.pages" @page="value => { filters.page = value; apply(false) }" @page-size="value => { filters.pageSize = value; apply() }" />
    </template>
  </section>

  <BaseDialog :open="createOpen" title="创建企业密钥" size="md" :busy="saving" @close="closeCreate">
    <div v-if="createdKey" class="organizationSecretResult">
      <span class="confirmDialogIcon"><AppIcon name="check" :size="24" /></span>
      <strong>密钥已创建</strong>
      <p class="hint">密钥明文仅在此处完整显示，请立即复制并妥善保存。</p>
      <div class="organizationSecret"><code>{{ createdKey }}</code><button type="button" class="secondary" @click="copy(createdKey)"><AppIcon name="copy" :size="16" />复制密钥</button></div>
    </div>
    <form v-else class="organizationDialogForm" @submit.prevent="createKey">
      <label>密钥名称<input v-model="createDraft.name" class="input" maxlength="100" required></label>
      <label v-if="canManageAll">责任人<OrganizationRemoteSelect v-model="createDraft.ownerId" :loader="loadMembers" all-label="请选择责任人" placeholder="搜索责任人" /></label>
      <label>权限分组<select v-model.number="createDraft.groupId"><option :value="0">不绑定分组</option><option v-for="group in groups" :key="group.id" :value="group.id">{{ group.name }}</option></select></label>
      <label>总配额（USD）<input v-model.number="createDraft.quota" class="input" type="number" min="0" step="0.01" required><span class="hint">填写 0 表示不限额。</span></label>
      <div class="organizationDialogActions"><button type="button" class="secondary" :disabled="saving" @click="createOpen = false">取消</button><button class="primary" :disabled="saving || (canManageAll && !createDraft.ownerId)">创建密钥</button></div>
    </form>
    <template v-if="createdKey" #footer><button type="button" class="primary" @click="closeCreate">我已保存</button></template>
  </BaseDialog>

  <BaseDialog :open="editOpen" title="编辑密钥" size="md" :busy="saving" @close="editOpen = false">
    <form class="organizationDialogForm" @submit.prevent="saveEdit">
      <label>密钥名称<input v-model="editDraft.name" class="input" maxlength="100" required></label>
      <label>权限分组<select v-model.number="editDraft.groupId"><option :value="0">不绑定分组</option><option v-for="group in groups" :key="group.id" :value="group.id">{{ group.name }}</option></select></label>
      <label>总配额（USD）<input v-model.number="editDraft.quota" class="input" type="number" min="0" step="0.01" required><span class="hint">填写 0 表示不限额；修改总配额不会清零已用额度。</span></label>
      <div class="organizationQuotaSummary"><span>当前已用配额</span><strong>{{ money(editDraft.quotaUsed) }}</strong><button type="button" class="secondary" :disabled="saving || editDraft.quotaUsed <= 0" @click="resetQuota">清零已用配额</button></div>
      <div class="organizationDialogActions"><button type="button" class="secondary" :disabled="saving" @click="editOpen = false">取消</button><button class="primary" :disabled="saving">保存配置</button></div>
    </form>
  </BaseDialog>

  <BaseDialog :open="transferOpen" title="分配密钥责任人" size="sm" :busy="saving" @close="transferOpen = false">
    <form class="organizationDialogForm" @submit.prevent="transferKey">
      <p class="hint">密钥“{{ transferDraft.keyName }}”转移后会自动停用，需要确认配置后重新启用。</p>
      <label>新责任人<OrganizationRemoteSelect v-model="transferDraft.targetUserId" :loader="loadMembers" all-label="请选择新责任人" placeholder="搜索责任人" /></label>
      <div class="organizationDialogActions"><button type="button" class="secondary" :disabled="saving" @click="transferOpen = false">取消</button><button class="primary" :disabled="saving || !transferDraft.targetUserId">确认分配</button></div>
    </form>
  </BaseDialog>

  <BaseDialog
    :open="!!pendingCcsKey"
    title="选择 CCS 客户端"
    description="Antigravity 可导入到以下两种客户端配置。"
    size="md"
    close-on-backdrop
    @close="pendingCcsKey = null"
  >
    <div v-if="pendingCcsKey" class="organizationCcsChoices">
      <button v-if="pendingCcsKey.group?.platform === 'antigravity'" type="button" @click="executeCcsImport(pendingCcsKey, 'claude')">
        <strong>Claude Code</strong><span>导入 Claude 提供商配置</span>
      </button>
      <button v-if="pendingCcsKey.group?.platform === 'antigravity'" type="button" @click="executeCcsImport(pendingCcsKey, 'gemini')">
        <strong>Gemini CLI</strong><span>导入 Gemini 提供商配置</span>
      </button>
    </div>
  </BaseDialog>

  <ConfirmDialog
    :open="resetQuotaConfirmOpen"
    title="清零已用配额"
    :message="`确认清零密钥“${editDraft.name}”的已用配额？总配额配置不会改变。`"
    confirm-text="确认清零"
    tone="warning"
    :busy="saving"
    @confirm="confirmResetQuota"
    @cancel="resetQuotaConfirmOpen = false"
  />

  <ConfirmDialog
    :open="!!deleteTarget"
    title="删除企业密钥"
    :message="deleteTarget ? `确认删除企业密钥“${deleteTarget.name}”？删除后相关客户端将立即无法访问。` : ''"
    confirm-text="删除密钥"
    tone="danger"
    :busy="!!deleteTarget && busyKeyId === deleteTarget.id"
    @confirm="confirmRemove"
    @cancel="deleteTarget = null"
  />
</template>

<style scoped>
.mobileOrganizationCards{display:none}@media(max-width:640px){.desktopOrganizationList{display:none}.mobileOrganizationCards{padding:10px;display:grid;gap:9px}.mobileOrganizationCards article{min-height:210px;padding:14px;display:grid;gap:12px;border:1px solid var(--line);border-radius:10px;background:var(--panel)}.mobileOrganizationCards header{display:flex;align-items:flex-start;justify-content:space-between;gap:10px}.mobileOrganizationCards header>div{min-width:0;display:grid;gap:3px}.mobileOrganizationCards header small{color:#7186a6;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.mobileOrganizationCards code{overflow:hidden;text-overflow:ellipsis}.mobileOrganizationCards footer{display:grid;grid-template-columns:repeat(4,1fr);gap:6px}.mobileOrganizationCards footer button{min-width:0;min-height:44px;padding:0 6px}.mobileOrganizationCards footer .danger{color:#c03945}}
</style>
