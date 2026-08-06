<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import UserShell from '@/components/UserShell.vue'
import StateBlock from '@/components/StateBlock.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import AppIcon from '@/components/AppIcon.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import { authApi, keysApi } from '@/api'
import { DEFAULT_SITE_NAME } from '@/constants/branding'
import { useNotificationStore } from '@/stores/notifications'
import type { ApiKey, BatchApiKeyUsageStats, CreateApiKeyRequest, Group, PublicSettings, UpdateApiKeyRequest } from '@/types'
import { errorMessage } from '@/utils/format'
import { buildCcSwitchImportDeeplink, resolveCcSwitchUsageUrl, type CcSwitchClientType } from '@/utils/ccswitchImport'

type MetricTone = 'blue' | 'teal' | 'indigo'
type MetricIcon = 'key' | 'check' | 'usage'

const keys = ref<ApiKey[]>([])
const groups = ref<Group[]>([])
const usageMap = ref<Record<string, BatchApiKeyUsageStats>>({})
const total = ref(0)
const page = ref(1)
const pageSize = ref(10)
const search = ref('')
const status = ref('')
const groupFilter = ref('')
const loading = ref(true)
const error = ref('')
const saving = ref(false)
const formOpen = ref(false)
const editing = ref<ApiKey | null>(null)
const formError = ref('')
const newKeyValue = ref('')
const copiedKeyId = ref<number | 'new' | 'endpoint' | null>(null)
const publicSettings = ref<PublicSettings | null>(null)
const pendingCcsKey = ref<ApiKey | null>(null)
const deleteTarget = ref<ApiKey | null>(null)
const notification = useNotificationStore()
const clientApiBaseUrl = computed(() =>
  (publicSettings.value?.api_base_url?.trim() || window.location.origin).replace(/\/+$/, '')
)

const form = reactive({
  name: '',
  group_id: '',
  quota: '',
  rate_limit_5h: '',
  rate_limit_1d: '',
  rate_limit_7d: '',
  ip_whitelist: '',
  enabled: true
})

const activeCount = computed(() => keys.value.filter((item) => item.status === 'active').length)
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))
const pageStart = computed(() => (total.value ? (page.value - 1) * pageSize.value + 1 : 0))
const pageEnd = computed(() => Math.min(total.value, page.value * pageSize.value))
const totalTodayCost = computed(() => Object.values(usageMap.value).reduce((sum, item) => sum + Number(item.today_actual_cost || 0), 0))
const visibleGroups = computed(() => groups.value.slice(0, 8))
const formTitle = computed(() => (editing.value ? '编辑 API Key' : '创建 API Key'))
const submitLabel = computed(() => {
  if (saving.value) {
    return editing.value ? '保存中...' : '生成中...'
  }
  return editing.value ? '保存修改' : '生成密钥'
})

const metricCards = computed<Array<{ label: string; value: string; note: string; icon: MetricIcon; tone: MetricTone }>>(() => [
  {
    label: '已创建密钥',
    value: `${formatInteger(total.value)} 个`,
    note: '当前账号名下全部访问凭证',
    icon: 'key',
    tone: 'blue'
  },
  {
    label: '启用中',
    value: `${formatInteger(activeCount.value)} 个`,
    note: '当前页处于启用状态',
    icon: 'check',
    tone: 'teal'
  },
  {
    label: '今日密钥消耗',
    value: formatCurrency(totalTodayCost.value),
    note: '来自本页密钥的今日用量',
    icon: 'usage',
    tone: 'indigo'
  }
])

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [list, groupList] = await Promise.all([
      keysApi.listKeys({
        page: page.value,
        page_size: pageSize.value,
        search: search.value || undefined,
        status: status.value || undefined,
        group_id: groupFilter.value ? Number(groupFilter.value) : undefined,
        sort_by: 'created_at',
        sort_order: 'desc'
      }),
      keysApi.listAvailableGroups()
    ])
    keys.value = list.items || []
    total.value = list.total || 0
    groups.value = groupList || []
    if (keys.value.length) {
      usageMap.value = await keysApi.getApiKeysUsage(keys.value.map((item) => item.id))
    } else {
      usageMap.value = {}
    }
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    loading.value = false
  }
}

function importToCcs(key: ApiKey) {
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

function executeCcsImport(key: ApiKey, clientType: CcSwitchClientType) {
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
    platform: key.group?.platform,
    clientType,
    providerName: publicSettings.value?.site_name?.trim() || DEFAULT_SITE_NAME,
    apiKey: key.key,
    usageScript
  })
  window.location.href = deeplink
  pendingCcsKey.value = null
}

