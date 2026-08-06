<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import UserShell from '@/components/UserShell.vue'
import Panel from '@/components/Panel.vue'
import StateBlock from '@/components/StateBlock.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import AppIcon from '@/components/AppIcon.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import { financeApi, userApi } from '@/api'
import { useAuthStore } from '@/stores/auth'
import { useNotificationStore } from '@/stores/notifications'
import type { WalletSummary } from '@/api/finance'
import type { BindableAuthProvider } from '@/api/user'
import type {
  NotifyEmailEntry,
  TotpSetupResponse,
  TotpStatus,
  TotpVerificationMethod,
  User,
  UserAuthBindingStatus,
  UserAuthProvider,
  UserLoginRecord,
  UserProfileSourceContext
} from '@/types'
import { dateTime, errorMessage, money } from '@/utils/format'

type TotpAction = 'setup' | 'disable'
type TotpStep = 'verify' | 'secret' | 'confirm'
type ProfileDialog = 'profile' | 'password' | 'security' | 'notify' | 'email-binding' | 'totp' | 'agreement'
type AgreementDocument = 'terms' | 'privacy' | 'platform_spec'

const auth = useAuthStore()
const notification = useNotificationStore()
const route = useRoute()
const user = ref<User | null>(null)
const walletSummary = ref<WalletSummary | null>(null)
const totp = ref<TotpStatus | null>(null)
const loading = ref(true)
const error = ref('')
const message = ref('')

const profileSaving = ref(false)
const passwordSaving = ref(false)
const securitySaving = ref(false)
const notifySaving = ref(false)
const notifySending = ref(false)
const notifyVerifying = ref(false)
const agreementSaving = ref('')
const agreementTarget = ref<AgreementDocument | null>(null)
const activeDialog = ref<ProfileDialog | null>(null)
const emailBindingOpen = ref(false)
const emailBindingSending = ref(false)
const emailBindingSaving = ref(false)
const bindingStarting = ref<BindableAuthProvider | null>(null)
const bindingUnbinding = ref<BindableAuthProvider | null>(null)
const notifyEmailDeleteTarget = ref<NotifyEmailEntry | null>(null)
const unbindTarget = ref<BindableAuthProvider | null>(null)

const avatarFileInput = ref<HTMLInputElement | null>(null)
const avatarReading = ref(false)
const avatarError = ref('')
const avatarFileName = ref('')

const totpAction = ref<TotpAction | null>(null)
const totpStep = ref<TotpStep>('verify')
const totpMethod = ref<TotpVerificationMethod['method']>('password')
const totpMethodLoading = ref(false)
const totpBusy = ref(false)
const totpCodeSending = ref(false)
const totpSetup = ref<TotpSetupResponse | null>(null)

const maxAvatarFileBytes = 5 * 1024 * 1024
const maxAvatarPayloadBytes = 90 * 1024
const avatarCanvasMaxSide = 320

const dialogBusy = computed(() => profileSaving.value || passwordSaving.value || securitySaving.value || notifySaving.value || emailBindingSaving.value || totpBusy.value || !!agreementSaving.value)

watch(message, (value) => {
  if (!value) return
  const success = /^(资料已更新|安全设置已保存|密码已更新|通知偏好已保存|确认时间已更新|验证码已发送|通知邮箱已验证|通知邮箱已移除|两步验证已关闭|两步验证已开启|邮箱登录方式已更新|邮箱登录方式已绑定|.+ 已解绑|已复制)$/.test(value)
  if (success) notification.success(value)
  else notification.error(value)
  message.value = ''
})

const profileForm = reactive({
  username: '',
  avatar_url: '',
  phone: '',
  company: '',
  preferred_language: 'zh-CN',
  ui_theme: 'system'
})

const passwordForm = reactive({
  old_password: '',
  new_password: '',
  confirm_password: ''
})

const notifySettings = reactive({
  enabled: false,
  threshold: '',
  call_anomaly: true,
  recharge: true,
  model_price: true,
  maintenance: true
})

const securitySettings = reactive({
  api_security_notify_enabled: true
})

const notifyForm = reactive({
  email: '',
  code: ''
})

const emailBindingForm = reactive({
  email: '',
  verify_code: '',
  password: ''
})

const totpForm = reactive({
  password: '',
  email_code: '',
  totp_code: ''
})

const displayEmail = computed(() => {
  const email = user.value?.email?.trim() || ''
  if (!email) {
    return ''
  }
  if (email.endsWith('.invalid') && user.value?.email_bound === false) {
    return ''
  }
  return email
})

const displayName = computed(() => user.value?.username?.trim() || displayEmail.value || '用户')
const avatarInitial = computed(() => displayName.value.slice(0, 1).toUpperCase() || 'U')
const showTotp = computed(() => totp.value?.feature_enabled === true)
const notifyEmails = computed(() => user.value?.balance_notify_extra_emails || [])
const rawLoginRecords = computed(() => user.value?.login_records || [])
const loginRecords = computed<UserLoginRecord[]>(() => {
  const records = rawLoginRecords.value
  const current = user.value
  if (records.length || !current?.last_login_at) {
    return records
  }
  return [
    {
      id: 0,
      user_id: current.id,
      login_at: current.last_login_at,
      device: '',
      region: '',
      ip_address: '',
      user_agent: '',
      status: 'success',
      created_at: current.last_login_at
    }
  ]
})

const dialogTitle = computed(() => {
  const titles: Record<ProfileDialog, string> = {
    profile: '修改基础资料',
    password: '修改登录密码',
    security: '修改安全提醒',
    notify: '修改通知偏好',
    'email-binding': '管理邮箱登录',
    totp: totpAction.value === 'disable' ? '关闭两步验证' : '开启两步验证',
    agreement: '确认合规协议'
  }
  return activeDialog.value ? titles[activeDialog.value] : ''
})

const profileRows = computed(() => {
  const current = user.value
  if (!current) {
    return []
  }
  const rows: Array<{ label: string; value: string }> = [
    { label: '昵称', value: displayName.value },
    { label: '默认语言', value: languageLabel(current.preferred_language) },
    { label: '界面主题', value: themeLabel(current.ui_theme) }
  ]
  if (displayEmail.value) {
    rows.splice(1, 0, { label: '邮箱', value: displayEmail.value })
  }
  rows.push({ label: '手机号码', value: current.phone?.trim() || '未设置' })
  rows.push({ label: '公司', value: current.company?.trim() || '未设置' })
  return rows
})

const notificationRows = computed(() => [
  {
    label: '余额不足通知',
    detail: notifySettings.enabled
      ? `已开启${notifySettings.threshold ? `，阈值 ${notifySettings.threshold}` : ''}`
      : '已关闭',
    enabled: notifySettings.enabled
  },
  { label: '调用异常提醒', detail: notifySettings.call_anomaly ? '已开启' : '已关闭', enabled: notifySettings.call_anomaly },
  { label: '充值通知', detail: notifySettings.recharge ? '已开启' : '已关闭', enabled: notifySettings.recharge },
  { label: '模型价格变更通知', detail: notifySettings.model_price ? '已开启' : '已关闭', enabled: notifySettings.model_price },
  { label: '系统维护通知', detail: notifySettings.maintenance ? '已开启' : '已关闭', enabled: notifySettings.maintenance }
])

const agreementTargetRow = computed(() => {
  if (!agreementTarget.value) {
    return null
  }
  return complianceRows.value.find((item) => item.key === agreementTarget.value) || null
})