function resetForm() {
  editing.value = null
  form.name = ''
  form.group_id = ''
  form.quota = ''
  form.rate_limit_5h = ''
  form.rate_limit_1d = ''
  form.rate_limit_7d = ''
  form.ip_whitelist = ''
  form.enabled = true
  formError.value = ''
  newKeyValue.value = ''
}

function openCreate() {
  resetForm()
  form.group_id = groups.value[0] ? String(groups.value[0].id) : ''
  formOpen.value = true
}

function openEdit(key: ApiKey) {
  editing.value = key
  form.name = key.name
  form.group_id = key.group_id ? String(key.group_id) : (groups.value[0] ? String(groups.value[0].id) : '')
  form.quota = key.quota && key.quota > 0 ? String(key.quota) : ''
  form.rate_limit_5h = key.rate_limit_5h && key.rate_limit_5h > 0 ? String(key.rate_limit_5h) : ''
  form.rate_limit_1d = key.rate_limit_1d && key.rate_limit_1d > 0 ? String(key.rate_limit_1d) : ''
  form.rate_limit_7d = key.rate_limit_7d && key.rate_limit_7d > 0 ? String(key.rate_limit_7d) : ''
  form.ip_whitelist = key.ip_whitelist?.join(', ') || ''
  form.enabled = key.status !== 'inactive'
  formError.value = ''
  newKeyValue.value = ''
  formOpen.value = true
}

function closeForm() {
  resetForm()
  formOpen.value = false
}

function numberOrUndefined(value: string): number | undefined {
  if (value.trim() === '') {
    return undefined
  }
  const parsed = Number(value)
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : undefined
}

function parseIpWhitelist(value: string): string[] {
  return value
    .split(/[\s,;，；]+/)
    .map((item) => item.trim())
    .filter(Boolean)
}

async function save() {
  formError.value = ''
  if (!form.group_id) {
    formError.value = '暂无可用模型分组，请联系管理员配置后再试'
    return
  }
  saving.value = true
  try {
    const payload: CreateApiKeyRequest = {
      name: form.name.trim(),
      group_id: Number(form.group_id),
      ip_whitelist: parseIpWhitelist(form.ip_whitelist),
      quota: numberOrUndefined(form.quota),
      rate_limit_5h: numberOrUndefined(form.rate_limit_5h),
      rate_limit_1d: numberOrUndefined(form.rate_limit_1d),
      rate_limit_7d: numberOrUndefined(form.rate_limit_7d)
    }

    if (editing.value) {
      const updatePayload: UpdateApiKeyRequest = {
        ...payload,
        status: form.enabled ? 'active' : 'inactive'
      }
      await keysApi.updateKey(editing.value.id, updatePayload)
      notification.success('密钥配置已保存')
      closeForm()
    } else {
      const created = await keysApi.createKey(payload)
      newKeyValue.value = created.key || ''
      if (!form.enabled && created.id) {
        await keysApi.updateKey(created.id, { status: 'inactive' })
      }
      notification.success('密钥已创建')
      closeForm()
    }
    await load()
  } catch (err) {
    formError.value = errorMessage(err)
  } finally {
    saving.value = false
  }
}

async function toggle(key: ApiKey) {
  try {
    await keysApi.updateKey(key.id, { status: key.status === 'active' ? 'inactive' : 'active' })
    notification.success(key.status === 'active' ? '密钥已停用' : '密钥已启用')
    await load()
  } catch (err) {
    notification.error(errorMessage(err))
  }
}

function remove(key: ApiKey) {
  deleteTarget.value = key
}

async function confirmRemove() {
  if (!deleteTarget.value) return
  const target = deleteTarget.value
  saving.value = true
  try {
    await keysApi.deleteKey(target.id)
    deleteTarget.value = null
    notification.success('密钥已删除')
    await load()
  } catch (err) {
    notification.error(errorMessage(err))
  } finally {
    saving.value = false
  }
}

function fallbackCopy(value: string): boolean {
  const textarea = document.createElement('textarea')
  textarea.value = value
  textarea.setAttribute('readonly', 'true')
  textarea.style.cssText = 'position:fixed;left:0;top:0;width:1px;height:1px;opacity:0;pointer-events:none'
  document.body.appendChild(textarea)
  textarea.focus({ preventScroll: true })
  textarea.select()
  textarea.setSelectionRange(0, textarea.value.length)
  try {
    return document.execCommand('copy')
  } finally {
    document.body.removeChild(textarea)
  }
}

async function copy(value?: string, id?: number | 'new' | 'endpoint') {
  if (!value) {
    return
  }
  let copied = false
  if (navigator.clipboard && window.isSecureContext) {
    try {
      await navigator.clipboard.writeText(value)
      copied = true
    } catch {
      copied = fallbackCopy(value)
    }
  } else {
    copied = fallbackCopy(value)
  }
  if (!copied) {
    notification.error('复制失败，请手动复制')
    return
  }
  copiedKeyId.value = id || null
  notification.success('已复制')
  window.setTimeout(() => {
    if (copiedKeyId.value === id) {
      copiedKeyId.value = null
    }
  }, 1400)
}

async function applyFilters() {
  page.value = 1
  await load()
}

async function changePage(nextPage: number) {
  const bounded = Math.min(totalPages.value, Math.max(1, nextPage))
  if (bounded === page.value) {
    return
  }
  page.value = bounded
  await load()
}

async function changePageSize() {
  page.value = 1
  await load()
}

function selectFormGroup(value: string) {
  form.group_id = value
}

function formatInteger(value?: number | null): string {
  return Number(value || 0).toLocaleString('zh-CN')
}

function formatCurrency(value?: number | null): string {
  return `$${Number(value || 0).toLocaleString('zh-CN', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2
  })}`
}

function maskKey(key: ApiKey): string {
  const value = key.key_prefix || key.key || `#${key.id}`
  if (value.length <= 14) {
    return value
  }
  return `${value.slice(0, 8)}********${value.slice(-4)}`
}

function groupLabel(key: ApiKey): string {
  return key.group?.name || key.group_name || groups.value.find((group) => group.id === key.group_id)?.name || '全部模型'
}

function groupMeta(group?: Group | null): string {
  if (!group) {
    return '默认路由'
  }
  return group.platform || group.subscription_type || '模型分组'
}

function limitLabel(key: ApiKey): string {
  if (Number(key.rate_limit_1d || 0) > 0) {
    return `${formatCurrency(key.rate_limit_1d)} 每日`
  }
  if (Number(key.quota || 0) > 0) {
    return `${formatCurrency(key.quota)} 总额`
  }
  return '无限制'
}