const loginDevices = computed(() => {
  const seen = new Set<string>()
  return loginRecords.value
    .map((record) => ({
      key: `${record.device || '未知设备'}-${record.ip_address || ''}`,
      device: record.device || '未知设备',
      meta: [record.region, record.ip_address].filter(Boolean).join(' / '),
      at: record.login_at
    }))
    .filter((item) => {
      if (seen.has(item.key)) {
        return false
      }
      seen.add(item.key)
      return true
    })
    .slice(0, 3)
})

const securityMeter = computed(() => {
  const checks = [
    { done: Boolean(displayEmail.value || emailBindingBound.value), label: '邮箱登录' },
    { done: Boolean(totp.value?.enabled), label: '两步验证' },
    { done: providerRows.value.some((item) => item.bound), label: '第三方绑定' },
    { done: Boolean(user.value?.api_security_notify_enabled), label: 'API 安全提醒' }
  ]
  const done = checks.filter((item) => item.done).length
  return {
    percent: Math.round((done / checks.length) * 100),
    label: done >= 3 ? '高' : done >= 2 ? '中' : '低',
    pending: checks.filter((item) => !item.done).map((item) => item.label)
  }
})

const complianceRows = computed<Array<{ key: AgreementDocument; title: string; confirmed_at: string | null }>>(() => [
  { key: 'terms', title: '服务条款', confirmed_at: user.value?.terms_confirmed_at || null },
  { key: 'privacy', title: '隐私政策', confirmed_at: user.value?.privacy_confirmed_at || null },
  { key: 'platform_spec', title: '平台使用规范', confirmed_at: user.value?.platform_spec_confirmed_at || null }
])

const accountRows = computed(() => {
  const current = user.value
  if (!current) {
    return []
  }
  const rows: Array<{ label: string; value: string; tone?: string }> = [
    { label: '用户 ID', value: String(current.id) },
    { label: '账户状态', value: statusLabel(current.status), tone: statusTone(current.status) },
    { label: '余额', value: money(current.balance) },
    { label: '资金钱包余额', value: money(Number(walletSummary.value?.cash_wallet.available || 0)) }
  ]
  if (displayEmail.value) {
    rows.splice(1, 0, { label: '邮箱', value: displayEmail.value })
  }
  if (current.phone) {
    rows.push({ label: '手机号码', value: current.phone })
  }
  if (current.company) {
    rows.push({ label: '公司', value: current.company })
  }
  if (current.ui_theme) {
    rows.push({ label: '界面主题', value: themeLabel(current.ui_theme) })
  }
  if (current.created_at) {
    rows.push({ label: '注册时间', value: dateTime(current.created_at) })
  }
  if (current.last_active_at) {
    rows.push({ label: '最近活跃', value: dateTime(current.last_active_at) })
  }
  if (current.last_login_at) {
    rows.push({ label: '最近登录', value: dateTime(current.last_login_at) })
  }
  if (current.last_used_at) {
    rows.push({ label: '最近调用', value: dateTime(current.last_used_at) })
  }
  return rows
})

const sourceHints = computed(() => {
  const current = user.value
  if (!current) {
    return []
  }
  const hints: string[] = []
  const avatarSource = normalizeSource(current.profile_sources?.avatar ?? current.avatar_source)
  const usernameSource = normalizeSource(
    current.profile_sources?.username ??
      current.profile_sources?.display_name ??
      current.profile_sources?.nickname ??
      current.username_source ??
      current.display_name_source ??
      current.nickname_source
  )
  if (avatarSource) {
    hints.push(`头像来自 ${avatarSource}`)
  }
  if (usernameSource) {
    hints.push(`昵称来自 ${usernameSource}`)
  }
  return hints
})

const providerRows = computed(() => {
  const providers: BindableAuthProvider[] = ['linuxdo', 'dingtalk', 'oidc', 'wechat']
  return providers
    .map((provider) => {
      const details = bindingDetails(provider)
      const bound = bindingBound(provider)
      const canBind = !bound && Boolean(details?.can_bind && details.bind_start_path)
      const canUnbind = bound && Boolean(details?.can_unbind)
      return {
        provider,
        label: providerLabel(provider),
        bound,
        canBind,
        canUnbind,
        details
      }
    })
    .filter((item) => item.bound || item.canBind || item.canUnbind)
})

const emailBindingDetails = computed(() => bindingDetails('email'))
const emailBindingBound = computed(() => bindingBound('email'))

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [profile, summary, status] = await Promise.all([
      userApi.profile(),
      financeApi.getWalletSummary(),
      userApi.totpStatus().catch(() => null)
    ])
    applyUser(profile, true)
    walletSummary.value = summary
    totp.value = status
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    loading.value = false
  }
}

function applyUser(next: User, resetForms = false) {
  user.value = next
  auth.setAuth(next)
  if (!resetForms) {
    return
  }
  profileForm.username = next.username || ''
  profileForm.avatar_url = next.avatar_url || ''
  profileForm.phone = next.phone || ''
  profileForm.company = next.company || ''
  profileForm.preferred_language = next.preferred_language || 'zh-CN'
  profileForm.ui_theme = next.ui_theme || 'system'
  notifySettings.enabled = Boolean(next.balance_notify_enabled)
  notifySettings.threshold = next.balance_notify_threshold == null ? '' : String(next.balance_notify_threshold)
  notifySettings.call_anomaly = next.call_anomaly_notify_enabled !== false
  notifySettings.recharge = next.recharge_notify_enabled !== false
  notifySettings.model_price = next.model_price_notify_enabled !== false
  notifySettings.maintenance = next.system_maintenance_notify_enabled !== false
  securitySettings.api_security_notify_enabled = next.api_security_notify_enabled !== false
  if (displayEmail.value) {
    emailBindingForm.email = displayEmail.value
  }
  avatarFileName.value = ''
  avatarError.value = ''
}

function openDialog(dialog: ProfileDialog) {
  activeDialog.value = dialog
}

function closeDialog() {
  if (activeDialog.value === 'totp') {
    resetTotpFlow()
    totpAction.value = null
  }
  if (user.value) {
    applyUser(user.value, true)
  }
  activeDialog.value = null
  agreementTarget.value = null
  emailBindingOpen.value = false
}

async function saveProfile() {
  profileSaving.value = true
  message.value = ''
  try {
    const updated = await userApi.updateProfile({
      username: profileForm.username.trim(),
      avatar_url: profileForm.avatar_url.trim(),
      phone: profileForm.phone.trim(),
      company: profileForm.company.trim(),
      preferred_language: profileForm.preferred_language,
      ui_theme: profileForm.ui_theme
    })
    applyUser(updated, true)
    closeDialog()
    message.value = '资料已更新'
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    profileSaving.value = false
  }
}

async function saveSecuritySettings() {
  securitySaving.value = true
  message.value = ''
  try {
    const updated = await userApi.updateProfile({
      api_security_notify_enabled: securitySettings.api_security_notify_enabled
    })
    applyUser(updated, true)
    closeDialog()
    message.value = '安全设置已保存'
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    securitySaving.value = false
  }
}

function chooseAvatar() {
  avatarFileInput.value?.click()
}

function clearAvatar() {
  profileForm.avatar_url = ''
  avatarFileName.value = ''
  avatarError.value = ''
  if (avatarFileInput.value) {
    avatarFileInput.value.value = ''
  }
}

async function onAvatarFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) {
    return
  }

  avatarError.value = ''
  if (!file.type.startsWith('image/') || file.type === 'image/svg+xml') {
    avatarError.value = '请选择 JPG、PNG、GIF 或 WebP 图片'
    input.value = ''
    return
  }
  if (file.size > maxAvatarFileBytes) {
    avatarError.value = '头像文件不能超过 5MB'
    input.value = ''
    return
  }

  avatarReading.value = true
  try {
    profileForm.avatar_url = await compressAvatarFile(file)
    avatarFileName.value = file.name
  } catch {
    avatarError.value = '头像处理失败，请换一张图片'
  } finally {
    avatarReading.value = false
    input.value = ''
  }
}

function avatarPayloadBytes(dataUrl: string) {
  const encoded = dataUrl.split(',')[1] || ''
  const padding = encoded.endsWith('==') ? 2 : encoded.endsWith('=') ? 1 : 0
  return Math.floor((encoded.length * 3) / 4) - padding
}

function loadAvatarImage(file: File) {
  return new Promise<HTMLImageElement>((resolve, reject) => {
    const image = new Image()
    const objectUrl = URL.createObjectURL(file)
    image.onload = () => {
      URL.revokeObjectURL(objectUrl)
      resolve(image)
    }
    image.onerror = () => {
      URL.revokeObjectURL(objectUrl)
      reject(new Error('avatar image load failed'))
    }
    image.src = objectUrl
  })
}

async function compressAvatarFile(file: File) {
  const image = await loadAvatarImage(file)
  const sourceWidth = image.naturalWidth || image.width
  const sourceHeight = image.naturalHeight || image.height
  if (!sourceWidth || !sourceHeight) {
    throw new Error('invalid avatar size')
  }

  const canvas = document.createElement('canvas')
  const context = canvas.getContext('2d')
  if (!context) {
    throw new Error('avatar canvas unavailable')
  }

  const scales = [1, 0.86, 0.72, 0.58, 0.44, 0.32]
  const qualities = [0.88, 0.8, 0.72, 0.64, 0.56, 0.48, 0.4]
  const baseScale = Math.min(1, avatarCanvasMaxSide / Math.max(sourceWidth, sourceHeight))

  for (const scale of scales) {
    const width = Math.max(1, Math.round(sourceWidth * baseScale * scale))
    const height = Math.max(1, Math.round(sourceHeight * baseScale * scale))
    canvas.width = width
    canvas.height = height
    context.fillStyle = '#ffffff'
    context.fillRect(0, 0, width, height)
    context.drawImage(image, 0, 0, width, height)

    for (const quality of qualities) {
      const dataUrl = canvas.toDataURL('image/jpeg', quality)
      if (avatarPayloadBytes(dataUrl) <= maxAvatarPayloadBytes) {
        return dataUrl
      }
    }
  }

  throw new Error('avatar payload too large')
}

async function savePassword() {
  if (passwordForm.new_password !== passwordForm.confirm_password) {
    message.value = '两次输入的新密码不一致'
    return
  }
  passwordSaving.value = true
  message.value = ''
  try {
    await userApi.changePassword({
      old_password: passwordForm.old_password,
      new_password: passwordForm.new_password
    })
    passwordForm.old_password = ''
    passwordForm.new_password = ''
    passwordForm.confirm_password = ''
    closeDialog()
    message.value = '密码已更新'
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    passwordSaving.value = false
  }
}

async function saveNotifySettings() {
  notifySaving.value = true
  message.value = ''
  try {
    const updated = await userApi.updateProfile({
      balance_notify_enabled: notifySettings.enabled,
      balance_notify_threshold: notifySettings.threshold.trim() ? Number(notifySettings.threshold) : null,
      call_anomaly_notify_enabled: notifySettings.call_anomaly,
      recharge_notify_enabled: notifySettings.recharge,
      model_price_notify_enabled: notifySettings.model_price,
      system_maintenance_notify_enabled: notifySettings.maintenance
    })
    applyUser(updated, true)
    closeDialog()
    message.value = '通知偏好已保存'
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    notifySaving.value = false
  }
}

async function confirmAgreement(document: string) {
  if (document !== 'terms' && document !== 'privacy' && document !== 'platform_spec') {
    return
  }
  agreementSaving.value = document
  message.value = ''
  try {
    const updated = await userApi.confirmAgreement(document)
    applyUser(updated, true)
    closeDialog()
    message.value = '确认时间已更新'
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    agreementSaving.value = ''
  }
}

function openAgreementDialog(document: AgreementDocument) {
  agreementTarget.value = document
  activeDialog.value = 'agreement'
}

async function sendNotifyCode() {
  notifySending.value = true
  message.value = ''
  try {
    await userApi.sendNotifyEmailCode(notifyForm.email.trim())
    message.value = '验证码已发送'
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    notifySending.value = false
  }
}

async function verifyNotify() {
  notifyVerifying.value = true
  message.value = ''
  try {
    const updated = await userApi.verifyNotifyEmail(notifyForm.email.trim(), notifyForm.code.trim())
    applyUser(updated, true)
    notifyForm.email = ''
    notifyForm.code = ''
    message.value = '通知邮箱已验证'
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    notifyVerifying.value = false
  }
}

async function toggleNotifyEmail(entry: NotifyEmailEntry) {
  message.value = ''
  try {
    const updated = await userApi.toggleNotifyEmail(entry.email, !entry.disabled)
    applyUser(updated, true)
  } catch (err) {
    message.value = errorMessage(err)
  }
}

async function removeNotifyEmail(entry: NotifyEmailEntry) {
  notifyEmailDeleteTarget.value = entry
}

async function confirmRemoveNotifyEmail() {
  if (!notifyEmailDeleteTarget.value) return
  const entry = notifyEmailDeleteTarget.value
  message.value = ''
  try {
    const updated = await userApi.removeNotifyEmail(entry.email)
    applyUser(updated, true)
    notifyEmailDeleteTarget.value = null
    message.value = '通知邮箱已移除'
  } catch (err) {
    message.value = errorMessage(err)
  }
}

async function openTotp(action: TotpAction) {
  resetTotpFlow()
  totpAction.value = action
  totpStep.value = 'verify'
  activeDialog.value = 'totp'
  await loadTotpMethod()
}

function closeTotp() {
  resetTotpFlow()
  totpAction.value = null
  activeDialog.value = null
}

function resetTotpFlow() {
  totpForm.password = ''
  totpForm.email_code = ''
  totpForm.totp_code = ''
  totpSetup.value = null
  totpStep.value = 'verify'
}

async function loadTotpMethod() {
  totpMethodLoading.value = true
  try {
    const method = await userApi.totpVerificationMethod()
    totpMethod.value = method.method
  } catch (err) {
    message.value = errorMessage(err)
    totpAction.value = null
  } finally {
    totpMethodLoading.value = false
  }
}

function totpVerificationPayload() {
  return totpMethod.value === 'email'
    ? { email_code: totpForm.email_code.trim() }
    : { password: totpForm.password }
}

async function sendTotpCode() {
  totpCodeSending.value = true
  message.value = ''
  try {
    await userApi.sendTotpVerifyCode()
    message.value = '验证码已发送'
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    totpCodeSending.value = false
  }
}

async function submitTotpVerification() {
  if (!totpAction.value) {
    return
  }
  totpBusy.value = true
  message.value = ''
  try {
    if (totpAction.value === 'setup') {
      totpSetup.value = await userApi.initiateTotpSetup(totpVerificationPayload())
      totpStep.value = 'secret'
    } else {
      await userApi.disableTotp(totpVerificationPayload())
      totp.value = await userApi.totpStatus().catch(() => null)
      closeTotp()
      message.value = '两步验证已关闭'
    }
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    totpBusy.value = false
  }
}