function recentLabel(value?: string | null): string {
  if (!value) {
    return '-'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  const diff = Date.now() - date.getTime()
  if (diff < 60_000) {
    return '刚刚'
  }
  if (diff < 3_600_000) {
    return `${Math.max(1, Math.floor(diff / 60_000))}分钟前`
  }
  if (diff < 86_400_000) {
    return `${Math.floor(diff / 3_600_000)}小时前`
  }
  if (diff < 604_800_000) {
    return `${Math.floor(diff / 86_400_000)}天前`
  }
  return date.toLocaleDateString()
}

onMounted(() => {
  load()
  authApi.publicSettings().then((settings) => { publicSettings.value = settings }).catch(() => {})
})
</script>

<template>
  <UserShell>
    <div class="keysPage">
      <div class="keysWorkspace">
        <div class="keysPrimary">
          <section class="keyMetrics" aria-label="密钥概览">
            <article v-for="card in metricCards" :key="card.label" class="keyMetricCard" :class="card.tone">
              <span class="metricBubble">
                <AppIcon :name="card.icon" :size="30" />
              </span>
              <div class="metricCopy">
                <span>{{ card.label }}</span>
                <strong>{{ card.value }}</strong>
                <small>{{ card.note }}</small>
              </div>
            </article>

            <article class="keyAdvice">
              <div class="adviceTitle">
                <span>
                  <AppIcon name="check" />
                </span>
                <strong>安全建议</strong>
              </div>
              <p>密钥仅在创建时完整显示。建议为不同应用创建独立密钥，并设置每日额度限制。</p>
            </article>
          </section>

          <section class="keysListPanel">
            <div class="listHead">
              <div class="listTitleRow">
                <div class="listTitleMain">
                  <h2>密钥列表</h2>
                  <div class="apiEndpointRow" aria-label="API 端点">
                    <span class="apiEndpointLabel">API 端点</span>
                    <span class="apiEndpointDefault">默认</span>
                    <span class="apiEndpointDivider" aria-hidden="true"></span>
                    <button
                      type="button"
                      class="apiEndpointCopy"
                      :class="{ copied: copiedKeyId === 'endpoint' }"
                      :title="copiedKeyId === 'endpoint' ? '已复制 API 端点' : '复制 API 端点'"
                      @click="copy(clientApiBaseUrl, 'endpoint')"
                    >
                      <code>{{ clientApiBaseUrl }}</code>
                      <AppIcon :name="copiedKeyId === 'endpoint' ? 'check' : 'copy'" :size="14" />
                    </button>
                  </div>
                </div>
                <button class="primary listCreateButton" @click="openCreate">
                  <AppIcon name="plus" />
                  <span>创建密钥</span>
                </button>
              </div>
              <div class="filters">
                <label class="searchField">
                  <AppIcon name="search" />
                  <input v-model="search" placeholder="搜索密钥名称" @keyup.enter="applyFilters" />
                </label>
                <select v-model="status" @change="applyFilters">
                  <option value="">全部状态</option>
                  <option value="active">启用</option>
                  <option value="inactive">停用</option>
                </select>
                <select v-model="groupFilter" @change="applyFilters">
                  <option value="">全部模型</option>
                  <option v-for="group in groups" :key="group.id" :value="String(group.id)">
                    {{ group.name }}
                  </option>
                </select>
              </div>
            </div>

            <StateBlock v-if="loading" type="loading" title="正在加载密钥" />
            <StateBlock v-else-if="error" type="error" :message="error" @retry="load" />
            <StateBlock v-else-if="!keys.length" title="暂无 API 密钥" message="创建密钥后即可在这里查看、停用和统计用量。" />
            <template v-else>
              <div class="tableWrap keyTableWrap">
                <table class="table keyTable">
                  <thead>
                    <tr>
                      <th>密钥名称</th>
                      <th>API Key</th>
                      <th>状态</th>
                      <th>权限模型</th>
                      <th>今日用量</th>
                      <th>额度限制</th>
                      <th>最近使用</th>
                      <th>操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="key in keys" :key="key.id">
                      <td>
                        <div class="nameCell">
                          <strong>{{ key.name }}</strong>
                          <small>#{{ key.id }}</small>
                        </div>
                      </td>
                      <td>
                        <div class="keyCode">
                          <code>{{ maskKey(key) }}</code>
                          <button :title="copiedKeyId === key.id ? '已复制' : '复制密钥'" @click="copy(key.key || key.key_prefix, key.id)">
                            <AppIcon name="copy" :size="16" />
                          </button>
                        </div>
                      </td>
                      <td><StatusBadge :value="key.status" /></td>
                      <td>
                        <span class="modelText">{{ groupLabel(key) }}</span>
                      </td>
                      <td>{{ formatCurrency(usageMap[String(key.id)]?.today_actual_cost) }}</td>
                      <td>{{ limitLabel(key) }}</td>
                      <td>{{ recentLabel(key.last_used_at) }}</td>
                      <td>
                        <div class="rowActions">
                          <button
                            v-if="!publicSettings?.hide_ccs_import_button"
                            class="ccsAction"
                            title="导入到 CCS"
                            @click="importToCcs(key)"
                          >
                            <AppIcon name="upload" :size="16" />
                          </button>
                          <button title="编辑" @click="openEdit(key)">
                            <AppIcon name="edit" :size="16" />
                          </button>
                          <button :title="key.status === 'active' ? '停用' : '启用'" @click="toggle(key)">
                            <AppIcon :name="key.status === 'active' ? 'close' : 'check'" :size="16" />
                          </button>
                          <button class="danger" title="删除" @click="remove(key)">
                            <AppIcon name="trash" :size="16" />
                          </button>
                        </div>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>

              <footer class="paginationBar">
                <div>
                  <button :disabled="page <= 1" title="上一页" @click="changePage(page - 1)">
                    <AppIcon name="chevronDoubleLeft" :size="18" />
                  </button>
                  <button class="active">{{ page }}</button>
                  <button :disabled="page >= totalPages" title="下一页" @click="changePage(page + 1)">
                    <AppIcon name="chevronDoubleRight" :size="18" />
                  </button>
                </div>
                <span>{{ pageStart }}-{{ pageEnd }} / {{ total }}</span>
                <select v-model.number="pageSize" @change="changePageSize">
                  <option :value="10">10 条/页</option>
                  <option :value="20">20 条/页</option>
                  <option :value="50">50 条/页</option>
                </select>
              </footer>
            </template>
          </section>
        </div>

        <BaseDialog :open="formOpen" :title="formTitle" size="lg" :busy="saving" @close="closeForm">
          <form class="keyForm dialogKeyForm" @submit.prevent="save">
            <label>
              <span class="fieldLabel">密钥名称</span>
              <div class="inputWithCount">
                <input v-model="form.name" maxlength="64" required placeholder="New Project Key" />
                <small>{{ form.name.length }} / 64</small>
              </div>
            </label>

            <div>
              <span class="fieldLabel">可用模型</span>
              <div class="groupPicker">
                <button
                  v-for="group in visibleGroups"
                  :key="group.id"
                  type="button"
                  :class="{ active: form.group_id === String(group.id) }"
                  @click="selectFormGroup(String(group.id))"
                >
                  <strong>{{ group.name }}</strong>
                  <small>{{ groupMeta(group) }}</small>
                </button>
                <p v-if="!visibleGroups.length" class="fieldHint">暂无可用模型分组，请联系管理员配置。</p>
              </div>
            </div>

            <label>
              <span class="fieldLabel">每日额度限制</span>
              <div class="moneyInput">
                <span>$</span>
                <input v-model="form.rate_limit_1d" type="number" min="0" step="0.01" placeholder="100" />
              </div>
            </label>

            <label>
              <span class="fieldLabel">IP 白名单（可选）</span>
              <input v-model="form.ip_whitelist" class="input" placeholder="例如：192.168.1.1, 10.0.0.0/24" />
              <small class="fieldHint">留空表示不限制 IP 访问</small>
            </label>

            <div class="statusRow">
              <span class="fieldLabel">状态</span>
              <button type="button" class="switch" :class="{ active: form.enabled }" @click="form.enabled = !form.enabled">
                <span />
              </button>
              <strong>{{ form.enabled ? '启用' : '停用' }}</strong>
            </div>

            <div v-if="newKeyValue" class="newKeyBox">
              <code>{{ newKeyValue }}</code>
              <button type="button" @click="copy(newKeyValue, 'new')">
                <AppIcon name="copy" :size="16" />
                {{ copiedKeyId === 'new' ? '已复制' : '复制' }}
              </button>
            </div>
            <p v-if="newKeyValue" class="fieldHint">密钥明文通常只在创建时返回，请及时保存到你的客户端配置。</p>

            <div class="authError">{{ formError }}</div>
            <div class="formButtons">
              <button class="secondary" type="button" @click="closeForm">取消</button>
              <button class="primary" type="submit" :disabled="saving">{{ submitLabel }}</button>
            </div>
          </form>
        </BaseDialog>
      </div>
    </div>

    <BaseDialog
      :open="!!pendingCcsKey"
      title="选择 CCS 客户端"
      description="Antigravity 可导入到以下两种客户端配置。"
      size="md"
      close-on-backdrop
      @close="pendingCcsKey = null"
    >
        <div v-if="pendingCcsKey" class="ccsChoices">
          <button type="button" @click="executeCcsImport(pendingCcsKey, 'claude')">
            <strong>Claude Code</strong><span>导入 Claude 提供商配置</span>
          </button>
          <button type="button" @click="executeCcsImport(pendingCcsKey, 'gemini')">
            <strong>Gemini CLI</strong><span>导入 Gemini 提供商配置</span>
          </button>
        </div>
    </BaseDialog>

    <ConfirmDialog
      :open="!!deleteTarget"
      title="删除 API 密钥"
      :message="deleteTarget ? `确认删除密钥“${deleteTarget.name}”？删除后使用该密钥的客户端将立即无法访问。` : ''"
      confirm-text="删除密钥"
      tone="danger"
      :busy="saving"
      @confirm="confirmRemove"
      @cancel="deleteTarget = null"
    />
  </UserShell>
</template>

<style scoped>
.keysPage {
  display: grid;
  gap: 24px;
}

.keysWorkspace {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-items: start;
  gap: 16px;
}

.keysPrimary {
  min-width: 0;
  display: grid;
  gap: 20px;
}

.keyMetrics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 16px;
}

.keyMetricCard,
.keyAdvice,
.keysListPanel,
.keyFormPanel {
  border: 1px solid #d7e7f8;
  border-radius: 8px;
  background: rgba(255, 255, 255, .94);
  box-shadow: 0 8px 22px rgba(24, 82, 143, .055);
}

.keyMetricCard {
  min-height: 132px;
  padding: 18px 20px 16px;
  position: relative;
  overflow: hidden;
  display: grid;
  grid-template-columns: 54px minmax(0, 1fr);
  gap: 14px;
}

.metricBubble {
  width: 52px;
  height: 52px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  color: #0968ff;
  background: #eef5ff;
  box-shadow: inset 0 0 0 1px #cfe0f8;
}

.keyMetricCard.teal .metricBubble {
  color: #0b9c93;
  background: #e9fbf8;
}

.keyMetricCard.indigo .metricBubble {
  color: #0968ff;
  background: #edf5ff;
}

.metricCopy {
  min-width: 0;
}

.metricCopy span,
.metricCopy small {
  display: block;
  color: #657894;
}

.metricCopy strong {
  display: block;
  margin: 8px 0 6px;
  color: #071832;
  font-size: 26px;
  line-height: 1.1;
  letter-spacing: 0;
  white-space: nowrap;
}

.metricCopy small {
  font-size: 12px;
  line-height: 1.4;
}

.keyAdvice {
  min-height: 132px;
  padding: 18px 20px;
  color: #365171;
  background: linear-gradient(135deg, rgba(255, 255, 255, .96), rgba(239, 247, 255, .92));
  border-color: #bed7fb;
}

.adviceTitle {
  display: flex;
  align-items: center;
  gap: 10px;
  color: #0968ff;
}