async function enableTotp() {
  if (!totpSetup.value) {
    return
  }
  totpBusy.value = true
  message.value = ''
  try {
    await userApi.enableTotp({
      totp_code: totpForm.totp_code.trim(),
      setup_token: totpSetup.value.setup_token
    })
    totp.value = await userApi.totpStatus().catch(() => null)
    closeTotp()
    message.value = '两步验证已开启'
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    totpBusy.value = false
  }
}

async function sendEmailBindingCode() {
  emailBindingSending.value = true
  message.value = ''
  try {
    await userApi.sendEmailBindingCode(emailBindingForm.email.trim())
    message.value = '验证码已发送'
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    emailBindingSending.value = false
  }
}

async function bindEmailIdentity() {
  emailBindingSaving.value = true
  message.value = ''
  try {
    const updated = await userApi.bindEmailIdentity({
      email: emailBindingForm.email.trim(),
      verify_code: emailBindingForm.verify_code.trim(),
      password: emailBindingForm.password
    })
    applyUser(updated, true)
    emailBindingForm.verify_code = ''
    emailBindingForm.password = ''
    emailBindingOpen.value = false
    closeDialog()
    message.value = emailBindingBound.value ? '邮箱登录方式已更新' : '邮箱登录方式已绑定'
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    emailBindingSaving.value = false
  }
}

async function startBinding(provider: BindableAuthProvider) {
  bindingStarting.value = provider
  message.value = ''
  try {
    await userApi.startIdentityBinding(provider, route.fullPath || '/profile')
  } catch (err) {
    message.value = errorMessage(err)
    bindingStarting.value = null
  }
}

async function unbindBinding(provider: BindableAuthProvider) {
  unbindTarget.value = provider
}

async function confirmUnbindBinding() {
  if (!unbindTarget.value) return
  const provider = unbindTarget.value
  bindingUnbinding.value = provider
  message.value = ''
  try {
    const updated = await userApi.unbindAuthIdentity(provider)
    applyUser(updated, true)
    unbindTarget.value = null
    message.value = `${providerLabel(provider)} 已解绑`
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    bindingUnbinding.value = null
  }
}

async function copyText(value?: string) {
  if (!value) {
    return
  }
  await navigator.clipboard.writeText(value)
  message.value = '已复制'
}

function bindingDetails(provider: UserAuthProvider): UserAuthBindingStatus | null {
  const current = user.value
  const details = current?.auth_bindings?.[provider] ?? current?.identity_bindings?.[provider] ?? current?.identities?.[provider]
  return details || null
}

function bindingBound(provider: UserAuthProvider): boolean {
  const current = user.value
  if (!current) {
    return false
  }
  const direct = directBindingFlag(current, provider)
  if (typeof direct === 'boolean') {
    return direct
  }
  return Boolean(bindingDetails(provider)?.bound)
}

function directBindingFlag(current: User, provider: UserAuthProvider) {
  switch (provider) {
    case 'email':
      return current.email_bound
    case 'linuxdo':
      return current.linuxdo_bound
    case 'oidc':
      return current.oidc_bound
    case 'wechat':
      return current.wechat_bound
    case 'dingtalk':
      return current.dingtalk_bound
    default:
      return undefined
  }
}

function normalizeSource(raw?: string | UserProfileSourceContext | null) {
  const provider = typeof raw === 'string' ? raw : raw?.provider || raw?.source || ''
  return provider ? providerLabel(provider) : ''
}

function providerLabel(provider: string) {
  const labels: Record<string, string> = {
    email: '邮箱',
    linuxdo: 'LinuxDo',
    dingtalk: '钉钉',
    oidc: 'OIDC',
    wechat: '微信'
  }
  return labels[provider.toLowerCase()] || provider
}

function statusLabel(value?: string | null) {
  const labels: Record<string, string> = {
    active: '正常',
    inactive: '停用',
    disabled: '禁用'
  }
  return labels[String(value || '').toLowerCase()] || value || '未知'
}

function statusTone(value?: string | null) {
  const normalized = String(value || '').toLowerCase()
  if (normalized === 'active') {
    return 'ok'
  }
  if (normalized === 'disabled' || normalized === 'inactive') {
    return 'bad'
  }
  return 'neutral'
}

function languageLabel(value?: string | null) {
  const labels: Record<string, string> = {
    'zh-CN': '简体中文',
    'en-US': 'English'
  }
  return labels[value || ''] || value || '简体中文'
}

function themeLabel(value?: string | null) {
  const labels: Record<string, string> = {
    system: '跟随系统',
    light: '浅色',
    dark: '深色'
  }
  return labels[value || ''] || value || '跟随系统'
}

function optionalDateTime(value?: string | null) {
  return value ? dateTime(value) : '未确认'
}

function loginStatusLabel(value?: string | null) {
  const normalized = String(value || '').toLowerCase()
  if (normalized === 'success') {
    return '成功'
  }
  if (normalized === 'failed' || normalized === 'failure') {
    return '失败'
  }
  return value || '未知'
}

function loginStatusTone(value?: string | null) {
  return String(value || '').toLowerCase() === 'success' ? 'ok' : 'bad'
}

function formatTotpTime(value?: number | null) {
  if (!value) {
    return ''
  }
  return new Date(value * 1000).toLocaleString()
}

onMounted(load)
</script>

<template>
  <UserShell>
    <template #topbar-actions>
      <button class="iconRefresh" title="刷新" aria-label="刷新" :disabled="loading" @click="load">
        <AppIcon name="refresh" />
      </button>
    </template>
    <div class="profilePage">
      <Panel v-if="loading && !user">
        <StateBlock type="loading" title="正在加载个人资料" />
      </Panel>
      <Panel v-else-if="error">
        <StateBlock type="error" :message="error" @retry="load" />
      </Panel>

      <template v-else-if="user">
        <div class="profileGrid">
          <div class="profileColumn">
            <Panel title="账户信息">
              <div class="accountHero">
                <img v-if="user.avatar_url" class="avatar bigAvatar" :src="user.avatar_url" alt="avatar" />
                <div v-else class="avatar bigAvatar initials">{{ avatarInitial }}</div>
                <div class="accountIntro">
                  <h2>{{ displayName }}</h2>
                  <p v-if="displayEmail">{{ displayEmail }}</p>
                  <div class="chipLine">
                    <StatusBadge :value="user.status" />
                    <span>{{ user.role === 'admin' ? '管理员' : '用户' }}</span>
                    <span>余额 {{ money(user.balance) }}</span>
                  </div>
                </div>
              </div>
              <div class="infoList">
                <div v-for="row in accountRows" :key="row.label" class="infoRow">
                  <span>{{ row.label }}</span>
                  <strong :class="row.tone">{{ row.value }}</strong>
                </div>
              </div>
              <div v-if="sourceHints.length" class="sourceHints">
                <span v-for="hint in sourceHints" :key="hint">{{ hint }}</span>
              </div>
            </Panel>

            <Panel title="基础资料">
              <template #actions>
                <button class="secondary compactButton" type="button" @click="openDialog('profile')">
                  <AppIcon name="edit" />
                  修改
                </button>
              </template>
              <div class="infoList compactInfoList">
                <div v-for="row in profileRows" :key="row.label" class="infoRow">
                  <span>{{ row.label }}</span>
                  <strong>{{ row.value }}</strong>
                </div>
              </div>
            </Panel>

            <Panel title="登录方式与第三方绑定">
              <div class="bindingList">
                <div v-if="displayEmail || emailBindingDetails" class="bindingRow">
                  <span class="providerMark email">E</span>
                  <div class="bindingMeta">
                    <strong>邮箱登录</strong>
                    <p v-if="displayEmail">{{ displayEmail }}</p>
                    <p v-if="emailBindingDetails?.subject_hint">{{ emailBindingDetails.subject_hint }}</p>
                  </div>
                  <StatusBadge :value="emailBindingBound ? 'active' : 'inactive'" />
                  <button class="secondary compactButton" type="button" @click="openDialog('email-binding')">
                    管理
                  </button>
                </div>

                <div v-for="item in providerRows" :key="item.provider" class="bindingRow">
                  <span class="providerMark">{{ item.label.slice(0, 1) }}</span>
                  <div class="bindingMeta">
                    <strong>{{ item.label }}</strong>
                    <p v-if="item.details?.display_name">{{ item.details.display_name }}</p>
                    <p v-if="item.details?.subject_hint">{{ item.details.subject_hint }}</p>
                    <p v-if="item.details?.note">{{ item.details.note }}</p>
                  </div>
                  <StatusBadge :value="item.bound ? 'active' : 'inactive'" />
                  <button
                    v-if="item.canBind"
                    class="primary compactButton"
                    type="button"
                    :disabled="bindingStarting === item.provider"
                    @click="startBinding(item.provider)"
                  >
                    {{ bindingStarting === item.provider ? '跳转中' : '绑定' }}
                  </button>
                  <button
                    v-if="item.canUnbind"
                    class="secondary compactButton"
                    type="button"
                    :disabled="bindingUnbinding === item.provider"
                    @click="unbindBinding(item.provider)"
                  >
                    {{ bindingUnbinding === item.provider ? '解绑中' : '解绑' }}
                  </button>
                </div>

                <StateBlock v-if="!providerRows.length && !displayEmail && !emailBindingDetails" title="暂无可管理的登录方式" />
              </div>
            </Panel>
          </div>

          <div class="profileColumn">
            <Panel title="安全设置">
              <div class="securityMeter">
                <div>
                  <span>安全等级</span>
                  <strong>{{ securityMeter.label }}</strong>
                </div>
                <div class="meterTrack">
                  <span :style="{ width: `${securityMeter.percent}%` }"></span>
                </div>
                <p v-if="securityMeter.pending.length">建议完善：{{ securityMeter.pending.join('、') }}</p>
              </div>

              <div class="settingList">
                <div class="settingRow">
                  <span class="securityIcon"><AppIcon name="key" /></span>
                  <div>
                    <strong>登录密码</strong>
                    <p>用于邮箱登录与敏感操作验证</p>
                  </div>
                  <StatusBadge value="active" />
                  <button class="secondary compactButton" type="button" @click="openDialog('password')">修改</button>
                </div>

                <div class="settingRow">
                  <span class="securityIcon"><AppIcon name="bell" /></span>
                  <div>
                    <strong>API 安全提醒</strong>
                    <p>{{ securitySettings.api_security_notify_enabled ? '登录后发送安全提醒邮件' : '已关闭登录安全邮件' }}</p>
                  </div>
                  <StatusBadge :value="securitySettings.api_security_notify_enabled ? 'active' : 'inactive'" />
                  <button class="secondary compactButton" type="button" @click="openDialog('security')">修改</button>
                </div>
              </div>

              <div v-if="showTotp" class="securityRow">
                <span class="securityIcon"><AppIcon name="shield" /></span>
                <div>
                  <strong>两步验证</strong>
                  <p v-if="totp?.enabled && totp.enabled_at">已开启于 {{ formatTotpTime(totp.enabled_at) }}</p>
                  <p v-else>{{ totp?.enabled ? '已开启' : '未开启' }}</p>
                </div>
                <button v-if="!totp?.enabled" class="primary compactButton" type="button" @click="openTotp('setup')">开启</button>
                <button v-else class="secondary compactButton" type="button" @click="openTotp('disable')">关闭</button>
              </div>

              <div class="loginDeviceBlock">
                <div class="sectionHead">
                  <strong>登录设备</strong>
                  <span>{{ loginDevices.length }} 台近期设备</span>
                </div>
                <div v-if="loginDevices.length" class="deviceList">
                  <div v-for="item in loginDevices" :key="item.key" class="deviceRow">
                    <span class="securityIcon"><AppIcon name="shield" /></span>
                    <div>
                      <strong>{{ item.device }}</strong>
                      <p>{{ item.meta || '未提供位置/IP' }} · {{ dateTime(item.at) }}</p>
                    </div>
                  </div>
                </div>
                <StateBlock v-else title="暂无登录设备记录" />
              </div>
            </Panel>

            <Panel title="通知偏好">
              <template #actions>
                <button class="secondary compactButton" type="button" @click="openDialog('notify')">
                  <AppIcon name="edit" />
                  修改
                </button>
              </template>
              <div class="settingList">
                <div v-for="item in notificationRows" :key="item.label" class="settingRow">
                  <span class="securityIcon"><AppIcon name="bell" /></span>
                  <div>
                    <strong>{{ item.label }}</strong>
                    <p>{{ item.detail }}</p>
                  </div>
                  <StatusBadge :value="item.enabled ? 'active' : 'inactive'" />
                </div>
                <div class="settingRow">
                  <span class="securityIcon"><AppIcon name="user" /></span>
                  <div>
                    <strong>额外通知邮箱</strong>
                    <p>{{ notifyEmails.length ? `${notifyEmails.length} 个邮箱` : '未添加额外邮箱' }}</p>
                  </div>
                  <button class="secondary compactButton" type="button" @click="openDialog('notify')">管理</button>
                </div>
              </div>
            </Panel>

            <Panel title="合规确认">
              <div class="complianceList">
                <div v-for="item in complianceRows" :key="item.key" class="complianceRow">
                  <span class="securityIcon"><AppIcon name="book" /></span>
                  <div>
                    <strong>{{ item.title }}</strong>
                    <p>最近确认时间：{{ optionalDateTime(item.confirmed_at) }}</p>
                  </div>
                  <button
                    class="secondary compactButton"
                    type="button"
                    :disabled="agreementSaving === item.key"
                    @click="openAgreementDialog(item.key)"
                  >
                    {{ agreementSaving === item.key ? '确认中' : '确认' }}
                  </button>
                </div>
              </div>
            </Panel>

            <Panel title="最近登录记录">
              <div v-if="loginRecords.length" class="loginTableWrap">
                <table class="loginTable">
                  <thead>
                    <tr>
                      <th>时间</th>
                      <th>设备</th>
                      <th>地区/IP</th>
                      <th>状态</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="record in loginRecords" :key="record.id">
                      <td>{{ dateTime(record.login_at) }}</td>
                      <td>{{ record.device || '未知设备' }}</td>
                      <td>{{ [record.region, record.ip_address].filter(Boolean).join(' / ') || '未提供' }}</td>
                      <td><strong :class="loginStatusTone(record.status)">{{ loginStatusLabel(record.status) }}</strong></td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <StateBlock v-else title="暂无登录记录" />
            </Panel>
          </div>
        </div>

      </template>

      <BaseDialog
        :open="!!activeDialog"
        :title="dialogTitle"
        size="lg"
        :busy="dialogBusy"
        @close="closeDialog"
      >

            <form v-if="activeDialog === 'profile'" class="modalBody formGrid" @submit.prevent="saveProfile">
              <label>
                <span class="fieldLabel">昵称</span>
                <input v-model="profileForm.username" class="input" autocomplete="nickname" />
              </label>
              <label v-if="displayEmail">
                <span class="fieldLabel">邮箱</span>
                <input class="input" :value="displayEmail" readonly />
              </label>
              <label>
                <span class="fieldLabel">手机号码</span>
                <input v-model="profileForm.phone" class="input" autocomplete="tel" />
              </label>
              <label>
                <span class="fieldLabel">公司</span>
                <input v-model="profileForm.company" class="input" autocomplete="organization" />
              </label>
              <label>
                <span class="fieldLabel">默认语言</span>
                <select v-model="profileForm.preferred_language" class="input">
                  <option value="zh-CN">简体中文</option>
                  <option value="en-US">English</option>
                </select>
              </label>
              <label>
                <span class="fieldLabel">界面主题</span>
                <select v-model="profileForm.ui_theme" class="input">
                  <option value="system">跟随系统</option>
                  <option value="light">浅色</option>
                  <option value="dark">深色</option>
                </select>
              </label>
              <div class="avatarField">
                <span class="fieldLabel">头像</span>
                <div class="avatarUpload">
                  <button class="avatarPreview" type="button" :disabled="avatarReading" @click="chooseAvatar">
                    <img v-if="profileForm.avatar_url" :src="profileForm.avatar_url" alt="avatar preview" />
                    <span v-else>{{ avatarInitial }}</span>
                  </button>
                  <div class="avatarUploadMeta">
                    <div class="buttonRow avatarActions">
                      <button class="secondary" type="button" :disabled="avatarReading" @click="chooseAvatar">
                        <AppIcon name="edit" />
                        {{ profileForm.avatar_url ? '更换头像' : '上传头像' }}
                      </button>
                      <button class="secondary" type="button" :disabled="avatarReading || !profileForm.avatar_url" @click="clearAvatar">
                        <AppIcon name="trash" />
                        移除
                      </button>
                    </div>
                    <p v-if="avatarReading" class="hint">正在处理头像...</p>
                    <p v-else-if="avatarFileName" class="hint">{{ avatarFileName }}</p>
                    <p v-if="avatarError" class="avatarError">{{ avatarError }}</p>
                  </div>
                  <input
                    ref="avatarFileInput"
                    class="avatarFileInput"
                    type="file"
                    accept="image/png,image/jpeg,image/gif,image/webp"
                    @change="onAvatarFileChange"
                  />
                </div>
              </div>
              <div class="modalActions">
                <button class="secondary" type="button" @click="closeDialog">取消</button>
                <button class="primary" :disabled="profileSaving">{{ profileSaving ? '保存中...' : '保存修改' }}</button>
              </div>
            </form>

            <form v-else-if="activeDialog === 'password'" class="modalBody formGrid" @submit.prevent="savePassword">
              <label>
                <span class="fieldLabel">当前密码</span>
                <input v-model="passwordForm.old_password" class="input" type="password" autocomplete="current-password" required />
              </label>
              <label>
                <span class="fieldLabel">新密码</span>
                <input v-model="passwordForm.new_password" class="input" type="password" autocomplete="new-password" required />
              </label>
              <label>
                <span class="fieldLabel">确认新密码</span>
                <input v-model="passwordForm.confirm_password" class="input" type="password" autocomplete="new-password" required />
              </label>
              <div class="modalActions">
                <button class="secondary" type="button" @click="closeDialog">取消</button>
                <button class="primary" :disabled="passwordSaving">{{ passwordSaving ? '保存中...' : '更新密码' }}</button>
              </div>
            </form>

            <form v-else-if="activeDialog === 'security'" class="modalBody formGrid" @submit.prevent="saveSecuritySettings">
              <label class="switchRow inlineSwitch">
                <span>
                  <strong>API 安全提醒</strong>
                  <small>每次成功登录后，通过邮箱告知登录时间、设备、IP 和地区</small>
                </span>
                <input v-model="securitySettings.api_security_notify_enabled" type="checkbox" />
              </label>
              <div class="modalActions">
                <button class="secondary" type="button" @click="closeDialog">取消</button>
                <button class="primary" :disabled="securitySaving">{{ securitySaving ? '保存中...' : '保存安全提醒' }}</button>
              </div>
            </form>

            <div v-else-if="activeDialog === 'notify'" class="modalBody">
              <form class="formGrid" @submit.prevent="saveNotifySettings">
                <label class="switchRow inlineSwitch">
                  <span>
                    <strong>余额不足通知</strong>
                    <small>根据账户余额阈值发送提醒</small>
                  </span>
                  <input v-model="notifySettings.enabled" type="checkbox" />
                </label>
                <label v-if="notifySettings.enabled">
                  <span class="fieldLabel">通知阈值</span>
                  <input v-model="notifySettings.threshold" class="input" type="number" min="0" step="0.01" />
                </label>
                <label class="switchRow inlineSwitch">
                  <span>
                    <strong>调用异常提醒</strong>
                    <small>接口调用异常时发送提醒</small>
                  </span>
                  <input v-model="notifySettings.call_anomaly" type="checkbox" />
                </label>
                <label class="switchRow inlineSwitch">
                  <span>
                    <strong>充值通知</strong>
                    <small>余额充值成功后发送通知</small>
                  </span>
                  <input v-model="notifySettings.recharge" type="checkbox" />
                </label>
                <label class="switchRow inlineSwitch">
                  <span>
                    <strong>模型价格变更通知</strong>
                    <small>模型价格策略调整时提醒</small>
                  </span>
                  <input v-model="notifySettings.model_price" type="checkbox" />
                </label>
                <label class="switchRow inlineSwitch">
                  <span>
                    <strong>系统维护通知</strong>
                    <small>维护窗口和平台公告提醒</small>
                  </span>
                  <input v-model="notifySettings.maintenance" type="checkbox" />
                </label>
                <div class="modalActions">
                  <button class="secondary" type="button" @click="closeDialog">取消</button>
                  <button class="primary" :disabled="notifySaving">{{ notifySaving ? '保存中...' : '保存通知偏好' }}</button>
                </div>
              </form>

              <div class="modalDivider" />

              <div v-if="notifyEmails.length" class="emailList">
                <div v-for="entry in notifyEmails" :key="entry.email" class="emailRow">
                  <div>
                    <strong>{{ entry.email }}</strong>
                    <span>{{ entry.disabled ? '已停用' : entry.verified ? '已验证' : '待验证' }}</span>
                  </div>
                  <button class="secondary compactButton" type="button" @click="toggleNotifyEmail(entry)">
                    {{ entry.disabled ? '启用' : '停用' }}
                  </button>
                  <button class="secondary iconOnly" type="button" title="移除" aria-label="移除通知邮箱" @click="removeNotifyEmail(entry)">
                    <AppIcon name="trash" />
                  </button>
                </div>
              </div>

              <form class="formGrid notifyAddForm" @submit.prevent="verifyNotify">
                <input v-model="notifyForm.email" class="input" type="email" placeholder="新增通知邮箱" required />
                <div class="copyBox">
                  <input v-model="notifyForm.code" type="text" inputmode="numeric" maxlength="6" placeholder="验证码" required />
                  <button type="button" :disabled="notifySending || !notifyForm.email" @click="sendNotifyCode">
                    {{ notifySending ? '发送中' : '发送' }}
                  </button>
                </div>
                <button class="primary saveButton" :disabled="notifyVerifying">{{ notifyVerifying ? '验证中...' : '验证邮箱' }}</button>
              </form>
            </div>

            <form v-else-if="activeDialog === 'email-binding'" class="modalBody formGrid" @submit.prevent="bindEmailIdentity">
              <input v-model="emailBindingForm.email" class="input" type="email" placeholder="邮箱" required />
              <div class="copyBox">
                <input v-model="emailBindingForm.verify_code" type="text" inputmode="numeric" maxlength="6" placeholder="验证码" required />
                <button type="button" :disabled="emailBindingSending || !emailBindingForm.email" @click="sendEmailBindingCode">
                  {{ emailBindingSending ? '发送中' : '发送' }}
                </button>
              </div>
              <input v-model="emailBindingForm.password" class="input" type="password" autocomplete="current-password" placeholder="当前密码或新登录密码" required />
              <div class="modalActions">
                <button class="secondary" type="button" @click="closeDialog">取消</button>
                <button class="primary" :disabled="emailBindingSaving">{{ emailBindingSaving ? '保存中...' : '保存邮箱登录' }}</button>
              </div>
            </form>

            <div v-else-if="activeDialog === 'totp'" class="modalBody">
              <StateBlock v-if="totpMethodLoading" type="loading" title="正在准备验证" />
              <template v-else>
                <div v-if="totpStep === 'verify'" class="formGrid">
                  <label v-if="totpMethod === 'password'">
                    <span class="fieldLabel">当前密码</span>
                    <input v-model="totpForm.password" class="input" type="password" autocomplete="current-password" />
                  </label>
                  <label v-else>
                    <span class="fieldLabel">邮箱验证码</span>
                    <div class="copyBox">
                      <input v-model="totpForm.email_code" type="text" inputmode="numeric" maxlength="6" />
                      <button type="button" :disabled="totpCodeSending" @click="sendTotpCode">
                        {{ totpCodeSending ? '发送中' : '发送' }}
                      </button>
                    </div>
                  </label>
                  <div class="modalActions">
                    <button class="secondary" type="button" @click="closeTotp">取消</button>
                    <button class="primary" type="button" :disabled="totpBusy" @click="submitTotpVerification">
                      {{ totpBusy ? '处理中...' : totpAction === 'setup' ? '下一步' : '确认关闭' }}
                    </button>
                  </div>
                </div>

                <div v-else-if="totpStep === 'secret' && totpSetup" class="totpSecret">
                  <p class="hint">请在验证器应用中手动输入密钥。</p>
                  <div class="copyBox">
                    <code>{{ totpSetup.secret }}</code>
                    <button type="button" @click="copyText(totpSetup.secret)">
                      <AppIcon name="copy" />
                      复制
                    </button>
                  </div>
                  <div class="modalActions">
                    <button class="secondary" type="button" @click="closeTotp">取消</button>
                    <button class="primary" type="button" @click="totpStep = 'confirm'">下一步</button>
                  </div>
                </div>

                <div v-else-if="totpStep === 'confirm'" class="formGrid">
                  <label>
                    <span class="fieldLabel">动态验证码</span>
                    <input v-model="totpForm.totp_code" class="input" type="text" inputmode="numeric" maxlength="6" autocomplete="one-time-code" />
                  </label>
                  <div class="modalActions">
                    <button class="secondary" type="button" @click="closeTotp">取消</button>
                    <button class="primary" type="button" :disabled="totpBusy || totpForm.totp_code.length !== 6" @click="enableTotp">
                      {{ totpBusy ? '验证中...' : '开启两步验证' }}
                    </button>
                  </div>
                </div>
              </template>
            </div>

            <div v-else-if="activeDialog === 'agreement' && agreementTargetRow" class="modalBody confirmBody">
              <p>确认已阅读并同意「{{ agreementTargetRow.title }}」？</p>
              <small>确认后会记录当前时间，页面会立即刷新该协议状态。</small>
              <div class="modalActions">
                <button class="secondary" type="button" @click="closeDialog">取消</button>
                <button class="primary" type="button" :disabled="agreementSaving === agreementTargetRow.key" @click="confirmAgreement(agreementTargetRow.key)">
                  {{ agreementSaving === agreementTargetRow.key ? '确认中...' : '确认' }}
                </button>
              </div>
            </div>
      </BaseDialog>

      <ConfirmDialog
        :open="!!notifyEmailDeleteTarget"
        title="移除通知邮箱"
        :message="notifyEmailDeleteTarget ? `确认移除通知邮箱 ${notifyEmailDeleteTarget.email}？移除后该地址将不再接收通知。` : ''"
        confirm-text="移除邮箱"
        tone="danger"
        @confirm="confirmRemoveNotifyEmail"
        @cancel="notifyEmailDeleteTarget = null"
      />

      <ConfirmDialog
        :open="!!unbindTarget"
        title="解绑登录方式"
        :message="unbindTarget ? `确认解绑 ${providerLabel(unbindTarget)}？解绑前请确保仍有其他可用登录方式。` : ''"
        confirm-text="确认解绑"
        tone="danger"
        :busy="!!bindingUnbinding"
        @confirm="confirmUnbindBinding"
        @cancel="unbindTarget = null"
      />
    </div>
  </UserShell>