.adviceTitle span {
  width: 28px;
  height: 28px;
  display: inline-grid;
  place-items: center;
}

.adviceTitle strong {
  color: #0968ff;
}

.keyAdvice p {
  margin: 10px 0 0;
  color: #667894;
  font-size: 14px;
  line-height: 1.6;
}

.keysListPanel {
  overflow: hidden;
}

.listHead {
  min-height: 104px;
  padding: 18px 20px 16px;
  display: grid;
  gap: 14px;
  border-bottom: 1px solid #e3edf8;
}

.listHead h2 {
  margin: 0;
  color: #071832;
  font-size: 18px;
}

.listTitleRow {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.listTitleMain {
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 14px;
}

.listCreateButton {
  min-width: 132px;
  min-height: 40px;
  white-space: nowrap;
}

.filters {
  gap: 12px;
}

.filters select {
  width: 148px;
  min-width: 0;
  flex: none;
}

.apiEndpointRow {
  width: fit-content;
  max-width: 100%;
  min-height: 34px;
  padding: 6px 10px;
  display: flex;
  align-items: center;
  gap: 8px;
  color: #607492;
  border: 1px solid #d7e5f4;
  border-radius: 7px;
  background: #f8fbff;
  font-size: 12px;
}

.apiEndpointLabel {
  flex: none;
  color: #3a5273;
  font-weight: 700;
}

.apiEndpointDefault {
  flex: none;
  padding: 1px 5px;
  color: #0b8f87;
  border-radius: 4px;
  background: #e8f9f6;
  font-size: 10px;
  font-weight: 700;
}

.apiEndpointDivider {
  width: 1px;
  height: 14px;
  flex: none;
  background: #d7e3f0;
}

.apiEndpointCopy {
  min-width: 0;
  padding: 0;
  display: inline-flex;
  align-items: center;
  gap: 7px;
  color: #607492;
  border: 0;
  background: transparent;
  cursor: pointer;
}

.apiEndpointCopy code {
  min-width: 0;
  overflow: hidden;
  color: inherit;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.apiEndpointCopy:hover,
.apiEndpointCopy:focus-visible {
  color: #0968ff;
}

.apiEndpointCopy:focus-visible {
  outline: 2px solid rgba(9, 104, 255, .25);
  outline-offset: 3px;
  border-radius: 3px;
}

.apiEndpointCopy.copied {
  color: #0b9c93;
}

:global(:root[data-theme="dark"] .apiEndpointRow) {
  color: #9db0ca;
  border-color: #304763;
  background: #0d1c30;
}

:global(:root[data-theme="dark"] .apiEndpointLabel) {
  color: #cfe0f4;
}

:global(:root[data-theme="dark"] .apiEndpointDefault) {
  color: #55d4c6;
  background: rgba(20, 137, 126, .18);
}

:global(:root[data-theme="dark"] .apiEndpointDivider) {
  background: #304763;
}

.searchField {
  width: 260px;
  min-width: 220px;
}

.keyTableWrap {
  margin: 0;
}

.keyTable {
  min-width: 0;
  table-layout: fixed;
}

.keyTable th,
.keyTable td {
  height: 58px;
  padding: 0 10px;
  color: #263d5d;
}

.keyTable th {
  height: 44px;
  color: #526b90;
  font-size: 14px;
  background: #f8fbff;
}

.keyTable th:nth-child(1) { width: 11%; }
.keyTable th:nth-child(2) { width: 20%; }
.keyTable th:nth-child(3) { width: 8%; }
.keyTable th:nth-child(4) { width: 13%; }
.keyTable th:nth-child(5) { width: 11%; }
.keyTable th:nth-child(6) { width: 12%; }
.keyTable th:nth-child(7) { width: 10%; }
.keyTable th:nth-child(8) { width: 15%; }

.nameCell {
  display: grid;
  gap: 4px;
}

.nameCell strong {
  color: #10244a;
}

.nameCell small {
  color: #7a8da8;
}

.keyCode {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  max-width: 220px;
}

.keyCode code {
  min-width: 0;
  overflow: hidden;
  color: #203c66;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.keyCode button,
.rowActions button,
.paginationBar button,
.keyFormPanel header button {
  width: 36px;
  height: 36px;
  border: 1px solid #d4e2f5;
  border-radius: 8px;
  color: #244a76;
  background: white;
  display: inline-grid;
  place-items: center;
}

.keyCode button {
  width: 28px;
  height: 28px;
  flex: none;
}

.keyCode button:hover,
.rowActions button:hover,
.paginationBar button:hover,
.keyFormPanel header button:hover {
  color: #0968ff;
  background: #f2f8ff;
  border-color: #9fc4fb;
}

.modelText {
  max-width: 160px;
  display: inline-block;
  overflow: hidden;
  text-overflow: ellipsis;
  vertical-align: middle;
  white-space: nowrap;
}

.rowActions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.rowActions .danger {
  color: #ef4444;
  border-color: #ffd3d3;
}

.rowActions .ccsAction { color: #0968ff; }

.ccsChoices { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
.ccsChoices button { display: grid; gap: 6px; padding: 22px 14px; border: 1px solid #d4e2f5; border-radius: 12px; color: #244a76; background: #f8fbff; }
.ccsChoices button:hover { border-color: #6ca7f7; background: #eef6ff; }
.ccsChoices span { color: #7a8da8; font-size: 12px; }

.paginationBar {
  min-height: 78px;
  padding: 0 22px;
  display: flex;
  align-items: center;
  gap: 16px;
  border-top: 1px solid #e3edf8;
}

.paginationBar div {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.paginationBar button.active {
  color: white;
  background: linear-gradient(180deg, #2d89ff, #0865f5);
  border-color: #0968ff;
}

.paginationBar button:disabled {
  opacity: .45;
  cursor: not-allowed;
}

.paginationBar span {
  color: #667894;
  font-size: 14px;
}

.paginationBar select {
  width: 112px;
  margin-left: auto;
}

.keyFormPanel {
  position: sticky;
  top: 22px;
  overflow: hidden;
}

.keyFormPanel header {
  height: 76px;
  padding: 0 22px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.keyFormPanel h2 {
  margin: 0;
  color: #071832;
  font-size: 19px;
}

.keyForm {
  padding: 0 22px 24px;
  display: grid;
  gap: 16px;
}

.dialogKeyForm { padding: 0; }

.inputWithCount,
.moneyInput {
  height: 44px;
  border: 1px solid #cfdef2;
  border-radius: 8px;
  background: white;
  display: flex;
  align-items: center;
  overflow: hidden;
}

.inputWithCount input,
.moneyInput input {
  min-width: 0;
  flex: 1;
  height: 100%;
  border: 0;
  outline: 0;
  color: #203c66;
  background: transparent;
}

.inputWithCount input {
  padding: 0 10px 0 12px;
}

.inputWithCount small {
  flex: none;
  padding: 0 12px;
  color: #7a8da8;
  font-size: 12px;
}

.moneyInput span {
  width: 42px;
  align-self: stretch;
  border-right: 1px solid #d7e4f4;
  color: #203c66;
  background: #f8fbff;
  display: grid;
  place-items: center;
}

.moneyInput input {
  padding: 0 12px;
}

.inputWithCount:focus-within,
.moneyInput:focus-within {
  border-color: #8dbbfb;
  box-shadow: 0 0 0 3px rgba(9, 104, 255, .08);
}

.groupPicker {
  max-height: 126px;
  border: 1px solid #cfdef2;
  border-radius: 8px;
  padding: 8px;
  display: flex;
  align-items: flex-start;
  align-content: flex-start;
  flex-wrap: wrap;
  gap: 8px;
  overflow-y: auto;
  background: white;
}

.groupPicker button {
  min-height: 34px;
  max-width: 100%;
  border: 1px solid transparent;
  border-radius: 6px;
  padding: 6px 10px;
  color: #365171;
  background: #f2f6fb;
  display: grid;
  gap: 2px;
  text-align: left;
}

.groupPicker button.active {
  color: #0968ff;
  border-color: #b9d4fb;
  background: #edf5ff;
}

.groupPicker strong,
.groupPicker small {
  max-width: 126px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.groupPicker strong {
  font-size: 13px;
}

.groupPicker small {
  color: #7a8da8;
  font-size: 11px;
}

.fieldHint {
  display: block;
  margin: 7px 0 0;
  color: #7283a0;
  font-size: 12px;
  line-height: 1.5;
}

.statusRow {
  min-height: 42px;
  display: grid;
  grid-template-columns: minmax(56px, 1fr) auto auto;
  align-items: center;
  gap: 10px;
}

.statusRow .fieldLabel {
  margin: 0;
}

.statusRow strong {
  color: #203c66;
  font-size: 14px;
}

.switch {
  width: 48px;
  height: 28px;
  border: 0;
  border-radius: 999px;
  padding: 3px;
  background: #cbd7e7;
  transition: background .16s ease;
}

.switch span {
  width: 22px;
  height: 22px;
  border-radius: 50%;
  background: white;
  display: block;
  box-shadow: 0 2px 6px rgba(34, 59, 92, .16);
  transition: transform .16s ease;
}

.switch.active {
  background: #0968ff;
}

.switch.active span {
  transform: translateX(20px);
}

.newKeyBox {
  min-height: 48px;
  border: 1px solid #b9d4fb;
  border-radius: 8px;
  background: #f7fbff;
  display: flex;
  align-items: center;
  overflow: hidden;
}

.newKeyBox code {
  min-width: 0;
  flex: 1;
  padding: 0 12px;
  overflow: hidden;
  color: #203c66;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.newKeyBox button {
  align-self: stretch;
  min-width: 88px;
  border: 0;
  border-left: 1px solid #d7e4f4;
  color: #0968ff;
  background: white;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
}

.formButtons {
  display: grid;
  grid-template-columns: .85fr 1.25fr;
  gap: 12px;
}

.formButtons .primary,
.formButtons .secondary {
  width: 100%;
}

:global(:root[data-theme="dark"] .filters select) {
  color: #e7effa;
  background-color: #0d1c30;
  border-color: #304763;
  background-image:
    linear-gradient(45deg, transparent 50%, #9db0ca 50%),
    linear-gradient(135deg, #9db0ca 50%, transparent 50%);
  background-position:
    calc(100% - 16px) calc(50% - 2px),
    calc(100% - 11px) calc(50% - 2px);
  background-repeat: no-repeat;
  background-size: 5px 5px;
}

:global(:root[data-theme="dark"] .filters select:hover) {
  background-color: #10233a;
  border-color: #47709f;
}

:global(:root[data-theme="dark"] .filters select:focus) {
  border-color: #69a7ff;
  box-shadow: 0 0 0 3px rgba(105, 167, 255, .16);
}

:global(:root[data-theme="dark"] .filters select option) {
  color: #e7effa;
  background: #0d1c30;
}

:global(:root[data-theme="dark"] .listHead),
:global(:root[data-theme="dark"] .paginationBar) {
  border-color: #263a55;
}

:global(:root[data-theme="dark"] .keyTable th) {
  color: #a9bdd5;
  background: #10233a;
  border-color: #2b405a;
}

:global(:root[data-theme="dark"] .keyTable td) {
  color: #d8e5f5;
  border-color: #253a53;
}

:global(:root[data-theme="dark"] .keyTable tbody tr:hover) {
  background: #142a45;
  box-shadow: inset 3px 0 0 rgba(105, 167, 255, .52);
}

:global(:root[data-theme="dark"] .nameCell strong) {
  color: #f2f7ff;
}

:global(:root[data-theme="dark"] .nameCell small),
:global(:root[data-theme="dark"] .paginationBar span) {
  color: #9db0ca;
}

:global(:root[data-theme="dark"] .keyCode code) {
  color: #cfe0f4;
}

:global(:root[data-theme="dark"] .modelText) {
  color: #d8e5f5;
}

:global(:root[data-theme="dark"] .keyCode button),
:global(:root[data-theme="dark"] .rowActions button),
:global(:root[data-theme="dark"] .paginationBar button) {
  color: #bcd0ea;
  background: #10233a;
  border-color: #304763;
}

:global(:root[data-theme="dark"] .keyCode button:hover),
:global(:root[data-theme="dark"] .rowActions button:hover),
:global(:root[data-theme="dark"] .paginationBar button:hover) {
  color: #8dbdff;
  background: #1a304d;
  border-color: #47709f;
}

:global(:root[data-theme="dark"] .rowActions .ccsAction) {
  color: #69a7ff;
}

:global(:root[data-theme="dark"] .rowActions .danger) {
  color: #ff737d;
  border-color: #6b3b49;
}

:global(:root[data-theme="dark"] .paginationBar button.active) {
  color: #fff;
  background: linear-gradient(180deg, #2d89ff, #0865f5);
  border-color: #69a7ff;
}

@media (max-width: 1500px) {
  .keysWorkspace {
    grid-template-columns: minmax(0, 1fr);
  }

  .keyFormPanel {
    position: static;
  }
}

@media (max-width: 1180px) {
  .keyMetrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 720px) {
  .keyMetrics {
    grid-template-columns: 1fr;
  }

  .listHead {
    padding: 20px 16px;
  }

  .listTitleRow {
    align-items: stretch;
    flex-direction: column;
  }

  .listTitleMain {
    align-items: flex-start;
    flex-direction: column;
    gap: 10px;
  }

  .listCreateButton {
    width: 100%;
  }

  .filters,
  .filters select,
  .searchField {
    width: 100%;
  }

  .apiEndpointRow {
    width: 100%;
  }

  .apiEndpointCopy {
    flex: 1;
  }

  .paginationBar {
    align-items: flex-start;
    flex-direction: column;
    padding: 16px;
  }

  .paginationBar select {
    width: 100%;
    margin-left: 0;
  }

  .keyForm {
    padding: 0 16px 20px;
  }

  .formButtons {
    grid-template-columns: 1fr;
  }
}
</style>