</template>

<style scoped>
.profilePage {
  display: grid;
  gap: 20px;
}

.iconRefresh {
  width: 44px;
  height: 44px;
  border: 1px solid #d4e2f5;
  border-radius: 8px;
  color: #173866;
  background: rgba(255, 255, 255, .92);
  display: inline-grid;
  place-items: center;
}

.profileGrid {
  display: grid;
  grid-template-columns: minmax(0, 1.08fr) minmax(380px, .92fr);
  gap: 22px;
  align-items: start;
}

.profileColumn {
  display: grid;
  gap: 22px;
}

.accountHero {
  display: grid;
  grid-template-columns: 128px minmax(0, 1fr);
  gap: 22px;
  align-items: center;
  min-height: 154px;
}

.bigAvatar {
  width: 112px;
  height: 112px;
  justify-self: center;
  font-size: 40px;
}

.accountIntro {
  min-width: 0;
}

.accountIntro h2 {
  margin: 0 0 8px;
  color: #071832;
  font-size: 28px;
  line-height: 1.1;
  overflow-wrap: anywhere;
}

.accountIntro p {
  margin: 0 0 14px;
  color: #526b90;
  overflow-wrap: anywhere;
}

.chipLine {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.chipLine span {
  border-radius: 6px;
  padding: 5px 9px;
  color: #0968ff;
  background: #eef5ff;
  white-space: nowrap;
}

.infoList,
.bindingList,
.emailList,
.settingList {
  display: grid;
}

.infoRow,
.bindingRow,
.emailRow,
.settingRow,
.securityRow,
.switchRow {
  min-height: 54px;
  border-top: 1px solid #e8f0fa;
  display: flex;
  align-items: center;
  gap: 12px;
}

.infoRow span {
  color: #526b90;
  flex: 1;
}

.infoRow strong {
  color: #203c66;
  text-align: right;
  overflow-wrap: anywhere;
}

.infoRow strong.ok {
  color: var(--green);
}

.infoRow strong.bad {
  color: var(--red);
}

.sourceHints {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 14px;
}

.sourceHints span {
  border: 1px solid #d7e7f8;
  border-radius: 6px;
  padding: 6px 10px;
  color: #526b90;
  background: #f7fbff;
  font-size: 13px;
}

.profileForm {
  padding-bottom: 2px;
}

.avatarField {
  min-width: 0;
}

.avatarUpload {
  display: grid;
  grid-template-columns: 88px minmax(0, 1fr);
  gap: 16px;
  align-items: center;
  min-height: 112px;
  border: 1px solid #cfdef2;
  border-radius: 8px;
  padding: 14px;
  background: #f8fbff;
}

.avatarPreview {
  width: 76px;
  height: 76px;
  border: 0;
  border-radius: 50%;
  padding: 0;
  overflow: hidden;
  display: grid;
  place-items: center;
  color: var(--blue);
  background: #edf4fb;
  box-shadow: inset 0 0 0 1px #d8e3ef;
}

.avatarPreview:hover {
  box-shadow: inset 0 0 0 2px #9fc4fb, 0 8px 16px rgba(9,103,255,.1);
}

.avatarPreview:disabled {
  cursor: wait;
  opacity: .72;
}

.avatarPreview img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.avatarPreview span {
  font-size: 30px;
  font-weight: 800;
}

.avatarUploadMeta {
  min-width: 0;
  display: grid;
  gap: 8px;
}

.avatarActions {
  margin-top: 0;
}

.avatarActions .secondary {
  min-height: 40px;
}

.avatarFileInput {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}

.avatarError {
  margin: 0;
  color: var(--red);
  font-size: 14px;
}

.bindingRow {
  display: grid;
  grid-template-columns: 42px minmax(0, 1fr) auto auto;
  padding: 12px 0;
}

.settingRow {
  display: grid;
  grid-template-columns: 42px minmax(0, 1fr) auto auto;
  padding: 12px 0;
}

.settingRow > div {
  min-width: 0;
}

.settingRow strong {
  color: #173866;
}

.settingRow p {
  margin: 3px 0 0;
  color: #647b9d;
  font-size: 13px;
  overflow-wrap: anywhere;
}

.bindingMeta {
  min-width: 0;
}

.bindingMeta strong {
  color: #173866;
}

.bindingMeta p {
  margin: 3px 0 0;
  color: #647b9d;
  font-size: 13px;
  overflow-wrap: anywhere;
}

.providerMark,
.securityIcon {
  width: 34px;
  height: 34px;
  border-radius: 50%;
  display: inline-grid;
  place-items: center;
  color: var(--blue);
  background: #eef5ff;
  font-weight: 800;
}

.providerMark.email {
  color: var(--green);
  background: #e8faf5;
}

.securityMeter {
  display: grid;
  gap: 10px;
  margin-bottom: 16px;
}

.securityMeter > div:first-child {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  color: #526b90;
}

.securityMeter strong {
  color: #173866;
}

.securityMeter p {
  margin: 0;
  color: #647b9d;
  font-size: 13px;
}

.meterTrack {
  height: 8px;
  border-radius: 999px;
  background: #edf3fb;
  overflow: hidden;
}

.meterTrack span {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: #0968ff;
}

.bindingForm,
.totpFlow,
.notifyBlock,
.securityPreference,
.loginDeviceBlock {
  border-top: 1px solid #e8f0fa;
  padding-top: 16px;
  margin-top: 4px;
}

.securityRow {
  margin-top: 16px;
  display: grid;
  grid-template-columns: 42px minmax(0, 1fr) auto;
  padding: 12px 0 0;
}

.securityRow strong {
  color: #173866;
}

.securityRow p,
.switchRow small {
  display: block;
  margin: 4px 0 0;
  color: #647b9d;
  font-size: 13px;
}

.switchRow {
  justify-content: space-between;
  padding-top: 12px;
}

.switchRow span {
  min-width: 0;
}

.switchRow strong {
  color: #173866;
}

.switchRow input {
  width: 42px;
  height: 24px;
  flex: none;
  accent-color: var(--blue);
}

.emailRow {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto;
  padding: 10px 0;
}

.emailRow strong,
.emailRow span {
  display: block;
  overflow-wrap: anywhere;
}

.emailRow span {
  margin-top: 4px;
  color: #647b9d;
  font-size: 13px;
}

.sectionHead {
  min-height: 34px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.sectionHead strong {
  color: #173866;
}

.sectionHead span {
  color: #647b9d;
  font-size: 13px;
}

.deviceList,
.complianceList {
  display: grid;
}

.deviceRow,
.complianceRow {
  min-height: 58px;
  border-top: 1px solid #e8f0fa;
  display: grid;
  grid-template-columns: 42px minmax(0, 1fr) auto;
  gap: 12px;
  align-items: center;
  padding: 10px 0;
}

.deviceRow strong,
.complianceRow strong {
  color: #173866;
}

.deviceRow p,
.complianceRow p {
  margin: 4px 0 0;
  color: #647b9d;
  font-size: 13px;
  overflow-wrap: anywhere;
}

.loginTableWrap {
  overflow-x: auto;
}

.loginTable {
  width: 100%;
  min-width: 620px;
  border-collapse: collapse;
}

.loginTable th,
.loginTable td {
  border-bottom: 1px solid #e8f0fa;
  padding: 12px 10px;
  text-align: left;
  color: #203c66;
  vertical-align: top;
}

.loginTable th {
  color: #526b90;
  font-size: 13px;
  font-weight: 700;
}

.loginTable td {
  overflow-wrap: anywhere;
}

.loginTable strong.ok {
  color: var(--green);
}

.loginTable strong.bad {
  color: var(--red);
}

.notifyAddForm {
  margin-top: 16px;
}

.totpSecret {
  display: grid;
  gap: 12px;
}

.totpSecret code {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.saveButton {
  width: 220px;
}

.compactButton {
  min-height: 36px;
  padding: 0 13px;
  white-space: nowrap;
}

.iconOnly {
  width: 38px;
  min-height: 38px;
  padding: 0;
}

.modalBody {
  min-width: 0;
  padding: 0;
}

.modalActions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 4px;
}

.modalActions button {
  min-width: 112px;
}

.modalDivider {
  height: 1px;
  background: #e8f0fa;
  margin: 18px 0;
}

.inlineSwitch {
  border: 1px solid #e0ebf7;
  border-radius: 8px;
  padding: 12px 14px;
}

.confirmBody {
  display: grid;
  gap: 10px;
}

.confirmBody p {
  margin: 0;
  color: #173866;
  font-weight: 700;
}

.confirmBody small {
  color: #647b9d;
}

@media (max-width: 1180px) {
  .profileGrid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 720px) {
  .accountHero,
  .avatarUpload {
    grid-template-columns: 1fr;
    justify-items: start;
  }

  .bindingRow,
  .emailRow,
  .settingRow,
  .securityRow,
  .deviceRow,
  .complianceRow {
    grid-template-columns: 34px minmax(0, 1fr);
  }

  .bindingRow > .badge,
  .bindingRow > button,
  .emailRow > button,
  .settingRow > .badge,
  .settingRow > button,
  .securityRow > button,
  .complianceRow > button {
    grid-column: 2;
    justify-self: start;
  }

  .saveButton {
    width: 100%;
  }

  .modalActions {
    display: grid;
    grid-template-columns: 1fr;
  }

  .modalActions button {
    width: 100%;
  }
}
</style>
