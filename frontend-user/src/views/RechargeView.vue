<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import UserShell from '@/components/UserShell.vue'
import Panel from '@/components/Panel.vue'
import StateBlock from '@/components/StateBlock.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import AppIcon from '@/components/AppIcon.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import { organizationsApi, paymentApi, redeemApi, userConsoleApi } from '@/api'
import { useAuthStore } from '@/stores/auth'
import { useNotificationStore } from '@/stores/notifications'
import type { CheckoutInfo, CreateOrderResult, DashboardStats, MethodLimits, OrganizationBillingOverview, PaymentOrder, PaymentPlan, PersonalRedemption } from '@/types'
import { dateTime, errorMessage } from '@/utils/format'

const auth = useAuthStore()
const notification = useNotificationStore()
const route = useRoute()
const organizationID = computed(() => Number(route.params.organizationId || route.query.organization_id) || undefined)
const isOrganizationRecharge = computed(() => Boolean(organizationID.value))
const checkout = ref<CheckoutInfo | null>(null)
const stats = ref<DashboardStats | null>(null)
const organizationBilling = ref<OrganizationBillingOverview | null>(null)
const orders = ref<PaymentOrder[]>([])
const loading = ref(true)
const error = ref('')
const selectedMethod = ref('')
const selectedPlan = ref<PaymentPlan | null>(null)
const customAmount = ref('')
const creating = ref(false)
const result = ref<CreateOrderResult | null>(null)
const message = ref('')
const confirmDialogOpen = ref(false)
const paymentDialogOpen = ref(false)
const paymentCopied = ref(false)
const orderDialogOpen = ref(false)
const orderDetail = ref<PaymentOrder | null>(null)
const orderDetailLoading = ref(false)
const orderDetailError = ref('')
const selectedOrderId = ref<number | null>(null)
const redeemCode = ref('')
const redeeming = ref(false)
const activeRecordTab = ref<'orders' | 'redemptions'>('orders')
const redemptions = ref<PersonalRedemption[]>([])
const redemptionsLoading = ref(false)
const redemptionsError = ref('')
let redemptionsRequestSequence = 0

const methods = computed<MethodLimits[]>(() => Object.values(checkout.value?.methods || {}))
// Personal subscriptions live in the dedicated plan center. Organization
// subscriptions keep their existing billing flow until organization balance
// purchases are supported by the backend.
const plans = computed(() => isOrganizationRecharge.value ? (checkout.value?.plans || []) : [])
const balanceDisabled = computed(() => Boolean(checkout.value?.balance_disabled))
const selectedMethodInfo = computed(() => methods.value.find((item) => item.payment_type === selectedMethod.value) || null)
const selectedCurrency = computed(() => selectedMethodInfo.value?.currency || 'CNY')
const isPlanOrder = computed(() => Boolean(selectedPlan.value))
const multiplier = computed(() => Number(checkout.value?.balance_recharge_multiplier || 1))
const subscriptionUSDToCNYRate = computed(() => Number(checkout.value?.subscription_usd_to_cny_rate || 0))
const feeRate = computed(() => Number(checkout.value?.recharge_fee_rate || 0))
const currentBalance = computed(() => Number(isOrganizationRecharge.value ? organizationBilling.value?.balance : auth.user?.balance) || 0)
const payableAmount = computed(() => selectedPlan.value?.price || Number(customAmount.value || 0))
const gatewayBaseAmount = computed(() => paymentAmountForCurrency(selectedCurrency.value))
const feeAmount = computed(() => roundMoney((gatewayBaseAmount.value * feeRate.value) / 100))
const actualPayAmount = computed(() => roundMoney(gatewayBaseAmount.value + feeAmount.value))
const creditedAmount = computed(() => (isPlanOrder.value ? 0 : roundMoney(payableAmount.value * multiplier.value)))
const bonusAmount = computed(() => {
  if (selectedPlan.value?.original_price && selectedPlan.value.original_price > selectedPlan.value.price) {
    return roundMoney(selectedPlan.value.original_price - selectedPlan.value.price)
  }
  return 0
})
const balanceAfter = computed(() => roundMoney(currentBalance.value + creditedAmount.value))
const todayCost = computed(() => Number(isOrganizationRecharge.value ? organizationBilling.value?.analytics.today_spend_usd : stats.value?.today_actual_cost || stats.value?.today_cost) || 0)
const estimatedDays = computed(() => {
  if (currentBalance.value <= 0) return '0 天'
  if (todayCost.value <= 0) return '稳定可用'
  return `${Math.max(1, Math.floor(currentBalance.value / todayCost.value))} 天`
})
const balanceProgress = computed(() => {
  if (currentBalance.value <= 0) return 0
  if (todayCost.value <= 0) return 92
  const weeklyUse = Math.max(todayCost.value * 7, currentBalance.value * 0.08)
  return Math.max(8, Math.min(96, Math.round((currentBalance.value / (currentBalance.value + weeklyUse)) * 100)))
})
const amountSelectionWarning = computed(() => {
  if (!isPlanOrder.value && balanceDisabled.value) return '余额充值当前已关闭'
  if (payableAmount.value <= 0) return '请输入有效金额'
  if (!isPlanOrder.value) {
    const min = Number(checkout.value?.global_min || 0)
    const max = Number(checkout.value?.global_max || 0)
    if (min > 0 && payableAmount.value < min) return `最低充值金额为 ${formatPaymentMoney(min)}`
    if (max > 0 && payableAmount.value > max) return `最高充值金额为 ${formatPaymentMoney(max)}`
  }
  return ''
})
const selectedMethodWarning = computed(() => {
  if (amountSelectionWarning.value) return amountSelectionWarning.value
  if (selectedMethodInfo.value) {
    if (selectedMethodInfo.value.single_min > 0 && gatewayBaseAmount.value < selectedMethodInfo.value.single_min) {
      return `${methodLabel(selectedMethod.value)} 单笔最低 ${formatPaymentMoney(selectedMethodInfo.value.single_min)}`
    }
    if (selectedMethodInfo.value.single_max > 0 && gatewayBaseAmount.value > selectedMethodInfo.value.single_max) {
      return `${methodLabel(selectedMethod.value)} 单笔最高 ${formatPaymentMoney(selectedMethodInfo.value.single_max)}`
    }
  }
  return ''
})
const availableMethods = computed(() => methods.value.filter((method) => amountFitsMethod(paymentAmountForMethod(method), method)))
const canContinue = computed(() => Boolean(methods.value.length && payableAmount.value > 0 && !amountSelectionWarning.value && availableMethods.value.length))
const canSubmit = computed(() => Boolean(selectedMethod.value && canContinue.value && !selectedMethodWarning.value))
const continueButtonLabel = computed(() => {
  if (!methods.value.length) return '暂无可用支付方式'
  if (!availableMethods.value.length && payableAmount.value > 0) return '当前金额不可支付'
  return '下一步，选择支付方式'
})
const embeddedPayUrl = computed(() => {
  const value = result.value?.pay_url || ''
  return /^https?:\/\//i.test(value) ? value : ''
})
const orderAmountValue = computed(() => (isPlanOrder.value ? formatUSD(payableAmount.value) : formatPaymentMoney(payableAmount.value)))
const expectedLabel = computed(() => (isPlanOrder.value ? '套餐权益：' : '预计到账：'))
const expectedValue = computed(() => {
  if (!selectedPlan.value) return formatUSD(creditedAmount.value)
  return planValidity(selectedPlan.value)
})
const balanceAfterLabel = computed(() => {
  if (isPlanOrder.value) return isOrganizationRecharge.value ? '企业当前余额：' : 'Token 钱包余额：'
  return isOrganizationRecharge.value ? '支付后企业余额：' : '预计进入资金钱包：'
})
const balanceAfterValue = computed(() => {
  if (isPlanOrder.value) return formatUSD(currentBalance.value)
  return formatUSD(isOrganizationRecharge.value ? balanceAfter.value : creditedAmount.value)
})

function roundMoney(value: number): number {
  return Math.round((Number(value) || 0) * 100) / 100
}

function currencySymbol(currency = selectedCurrency.value): string {
  const normalized = currency.toUpperCase()
  if (normalized === 'CNY' || normalized === 'RMB') return '¥'
  if (normalized === 'USD') return '$'
  return `${normalized} `
}

function formatPaymentMoney(value?: number | null, currency = selectedCurrency.value): string {
  return `${currencySymbol(currency)}${Number(value || 0).toFixed(2)}`
}

function formatUSD(value?: number | null): string {
  return formatPaymentMoney(value, 'USD')
}

function paymentAmountForCurrency(currency: string): number {
  if (!isPlanOrder.value) return payableAmount.value
  if (currency.toUpperCase() !== 'CNY' || subscriptionUSDToCNYRate.value <= 0) return payableAmount.value
  return roundMoney(payableAmount.value * subscriptionUSDToCNYRate.value)
}

function paymentAmountForMethod(method: MethodLimits): number {
  return paymentAmountForCurrency(method.currency || 'CNY')
}

function orderCurrency(order: PaymentOrder): string {
  return order.currency || methods.value.find((method) => method.payment_type === order.payment_type)?.currency || 'CNY'
}

function amountFitsMethod(value: number, method: MethodLimits): boolean {
  if (method.single_min > 0 && value < method.single_min) return false
  if (method.single_max > 0 && value > method.single_max) return false
  return true
}

function defaultCustomAmount(info: CheckoutInfo): string {
  if (info.global_min > 0) return String(info.global_min)
  return ''
}

function recentOrderParams(): Record<string, unknown> {
  const params: Record<string, unknown> = { page: 1, page_size: 8 }
  if (!isOrganizationRecharge.value) params.order_type = 'balance'
  return params
}

function selectPlan(plan: PaymentPlan) {
  selectedPlan.value = plan
  result.value = null
  message.value = ''
}

function onCustomAmountInput() {
  selectedPlan.value = null
  result.value = null
  message.value = ''
}

function planValidity(plan: PaymentPlan): string {
  if (!plan.validity_days) return plan.name
  const unitMap: Record<string, string> = {
    day: '天',
    days: '天',
    month: '个月',
    months: '个月',
    year: '年',
    years: '年'
  }
  return `${plan.validity_days} ${unitMap[plan.validity_unit] || plan.validity_unit}`
}

function planMeta(plan: PaymentPlan): string {
  if (plan.original_price && plan.original_price > plan.price) {
    return `原价 ${formatUSD(plan.original_price)}`
  }
  return planValidity(plan)
}

function planDescription(plan: PaymentPlan): string {
  return plan.description || plan.features?.[0] || plan.group_name || plan.product_name || '以后台配置为准'
}

function methodLabel(type?: string): string {
  const normalized = String(type || '').toLowerCase()
  if (normalized.includes('alipay')) return '支付宝'
  if (normalized.includes('wxpay') || normalized.includes('wechat')) return '微信支付'
  if (normalized.includes('stripe')) return 'Stripe'
  if (normalized.includes('airwallex')) return 'Airwallex'
  if (normalized.includes('easypay')) return '易支付'
  return type || '支付方式'
}

function methodClass(type?: string): string {
  const normalized = String(type || '').toLowerCase()
  if (normalized.includes('wxpay') || normalized.includes('wechat')) return 'wechat'
  if (normalized.includes('stripe')) return 'stripe'
  if (normalized.includes('airwallex')) return 'airwallex'
  return 'alipay'
}

function methodIconText(type?: string): string {
  const tone = methodClass(type)
  if (tone === 'wechat') return '微'
  if (tone === 'stripe') return 'S'
  if (tone === 'airwallex') return 'A'
  return '支'
}

function orderNo(order: PaymentOrder): string {
  return order.out_trade_no || `ORD-${String(order.id).padStart(6, '0')}`
}

function clearPersonalRedemptions() {
  redemptionsRequestSequence += 1
  redemptions.value = []
  redemptionsLoading.value = false
  redemptionsError.value = ''
}

async function loadPersonalRedemptions() {
  if (organizationID.value) {
    clearPersonalRedemptions()
    return
  }
  const requestSequence = ++redemptionsRequestSequence
  redemptionsLoading.value = true
  redemptionsError.value = ''
  try {
    const result = await redeemApi.history(8)
    if (requestSequence !== redemptionsRequestSequence) return
    redemptions.value = result.items || []
  } catch (err) {
    if (requestSequence !== redemptionsRequestSequence) return
    redemptions.value = []
    redemptionsError.value = errorMessage(err)
  } finally {
    if (requestSequence === redemptionsRequestSequence) redemptionsLoading.value = false
  }
}

function isAdminRedemption(type: string): boolean {
  return type === 'admin_balance' || type === 'admin_concurrency'
}

function redemptionTypeLabel(item: PersonalRedemption): string {
  if (item.type === 'balance') return '余额兑换'
  if (item.type === 'concurrency') return '并发兑换'
  if (item.type === 'subscription') return '套餐兑换'
  if (item.type === 'admin_balance') return item.value >= 0 ? '管理员增加余额' : '管理员扣减余额'
  if (item.type === 'admin_concurrency') return item.value >= 0 ? '管理员增加并发' : '管理员减少并发'
  return '兑换记录'
}

function redemptionValue(item: PersonalRedemption): string {
  if (item.type === 'subscription') return `${item.validity_days || Math.round(item.value)} 天`
  const sign = item.value > 0 ? '+' : item.value < 0 ? '-' : ''
  const absolute = Math.abs(item.value)
  if (item.type === 'balance' || item.type === 'admin_balance') return `${sign}$${absolute.toFixed(2)}`
  return `${sign}${absolute} 并发`
}

function redemptionDetail(item: PersonalRedemption): string {
  if (item.type === 'subscription') {
    return item.group_name || '订阅套餐'
  }
  if (isAdminRedemption(item.type)) return item.notes || '管理员调整'
  return `兑换码 ${item.code_preview}`
}

function redemptionTone(item: PersonalRedemption): 'positive' | 'negative' | 'neutral' {
  if (item.type === 'subscription' || item.value === 0) return 'neutral'
  return item.value > 0 ? 'positive' : 'negative'
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const checkoutTask = paymentApi.checkoutInfo(organizationID.value)
    const ordersTask = paymentApi.myOrders(recentOrderParams())
    let info: CheckoutInfo
    let orderList: Awaited<ReturnType<typeof paymentApi.myOrders>>
    if (organizationID.value) {
      const [billingOverview, checkoutInfo, recentOrders] = await Promise.all([
        organizationsApi.billing(organizationID.value),
        checkoutTask,
        ordersTask
      ])
      organizationBilling.value = billingOverview
      stats.value = null
      info = checkoutInfo
      orderList = recentOrders
    } else {
      const [overview, checkoutInfo, recentOrders] = await Promise.all([
        userConsoleApi.getOverview(),
        checkoutTask,
        ordersTask
      ])
      auth.setAuth(overview.user)
      stats.value = overview.stats
      organizationBilling.value = null
      info = checkoutInfo
      orderList = recentOrders
      void loadPersonalRedemptions()
    }
    checkout.value = info
    orders.value = orderList.items || []
    selectedMethod.value = ''
    selectedPlan.value = isOrganizationRecharge.value ? (info.plans?.[0] || null) : null
    customAmount.value = defaultCustomAmount(info)
    result.value = null
    confirmDialogOpen.value = false
    paymentDialogOpen.value = false
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    loading.value = false
  }
}

function openConfirmDialog() {
  message.value = ''
  if (amountSelectionWarning.value) {
    message.value = amountSelectionWarning.value
    return
  }
  if (!methods.value.length) {
    message.value = '当前没有可用支付方式'
    return
  }
  if (!availableMethods.value.length) {
    message.value = '所选金额超出当前支付渠道的单笔限额'
    return
  }
  if (!availableMethods.value.some((method) => method.payment_type === selectedMethod.value)) {
    selectedMethod.value = availableMethods.value[0]?.payment_type || ''
  }
  confirmDialogOpen.value = true
}

function closeConfirmDialog() {
  if (!creating.value) confirmDialogOpen.value = false
}

async function submit() {
  message.value = ''
  result.value = null
  paymentCopied.value = false
  if (!selectedMethod.value) {
    message.value = '当前没有可用支付方式'
    return
  }
  if (selectedMethodWarning.value) {
    message.value = selectedMethodWarning.value
    return
  }
  creating.value = true
  try {
    result.value = await paymentApi.createOrder({
      payment_type: selectedMethod.value,
      amount: payableAmount.value,
      order_type: selectedPlan.value ? 'subscription' : 'balance',
      plan_id: selectedPlan.value?.id,
      return_url: `${window.location.origin}${organizationID.value ? `/organizations/${organizationID.value}/recharge` : '/recharge'}`,
      payment_source: 'frontend-user',
      organization_id: organizationID.value
    })
    confirmDialogOpen.value = false
    paymentDialogOpen.value = true
    const orderList = await paymentApi.myOrders(recentOrderParams())
    orders.value = orderList.items || []
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    creating.value = false
  }
}

async function redeem() {
  const code = redeemCode.value.trim()
  if (!code || redeeming.value) return
  redeeming.value = true
  try {
    if (!organizationID.value) return
    organizationBilling.value = await organizationsApi.redeem(organizationID.value, code)
    redeemCode.value = ''
    notification.success('企业兑换码兑换成功')
  } catch (err) {
    notification.error(errorMessage(err))
  } finally {
    redeeming.value = false
  }
}

function closePaymentDialog() {
  paymentDialogOpen.value = false
}

async function copyPaymentText(value?: string) {
  if (!value) return
  try {
    await window.navigator.clipboard.writeText(value)
    paymentCopied.value = true
    window.setTimeout(() => {
      paymentCopied.value = false
    }, 1600)
  } catch {
    message.value = '复制失败，请手动复制支付信息'
  }
}

async function openOrderDetail(order: PaymentOrder) {
  selectedOrderId.value = order.id
  orderDialogOpen.value = true
  orderDetail.value = null
  orderDetailError.value = ''
  orderDetailLoading.value = true
  try {
    orderDetail.value = await paymentApi.getOrder(order.id)
  } catch (err) {
    orderDetailError.value = errorMessage(err)
  } finally {
    orderDetailLoading.value = false
  }
}

function closeOrderDetail() {
  orderDialogOpen.value = false
}

function retryOrderDetail() {
  const order = orders.value.find((item) => item.id === selectedOrderId.value)
  if (order) openOrderDetail(order)
}

function orderTypeLabel(value?: string) {
  return value === 'subscription' ? '订阅套餐' : value === 'balance' ? '余额充值' : value || '-'
}

watch(organizationID, () => {
  activeRecordTab.value = 'orders'
  if (organizationID.value) clearPersonalRedemptions()
  void load()
}, { immediate: true })
</script>

<template>
  <UserShell>
    <template #topbar-actions>
      <button class="secondary topbarActionButton" @click="load">
        <AppIcon name="refresh" />
        <span class="topbarActionText">刷新</span>
      </button>
    </template>
    <div class="rechargePage">
      <Panel v-if="loading">
        <StateBlock type="loading" title="正在加载支付配置" />
      </Panel>
      <Panel v-else-if="error">
        <StateBlock type="error" :message="error" @retry="load" />
      </Panel>

      <template v-else-if="checkout">
        <header class="rechargeIntro">
          <div>
            <span class="eyebrow">{{ isOrganizationRecharge ? 'ORGANIZATION CREDIT' : 'ACCOUNT CREDIT' }}</span>
            <h2>{{ isOrganizationRecharge ? '为企业补充可用额度' : '充值资金钱包' }}</h2>
            <p>{{ isOrganizationRecharge ? '先选择企业套餐或充值金额，下一步再选择支付方式。' : '充值本金进入资金钱包；购买套餐请前往独立的套餐中心。' }}</p>
          </div>
          <div class="stepOverview" aria-label="充值步骤">
            <span class="active"><b>1</b> 选择额度</span>
            <i />
            <span><b>2</b> 完成支付</span>
          </div>
        </header>

        <div class="rechargeLayout">
          <div class="rechargeMain">
            <section v-if="isOrganizationRecharge" class="redeemSection">
              <div class="sectionHead">
                <div>
                  <h2>企业兑换码</h2>
                  <p>兑换后的余额或套餐权益将直接进入当前企业。</p>
                </div>
              </div>
              <form class="redeemForm" @submit.prevent="redeem">
                <label for="organization-redeem-code">兑换码</label>
                <input
                  id="organization-redeem-code"
                  v-model="redeemCode"
                  class="input"
                  autocomplete="off"
                  placeholder="请输入企业兑换码"
                />
                <button class="primary" type="submit" :disabled="redeeming || !redeemCode.trim()">
                  {{ redeeming ? '兑换中...' : '立即兑换' }}
                </button>
              </form>
            </section>

            <section class="purchaseSection">
              <div class="purchaseHead">
                <span class="stepBadge">01</span>
                <div>
                  <h2>{{ isOrganizationRecharge ? '选择套餐或充值金额' : '输入充值金额' }}</h2>
                  <p>{{ isOrganizationRecharge ? '套餐用于订阅指定服务，自定义金额将直接充入企业余额。' : '充值本金进入资金钱包，可提现或转入 Token 钱包。' }}</p>
                </div>
              </div>

              <div v-if="plans.length" class="amountGrid">
                <button
                  v-for="plan in plans"
                  :key="plan.id"
                  class="amountCard"
                  :class="{ active: selectedPlan?.id === plan.id }"
                  @click="selectPlan(plan)"
                >
                  <span class="cardCheck"><AppIcon name="check" :size="14" /></span>
                  <span class="cardTopline">
                    <small class="cardType">订阅套餐</small>
                    <span v-if="plan.original_price && plan.original_price > plan.price" class="recommendBadge">优惠</span>
                  </span>
                  <em>{{ plan.name }}</em>
                  <strong>{{ formatUSD(plan.price) }}</strong>
                  <span class="planMeta"><AppIcon name="currency" :size="15" />{{ planMeta(plan) }}</span>
                  <p>{{ planDescription(plan) }} · 仅开通套餐权益，不增加钱包余额</p>
                </button>
              </div>

              <div v-if="!balanceDisabled" class="customAmount" :class="{ active: !selectedPlan }">
                <div class="customAmountCopy">
                  <span class="customIcon"><AppIcon name="wallet" :size="20" /></span>
                  <span>
                    <strong>自定义充值</strong>
                    <small>{{ isOrganizationRecharge ? '充值到企业余额，按实际用量扣费' : '充值本金进入资金钱包，可提现或转入 Token 钱包' }}</small>
                  </span>
                </div>
                <label class="amountInputWrap">
                  <span>金额</span>
                  <b>{{ currencySymbol() }}</b>
                  <input
                    v-model="customAmount"
                    aria-label="自定义充值金额"
                    type="number"
                    min="0"
                    step="0.01"
                    placeholder="请输入金额"
                    @focus="onCustomAmountInput"
                    @input="onCustomAmountInput"
                  />
                </label>
              </div>

              <StateBlock
                v-if="!plans.length && balanceDisabled"
                title="暂无可购买内容"
                :message="isOrganizationRecharge ? '当前未配置企业套餐，余额充值也已关闭。' : '余额充值当前已关闭。'"
              />

              <p v-if="amountSelectionWarning" class="amountHint">
                <AppIcon name="alert" :size="16" />
                {{ amountSelectionWarning }}
              </p>

              <div class="checkoutBar">
                <div class="selectionSummary">
                  <span>本次选择</span>
                  <strong>{{ selectedPlan?.name || (isOrganizationRecharge ? '企业余额' : '账户余额') }}</strong>
                  <b>{{ orderAmountValue }}</b>
                </div>
                <button
                  class="primary continueButton"
                  :disabled="!canContinue"
                  @click="openConfirmDialog"
                >
                  {{ continueButtonLabel }}
                  <AppIcon name="chevronRight" :size="18" />
                </button>
              </div>
              <p v-if="message" class="authError">{{ message }}</p>
              <div class="purchaseFootnote">
                <span><AppIcon name="shield" :size="16" />支付信息加密传输</span>
                <span>支付成功后通常实时到账</span>
              </div>
            </section>

            <section class="recordsSection">
              <div class="sectionHead">
                <div>
                  <h2>{{ isOrganizationRecharge ? '最近充值' : '最近记录' }}</h2>
                  <p>{{ isOrganizationRecharge ? '查看近期订单状态与支付详情' : '查看近期充值订单与个人兑换记录' }}</p>
                </div>
                <div v-if="!isOrganizationRecharge" class="recordTabs" role="tablist" aria-label="记录类型">
                  <button
                    id="orders-tab"
                    type="button"
                    role="tab"
                    :aria-selected="activeRecordTab === 'orders'"
                    aria-controls="orders-panel"
                    :class="{ active: activeRecordTab === 'orders' }"
                    @click="activeRecordTab = 'orders'"
                  >充值订单</button>
                  <button
                    id="redemptions-tab"
                    type="button"
                    role="tab"
                    :aria-selected="activeRecordTab === 'redemptions'"
                    aria-controls="redemptions-panel"
                    :class="{ active: activeRecordTab === 'redemptions' }"
                    @click="activeRecordTab = 'redemptions'"
                  >兑换记录</button>
                </div>
              </div>
              <div
                v-if="isOrganizationRecharge || activeRecordTab === 'orders'"
                id="orders-panel"
                role="tabpanel"
                :aria-labelledby="isOrganizationRecharge ? undefined : 'orders-tab'"
              >
                <StateBlock v-if="!orders.length" title="暂无订单" message="创建订单后会显示最近记录。" />
                <div v-else class="tableWrap recordTableWrap">
                  <table class="table recordTable">
                    <thead>
                      <tr>
                        <th>时间</th>
                        <th>订单号</th>
                        <th>金额</th>
                        <th>支付方式</th>
                        <th>状态</th>
                        <th>操作</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr v-for="order in orders" :key="order.id">
                        <td>{{ dateTime(order.created_at) }}</td>
                        <td>{{ orderNo(order) }}</td>
                        <td>{{ formatPaymentMoney(order.pay_amount || order.amount, orderCurrency(order)) }}</td>
                        <td>
                          <span class="methodCell">
                            <span class="miniLogo" :class="methodClass(order.payment_type)">{{ methodIconText(order.payment_type) }}</span>
                            {{ methodLabel(order.payment_type) }}
                          </span>
                        </td>
                        <td><StatusBadge :value="order.status" /></td>
                        <td><button class="tableAction" type="button" @click="openOrderDetail(order)">查看</button></td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </div>
              <div
                v-else
                id="redemptions-panel"
                role="tabpanel"
                aria-labelledby="redemptions-tab"
              >
                <StateBlock v-if="redemptionsLoading" type="loading" title="正在加载兑换记录" />
                <StateBlock
                  v-else-if="redemptionsError"
                  type="error"
                  title="兑换记录加载失败"
                  :message="redemptionsError"
                  @retry="loadPersonalRedemptions"
                />
                <StateBlock v-else-if="!redemptions.length" title="暂无兑换记录" message="成功兑换后会显示最近记录。" />
                <div v-else class="tableWrap recordTableWrap">
                  <table class="table recordTable redemptionTable">
                    <thead>
                      <tr>
                        <th>时间</th>
                        <th>类型</th>
                        <th>变动</th>
                        <th>关联信息</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr v-for="item in redemptions" :key="item.id">
                        <td>{{ dateTime(item.used_at) }}</td>
                        <td><span class="redemptionType">{{ redemptionTypeLabel(item) }}</span></td>
                        <td><strong class="redemptionAmount" :class="redemptionTone(item)">{{ redemptionValue(item) }}</strong></td>
                        <td><span class="redemptionDetail" :title="redemptionDetail(item)">{{ redemptionDetail(item) }}</span></td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </div>
            </section>
          </div>

          <aside class="rechargeSidebar">
            <section class="balanceHero">
              <div class="walletIcon"><AppIcon name="wallet" :size="24" /></div>
              <span>{{ isOrganizationRecharge ? '企业可用余额' : 'Token 钱包余额' }}</span>
              <strong>{{ formatUSD(currentBalance) }}</strong>
              <div class="balanceStats">
                <p><span>预计可用</span><b>{{ estimatedDays }}</b></p>
                <p><span>今日消耗</span><b>{{ formatUSD(todayCost) }}</b></p>
              </div>
              <div class="balanceMeter" aria-hidden="true">
                <span :style="{ width: `${balanceProgress}%` }" />
              </div>
              <small>余额充足度 {{ balanceProgress }}%</small>
            </section>

            <section class="rechargeGuide">
              <span class="guideIcon"><AppIcon name="shield" :size="20" /></span>
              <div>
                <strong>安全便捷的在线支付</strong>
                <p>{{ checkout.help_text || '选择额度后再确认支付渠道，订单信息一目了然。' }}</p>
              </div>
              <ul>
                <li><AppIcon name="check" :size="15" /> 支付前可再次核对金额</li>
                <li><AppIcon name="check" :size="15" /> 支持查看完整订单记录</li>
              </ul>
            </section>
          </aside>
        </div>
      </template>
    </div>

    <BaseDialog :open="orderDialogOpen" title="订单详情" description="充值订单" size="lg" close-on-backdrop @close="closeOrderDetail">
            <StateBlock v-if="orderDetailLoading" type="loading" title="正在加载订单" />
            <StateBlock v-else-if="orderDetailError" type="error" :message="orderDetailError" @retry="retryOrderDetail" />
            <div v-else-if="orderDetail" class="confirmDetails">
              <p><span>订单号</span><strong>{{ orderNo(orderDetail) }}</strong></p>
              <p><span>订单类型</span><strong>{{ orderTypeLabel(orderDetail.order_type) }}</strong></p>
              <p><span>订单金额</span><strong>{{ formatUSD(orderDetail.amount) }}</strong></p>
              <p><span>实付金额</span><strong>{{ formatPaymentMoney(orderDetail.pay_amount || orderDetail.amount, orderCurrency(orderDetail)) }}</strong></p>
              <p><span>支付方式</span><strong>{{ methodLabel(orderDetail.payment_type) }}</strong></p>
              <p><span>状态</span><StatusBadge :value="orderDetail.status" /></p>
              <p><span>创建时间</span><strong>{{ dateTime(orderDetail.created_at) }}</strong></p>
              <p><span>过期时间</span><strong>{{ dateTime(orderDetail.expires_at) }}</strong></p>
              <p><span>支付时间</span><strong>{{ orderDetail.paid_at ? dateTime(orderDetail.paid_at) : '-' }}</strong></p>
              <p><span>完成时间</span><strong>{{ orderDetail.completed_at ? dateTime(orderDetail.completed_at) : '-' }}</strong></p>
            </div>
    </BaseDialog>

    <BaseDialog
      :open="confirmDialogOpen"
      title="选择支付方式"
      description="选择支付渠道并核对本次订单"
      size="lg"
      :busy="creating"
      @close="closeConfirmDialog"
    >
      <div class="checkoutDialogLayout">
        <section class="dialogMethods">
          <div class="dialogSectionTitle">
            <span class="stepBadge">02</span>
            <div>
              <h3>选择支付渠道</h3>
              <p>不可用的渠道会根据单笔限额自动禁用。</p>
            </div>
          </div>
          <div class="paymentMethods">
            <button
              v-for="method in methods"
              :key="method.payment_type"
              class="payMethod"
              :class="[methodClass(method.payment_type), { active: selectedMethod === method.payment_type, unavailable: !amountFitsMethod(paymentAmountForMethod(method), method) }]"
              :disabled="!amountFitsMethod(paymentAmountForMethod(method), method)"
              @click="selectedMethod = method.payment_type"
            >
              <span class="methodLogo" :class="methodClass(method.payment_type)">{{ methodIconText(method.payment_type) }}</span>
              <span class="methodName">
                <strong>{{ methodLabel(method.payment_type) }}</strong>
                <small>{{ method.currency || 'CNY' }} · 安全支付</small>
              </span>
              <span class="methodRadio"><i /></span>
            </button>
          </div>
          <p v-if="selectedMethodWarning" class="amountHint">
            <AppIcon name="alert" :size="16" />
            {{ selectedMethodWarning }}
          </p>
          <p v-if="message" class="authError">{{ message }}</p>
        </section>

        <aside class="checkoutSummaryCard">
          <span class="summaryLabel">订单摘要</span>
          <strong class="summaryProduct">{{ selectedPlan?.name || (isOrganizationRecharge ? '企业余额充值' : '账户余额充值') }}</strong>
          <div class="summaryPrice">{{ orderAmountValue }}</div>
          <div class="summaryRows">
            <p v-if="isPlanOrder && bonusAmount > 0"><span>套餐优惠</span><b class="teal">-{{ formatUSD(bonusAmount) }}</b></p>
            <p v-if="feeRate > 0"><span>手续费</span><b>{{ formatPaymentMoney(feeAmount) }}</b></p>
            <p><span>{{ expectedLabel.replace('：', '') }}</span><b>{{ expectedValue }}</b></p>
            <p><span>{{ balanceAfterLabel.replace('：', '') }}</span><b>{{ balanceAfterValue }}</b></p>
          </div>
          <div class="summaryTotal">
            <span>应付合计</span>
            <strong>{{ formatPaymentMoney(actualPayAmount) }}</strong>
          </div>
          <p class="arrivalHint"><AppIcon name="check" :size="15" /> {{ isPlanOrder ? '支付成功后开通套餐权益，钱包余额不变' : (isOrganizationRecharge ? '支付成功后进入企业余额' : '支付成功后本金进入资金钱包') }}</p>
        </aside>
      </div>
      <template #footer>
        <button class="secondary" :disabled="creating" @click="closeConfirmDialog">返回修改</button>
        <button class="primary confirmPayButton" :disabled="!canSubmit || creating" @click="submit">
          <AppIcon name="shield" :size="17" />
          {{ creating ? '正在创建订单...' : `确认支付 ${formatPaymentMoney(actualPayAmount)}` }}
        </button>
      </template>
    </BaseDialog>

    <BaseDialog
      :open="paymentDialogOpen && !!result"
      title="充值支付"
      :description="result ? `订单 #${result.order_id}` : ''"
      size="lg"
      @close="closePaymentDialog"
    >
      <template v-if="result">

            <div class="modalSummary">
              <p>
                <span>支付金额</span>
                <strong>{{ formatPaymentMoney(result.pay_amount || actualPayAmount, result.currency || selectedCurrency) }}</strong>
              </p>
              <p>
                <span>支付方式</span>
                <strong>{{ methodLabel(result.payment_type || selectedMethod) }}</strong>
              </p>
              <p>
                <span>订单状态</span>
                <strong>{{ result.status }}</strong>
              </p>
            </div>

            <div v-if="embeddedPayUrl" class="paymentFrameBox">
              <iframe :src="embeddedPayUrl" title="支付页面" />
            </div>
            <div v-else-if="result.qr_code || result.pay_url" class="paymentPayload">
              <div class="qrPlaceholder">
                <AppIcon name="currency" :size="34" />
              </div>
              <strong>请使用对应支付应用继续付款</strong>
              <p>支付信息已生成，可复制后在支付应用中打开。</p>
              <div class="copyBox">
                <code>{{ result.qr_code || result.pay_url }}</code>
                <button @click="copyPaymentText(result?.qr_code || result?.pay_url)">
                  <AppIcon name="copy" />
                  {{ paymentCopied ? '已复制' : '复制' }}
                </button>
              </div>
            </div>
            <div v-else class="paymentPayload">
              <div class="qrPlaceholder">
                <AppIcon name="check" :size="34" />
              </div>
              <strong>订单已创建</strong>
              <p>当前支付服务未返回可嵌入页面或二维码，请稍后在订单记录中查看状态。</p>
            </div>

            <div class="paymentDialogActions">
              <button class="secondary" @click="closePaymentDialog">稍后查看</button>
              <a v-if="result.pay_url" class="primary" :href="result.pay_url" target="_blank" rel="noreferrer">新窗口打开</a>
            </div>
      </template>
    </BaseDialog>
  </UserShell>
</template>

<style scoped>
.rechargePage {
  max-width: 1560px;
  margin: 0 auto;
}

.rechargeLayout {
  display: block;
}

.rechargeMain {
  min-width: 0;
  display: grid;
  gap: 22px;
}

.balanceHero,
.recordsSection {
  border: 1px solid var(--line);
  border-radius: 8px;
  background: rgba(255, 255, 255, .94);
  box-shadow: var(--shadow);
}

.balanceHero {
  min-height: 176px;
  display: grid;
  grid-template-columns: minmax(240px, .48fr) minmax(360px, 1fr);
  align-items: center;
  overflow: hidden;
  padding: 26px 30px;
}

.balanceCopy span,
.customAmount span,
.summaryRows span {
  color: #526b90;
}

.balanceCopy strong {
  display: block;
  margin: 8px 0 6px;
  color: var(--blue);
  font-size: 54px;
  line-height: 1;
  letter-spacing: 0;
}

.balanceCopy p {
  margin: 4px 0 0;
  color: #526b90;
  font-size: 16px;
}

.heroChart {
  min-height: 124px;
  position: relative;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  overflow: hidden;
}

.heroChart::before {
  content: "";
  position: absolute;
  inset: 10px 96px 6px 0;
  opacity: .55;
  background:
    linear-gradient(90deg, transparent 0 9%, rgba(169, 203, 242, .3) 9.5% 10%, transparent 10% 19%, rgba(169, 203, 242, .25) 19.5% 20%, transparent 20% 29%, rgba(169, 203, 242, .22) 29.5% 30%, transparent 30%),
    linear-gradient(0deg, rgba(214, 229, 248, .7) 1px, transparent 1px);
  background-size: 42px 100%, 100% 24px;
}

.heroChart svg {
  position: absolute;
  inset: 10px 92px 10px 0;
  width: calc(100% - 92px);
  height: calc(100% - 20px);
}

.heroChart path {
  fill: none;
  stroke: #94c6ff;
  stroke-width: 3;
  opacity: .45;
}

.heroChart path + path {
  stroke: #6bb9e9;
  opacity: .32;
}

.balanceRing {
  position: relative;
  z-index: 1;
  width: 126px;
  height: 126px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  box-shadow: 0 16px 30px rgba(9, 104, 255, .1);
}

.balanceRing::before {
  content: "";
  position: absolute;
  inset: 13px;
  border-radius: 50%;
  background: white;
}

.balanceRing span {
  position: relative;
  color: #12213f;
  font-size: 26px;
  font-weight: 800;
}

.amountSection,
.methodSection {
  display: grid;
  gap: 12px;
}

.amountSection h2,
.methodSection h2,
.recordsSection h2 {
  margin: 0;
  color: #10244a;
  font-size: 21px;
}

.amountGrid {
  display: grid;
  grid-template-columns: repeat(5, minmax(136px, 1fr));
  gap: 22px;
}

.amountCard {
  min-height: 184px;
  position: relative;
  border: 1px solid #d3e1f4;
  border-radius: 8px;
  background: linear-gradient(180deg, #ffffff 0%, #f9fcff 100%);
  color: #24456d;
  padding: 18px 14px 14px;
  display: grid;
  grid-template-rows: auto auto auto 1fr;
  align-items: start;
  justify-items: center;
  text-align: center;
  transition: transform .16s ease, box-shadow .16s ease, border-color .16s ease, background .16s ease;
}

.amountCard:hover {
  transform: translateY(-2px);
  border-color: #9fc4fb;
  box-shadow: 0 12px 22px rgba(9, 104, 255, .08);
}

.amountCard.active {
  border-color: #0aa4b4;
  background: linear-gradient(180deg, #ffffff, #f3fffd);
  box-shadow: inset 0 0 0 1px #0aa4b4, 0 12px 24px rgba(13, 158, 140, .1);
}

.amountCard.disabled {
  opacity: .48;
  cursor: not-allowed;
  transform: none;
}

.amountCard strong {
  color: var(--blue);
  font-size: 28px;
  line-height: 1.1;
}

.amountCard em {
  margin-top: 8px;
  color: #12213f;
  font-style: normal;
  font-weight: 700;
}

.amountCard small {
  margin-top: 12px;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: #24456d;
  font-size: 14px;
}

.amountCard small svg {
  color: var(--blue);
}

.amountCard p {
  width: calc(100% + 28px);
  align-self: end;
  margin: 14px -14px -14px;
  min-height: 58px;
  padding: 12px 10px;
  display: grid;
  place-items: center;
  color: #526b90;
  background: rgba(239, 246, 255, .78);
  line-height: 1.45;
}

.recommendBadge {
  position: absolute;
  top: 8px;
  right: 8px;
  height: 26px;
  border-radius: 6px;
  padding: 0 8px;
  display: inline-grid;
  place-items: center;
  color: white;
  background: var(--blue);
  font-size: 13px;
  font-weight: 800;
}

.customAmount {
  display: grid;
  grid-template-columns: 118px minmax(220px, 280px);
  align-items: center;
  gap: 14px;
  margin-top: 4px;
}

.amountInputWrap {
  height: 44px;
  display: flex;
  align-items: center;
  border: 1px solid #cfdef2;
  border-radius: 6px;
  background: white;
}

.amountInputWrap b {
  width: 42px;
  color: #203c66;
  text-align: center;
}

.amountInputWrap input {
  min-width: 0;
  flex: 1;
  height: 100%;
  border: 0;
  outline: 0;
  color: #203c66;
  background: transparent;
}

.amountInputWrap:focus-within {
  border-color: #8dbbfb;
  box-shadow: 0 0 0 3px rgba(9, 104, 255, .08);
}

.amountHint {
  margin: 0;
  color: #d97706;
  font-size: 14px;
}

.paymentMethods {
  display: grid;
  grid-template-columns: repeat(2, minmax(240px, 1fr));
  gap: 18px 64px;
}

.payMethod {
  min-height: 60px;
  border: 1px solid #d3e1f4;
  border-radius: 8px;
  background: white;
  color: #24456d;
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 0 22px;
  transition: border-color .16s ease, box-shadow .16s ease, background .16s ease;
}

.payMethod.active {
  border-color: var(--blue);
  background: #f8fbff;
  box-shadow: inset 0 0 0 1px var(--blue);
}

.payMethod.unavailable {
  opacity: .62;
}

.methodRadio {
  width: 22px;
  height: 22px;
  border: 2px solid #d6e3f4;
  border-radius: 50%;
  background: white;
  box-shadow: inset 0 0 0 4px white;
}

.payMethod.active .methodRadio {
  border-color: var(--blue);
  background: var(--blue);
}

.methodLogo,
.miniLogo {
  width: 32px;
  height: 32px;
  border-radius: 7px;
  display: inline-grid;
  place-items: center;
  flex: none;
  color: white;
  background: var(--blue);
  font-weight: 900;
  line-height: 1;
}

.methodLogo.wechat,
.miniLogo.wechat {
  background: #07c160;
  border-radius: 50%;
}

.methodLogo.stripe,
.miniLogo.stripe {
  background: #635bff;
}

.methodLogo.airwallex,
.miniLogo.airwallex {
  background: #612fff;
}

.methodName {
  font-weight: 700;
}

.payMethod small {
  margin-left: auto;
  color: #7186a6;
}

.recordsSection {
  padding: 0 0 10px;
}

.sectionHead {
  padding: 18px 24px 8px;
}

.recordTableWrap {
  margin: 0 0 0;
}

.recordTable {
  min-width: 900px;
}

.methodCell,
.methodSummary {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.miniLogo {
  width: 23px;
  height: 23px;
  border-radius: 5px;
  font-size: 13px;
}

.miniLogo.wechat {
  border-radius: 50%;
}

.tableAction {
  color: var(--blue);
  font-weight: 700;
}

.summaryRows {
  display: grid;
  gap: 0;
}

.summaryRows p {
  min-height: 48px;
  margin: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  border-bottom: 1px dashed #d7e4f4;
}

.summaryRows b {
  color: #10244a;
  font-size: 16px;
}

.summaryRows .teal {
  color: #0aa4b4;
}

.summaryRows .strongRow b {
  color: var(--blue);
  font-size: 20px;
}

.rechargeButton {
  min-height: 62px;
  margin-top: 8px;
  font-size: 20px;
}

.full {
  width: 100%;
}

.arrivalHint {
  margin: 16px 0 0;
  color: #8a9ab2;
  text-align: center;
}

.confirmContent { padding: 0; }
.confirmPayButton { min-width: 210px; }

.modalSummary {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0;
  border-bottom: 1px solid #e5eef9;
}

.modalSummary p {
  min-height: 78px;
  margin: 0;
  display: grid;
  align-content: center;
  gap: 6px;
  padding: 0 24px;
  border-right: 1px solid #e5eef9;
}

.modalSummary p:last-child {
  border-right: 0;
}

.modalSummary span {
  color: #526b90;
  font-size: 13px;
}

.modalSummary strong {
  color: var(--blue);
  font-size: 18px;
}

.paymentFrameBox {
  min-height: 420px;
  background: #f6faff;
}

.paymentFrameBox iframe {
  width: 100%;
  height: 100%;
  min-height: 420px;
  border: 0;
  background: white;
}

.paymentPayload {
  min-height: 360px;
  display: grid;
  place-items: center;
  align-content: center;
  gap: 14px;
  padding: 34px;
  color: #526b90;
  text-align: center;
}

.paymentPayload strong {
  color: #10244a;
  font-size: 20px;
}

.paymentPayload p {
  margin: 0;
}

.qrPlaceholder {
  width: 84px;
  height: 84px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  color: var(--blue);
  background: #edf6ff;
}

.paymentPayload .copyBox {
  width: min(520px, 100%);
  text-align: left;
}

.paymentDialogActions {
  min-height: 76px;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 12px;
  padding-top: 18px;
  border-top: 1px solid #e5eef9;
}

@media (max-width: 1120px) {
  .amountGrid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .balanceHero {
    grid-template-columns: 1fr;
    gap: 20px;
  }

  .heroChart {
    justify-content: center;
  }
}

@media (max-width: 760px) {
  .amountGrid,
  .paymentMethods,
  .modalSummary {
    grid-template-columns: 1fr;
  }

  .customAmount {
    grid-template-columns: 1fr;
  }

  .balanceHero {
    padding: 22px;
  }

  .balanceCopy strong {
    font-size: 42px;
  }

  .modalSummary p {
    border-right: 0;
    border-bottom: 1px solid #e5eef9;
  }

  .modalSummary p:last-child {
    border-bottom: 0;
  }

}

/* Recharge flow redesign: amount first, payment method in the next-step dialog. */
.rechargePage {
  max-width: 1440px;
}

.rechargeIntro {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 28px;
  margin: 4px 0 24px;
}

.eyebrow {
  width: max-content;
  height: auto;
  display: inline-flex;
  margin-bottom: 8px;
  border: 0;
  border-radius: 0;
  padding: 0;
  color: #3779d7;
  background: transparent;
  font-size: 12px;
  font-weight: 800;
  letter-spacing: .13em;
}

.rechargeIntro h2 {
  margin: 0;
  color: #10213d;
  font-size: clamp(26px, 2.3vw, 36px);
  letter-spacing: -.035em;
}

.rechargeIntro p {
  margin: 9px 0 0;
  color: #6d7f98;
  font-size: 15px;
}

.stepOverview {
  display: flex;
  align-items: center;
  gap: 10px;
  color: #8b9ab0;
  font-size: 13px;
  font-weight: 700;
  white-space: nowrap;
}

.stepOverview span {
  display: inline-flex;
  align-items: center;
  gap: 7px;
}

.stepOverview b {
  width: 26px;
  height: 26px;
  border: 1px solid #dbe5f2;
  border-radius: 50%;
  display: grid;
  place-items: center;
  color: #7d8da4;
  background: #fff;
  font-size: 12px;
}

.stepOverview .active { color: #1469db; }
.stepOverview .active b { color: #fff; background: #1672e6; border-color: #1672e6; }
.stepOverview i { width: 36px; height: 1px; background: #dbe5f2; }

.rechargeLayout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 310px;
  align-items: start;
  gap: 24px;
}

.rechargeMain { gap: 24px; }

.purchaseSection,
.redeemSection,
.recordsSection,
.balanceHero,
.rechargeGuide {
  border: 1px solid #e1e8f1;
  border-radius: 18px;
  background: #fff;
  box-shadow: 0 12px 34px rgba(35, 63, 98, .06);
}

.purchaseSection {
  padding: 28px;
}

.purchaseHead,
.dialogSectionTitle {
  display: flex;
  align-items: flex-start;
  gap: 13px;
}

.purchaseHead { margin-bottom: 24px; }

.stepBadge {
  min-width: 34px;
  height: 34px;
  border-radius: 10px;
  display: grid;
  place-items: center;
  color: #1168da;
  background: #eaf3ff;
  font-size: 12px;
  font-weight: 900;
}

.purchaseHead h2,
.dialogSectionTitle h3 {
  margin: 0;
  color: #142642;
  font-size: 20px;
}

.purchaseHead p,
.dialogSectionTitle p {
  margin: 5px 0 0;
  color: #7b8ba1;
  font-size: 14px;
}

.amountGrid {
  grid-template-columns: repeat(auto-fill, minmax(220px, 268px));
  gap: 14px;
}

.amountCard {
  min-height: 230px;
  overflow: hidden;
  border: 1px solid #dfe7f1;
  border-radius: 16px;
  padding: 18px;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  justify-content: flex-start;
  text-align: left;
  background: #fff;
  box-shadow: none;
}

.amountCard:hover {
  transform: translateY(-2px);
  border-color: #9fc3f2;
  box-shadow: 0 12px 28px rgba(34, 105, 194, .10);
}

.amountCard.active {
  border-color: #1672e6;
  background: linear-gradient(155deg, #f9fcff 0%, #eef6ff 100%);
  box-shadow: inset 0 0 0 1px #1672e6, 0 12px 28px rgba(22, 114, 230, .11);
}

.cardCheck {
  position: absolute;
  top: 14px;
  right: 14px;
  width: 24px;
  height: 24px;
  border: 1px solid #dbe5f1;
  border-radius: 50%;
  display: grid;
  place-items: center;
  color: transparent;
  background: #fff;
}

.amountCard.active .cardCheck {
  color: #fff;
  border-color: #1672e6;
  background: #1672e6;
}

.cardType {
  color: #74869f;
  font-size: 12px;
  font-weight: 700;
  letter-spacing: .04em;
}

.cardTopline {
  width: 100%;
  padding-right: 34px;
  display: flex;
  align-items: center;
  gap: 8px;
}

.cardTopline .cardType { margin-top: 0; }

.amountCard em {
  margin-top: 14px;
  padding-right: 32px;
  color: #172842;
  font-size: 17px;
}

.amountCard strong {
  margin-top: 10px;
  color: #1168da;
  font-size: 31px;
  letter-spacing: -.035em;
}

.amountCard .planMeta {
  margin-top: 10px;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: #536c8e;
  font-size: 13px;
}

.amountCard p {
  width: auto;
  min-height: 0;
  margin: auto 0 0;
  padding: 18px 0 0;
  place-items: initial;
  color: #718198;
  background: transparent;
  font-size: 13px;
  overflow-wrap: anywhere;
}

.recommendBadge {
  position: static;
  margin-left: auto;
  flex: none;
  height: 24px;
  border-radius: 999px;
  color: #1269d9;
  background: #e6f1ff;
  font-size: 12px;
}

.customAmount {
  margin-top: 14px;
  border: 1px solid #dfe7f1;
  border-radius: 14px;
  padding: 15px 16px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  background: #fbfcfe;
  transition: border-color .16s ease, box-shadow .16s ease, background .16s ease;
}

.customAmount.active {
  border-color: #1672e6;
  background: #f5f9ff;
  box-shadow: inset 0 0 0 1px #1672e6;
}

.customAmountCopy,
.customAmountCopy > span:last-child {
  display: flex;
  align-items: center;
}

.customAmountCopy { gap: 12px; }
.customAmountCopy > span:last-child { align-items: flex-start; flex-direction: column; gap: 3px; }
.customAmountCopy strong { color: #1c304d; font-size: 15px; }
.customAmountCopy small { color: #7b8ba1; }

.customIcon {
  width: 40px;
  height: 40px;
  border-radius: 12px;
  display: grid;
  place-items: center;
  color: #1672e6;
  background: #e8f2ff;
}

.amountInputWrap {
  width: min(330px, 46%);
  height: 48px;
  border-radius: 10px;
  background: #fff;
}

.amountInputWrap > span {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
}

.amountInputWrap b { width: 44px; color: #1672e6; }
.amountInputWrap input { padding: 0 12px 0 0; font-size: 16px; font-weight: 700; }

.amountHint {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-top: 12px;
}

.checkoutBar {
  margin-top: 22px;
  border-radius: 14px;
  padding: 13px 14px 13px 18px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  background: #f3f7fc;
}

.selectionSummary {
  min-width: 0;
  display: grid;
  grid-template-columns: auto 1fr;
  align-items: center;
  column-gap: 8px;
}

.selectionSummary span {
  grid-column: 1 / -1;
  color: #7b8ba1;
  font-size: 12px;
}

.selectionSummary strong {
  min-width: 0;
  overflow: hidden;
  color: #253a58;
  font-size: 14px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.selectionSummary b { color: #1168da; font-size: 18px; }

.continueButton {
  min-width: 246px;
  min-height: 48px;
  border-radius: 11px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  font-size: 15px;
}

.purchaseFootnote {
  margin-top: 14px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 24px;
  color: #8291a5;
  font-size: 12px;
}

.purchaseFootnote span { display: inline-flex; align-items: center; gap: 6px; }
.purchaseFootnote svg { color: #3c8b67; }

.rechargeSidebar {
  display: grid;
  gap: 18px;
}

.balanceHero {
  min-height: 0;
  display: block;
  overflow: hidden;
  padding: 24px;
  color: #fff;
  border: 0;
  background:
    radial-gradient(circle at 94% 8%, rgba(255, 255, 255, .18), transparent 32%),
    linear-gradient(145deg, #176fdf 0%, #0c54bd 100%);
  box-shadow: 0 18px 38px rgba(25, 99, 194, .20);
}

.walletIcon {
  width: 44px;
  height: 44px;
  margin-bottom: 26px;
  border-radius: 13px;
  display: grid;
  place-items: center;
  color: #fff;
  background: rgba(255, 255, 255, .15);
  box-shadow: inset 0 0 0 1px rgba(255, 255, 255, .18);
}

.balanceHero > span { color: rgba(255, 255, 255, .72); font-size: 13px; }
.balanceHero > strong { display: block; margin: 7px 0 24px; font-size: 38px; letter-spacing: -.045em; }

.balanceStats {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.balanceStats p {
  margin: 0;
  display: grid;
  gap: 4px;
}

.balanceStats span { color: rgba(255, 255, 255, .62); font-size: 11px; }
.balanceStats b { color: #fff; font-size: 14px; }

.balanceMeter {
  height: 5px;
  margin-top: 24px;
  overflow: hidden;
  border-radius: 999px;
  background: rgba(255, 255, 255, .18);
}

.balanceMeter span { height: 100%; display: block; border-radius: inherit; background: #8be6cf; }
.balanceHero > small { display: block; margin-top: 8px; color: rgba(255, 255, 255, .62); font-size: 11px; }

.rechargeGuide { padding: 20px; }
.guideIcon { width: 38px; height: 38px; border-radius: 11px; display: grid; place-items: center; color: #23815f; background: #e8f7f1; }
.rechargeGuide > div { margin-top: 14px; }
.rechargeGuide strong { color: #20344f; font-size: 14px; }
.rechargeGuide p { margin: 7px 0 0; color: #76869b; font-size: 13px; line-height: 1.55; }
.rechargeGuide ul { margin: 18px 0 0; padding: 16px 0 0; display: grid; gap: 10px; border-top: 1px solid #edf1f6; list-style: none; }
.rechargeGuide li { display: flex; align-items: center; gap: 7px; color: #61738d; font-size: 12px; }
.rechargeGuide li svg { color: #2b9a70; }

.recordsSection { overflow: hidden; padding: 0; }
.redeemSection { overflow: hidden; }
.sectionHead { padding: 22px 24px 16px; }
.recordsSection .sectionHead {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 18px;
}
.sectionHead h2 { font-size: 18px; }
.sectionHead p { margin: 5px 0 0; color: #8291a5; font-size: 13px; }
.recordTabs {
  flex: none;
  display: inline-flex;
  gap: 3px;
  border: 1px solid #e1e8f1;
  border-radius: 11px;
  padding: 3px;
  background: #f4f7fb;
}
.recordTabs button {
  min-width: 92px;
  min-height: 36px;
  border: 0;
  border-radius: 8px;
  padding: 0 13px;
  color: #667a94;
  background: transparent;
  font-size: 13px;
  font-weight: 700;
}
.recordTabs button:hover { color: #1269d9; background: #eaf3ff; }
.recordTabs button.active {
  color: #1168da;
  background: #fff;
  box-shadow: 0 2px 8px rgba(35, 63, 98, .1);
}
.recordTabs button:focus-visible {
  outline: 2px solid #1672e6;
  outline-offset: 2px;
}
.redeemForm {
  padding: 0 24px 24px;
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: end;
  gap: 10px;
}
.redeemForm label {
  grid-column: 1 / -1;
  color: #526b90;
  font-size: 13px;
  font-weight: 700;
}
.redeemForm .input { min-width: 0; }
.redeemForm .primary { min-width: 112px; }
.recordTableWrap { border-top: 1px solid #edf1f6; }
.redemptionTable { min-width: 720px; }
.redemptionType {
  display: inline-flex;
  align-items: center;
  min-height: 26px;
  border-radius: 999px;
  padding: 0 9px;
  color: #315c91;
  background: #eef5fd;
  font-size: 12px;
  font-weight: 700;
  white-space: nowrap;
}
.redemptionAmount { white-space: nowrap; }
.redemptionAmount.positive { color: #147457; }
.redemptionAmount.negative { color: #b33a3a; }
.redemptionAmount.neutral { color: #315c91; }
.redemptionDetail {
  display: inline-block;
  max-width: 360px;
  overflow: hidden;
  color: #61738d;
  text-overflow: ellipsis;
  vertical-align: middle;
  white-space: nowrap;
}

.checkoutDialogLayout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 290px;
  gap: 28px;
}

.dialogSectionTitle { margin-bottom: 18px; }
.dialogSectionTitle h3 { font-size: 17px; }

.dialogMethods .paymentMethods {
  grid-template-columns: 1fr;
  gap: 10px;
}

.payMethod {
  min-height: 70px;
  border-radius: 13px;
  padding: 0 16px;
  gap: 12px;
  text-align: left;
}

.payMethod:hover:not(:disabled) { border-color: #9fc3f2; background: #f9fbff; }
.payMethod.active { border-color: #1672e6; background: #f3f8ff; box-shadow: inset 0 0 0 1px #1672e6; }
.payMethod.unavailable { cursor: not-allowed; opacity: .46; }

.payMethod .methodName {
  min-width: 0;
  display: grid;
  gap: 3px;
}

.payMethod .methodName strong { color: #20344f; font-size: 14px; }
.payMethod .methodName small { margin: 0; color: #8090a6; font-size: 12px; font-weight: 500; }

.payMethod .methodRadio {
  width: 21px;
  height: 21px;
  margin-left: auto;
  display: grid;
  place-items: center;
  box-shadow: none;
}

.payMethod .methodRadio i { width: 9px; height: 9px; border-radius: 50%; background: transparent; }
.payMethod.active .methodRadio { border-color: #1672e6; background: #fff; }
.payMethod.active .methodRadio i { background: #1672e6; }

.checkoutSummaryCard {
  align-self: start;
  border: 1px solid #e0e8f2;
  border-radius: 15px;
  padding: 20px;
  background: #f8fafc;
}

.summaryLabel { color: #7c8ca2; font-size: 12px; font-weight: 700; }
.summaryProduct { display: block; margin-top: 9px; color: #20344f; font-size: 16px; }
.summaryPrice { margin-top: 5px; color: #1168da; font-size: 28px; font-weight: 800; letter-spacing: -.035em; }

.checkoutSummaryCard .summaryRows { margin-top: 18px; border-top: 1px solid #e1e8f1; }
.checkoutSummaryCard .summaryRows p { min-height: 39px; font-size: 12px; }
.checkoutSummaryCard .summaryRows span { color: #7c8ca2; }
.checkoutSummaryCard .summaryRows b { color: #344a67; font-size: 12px; }

.summaryTotal {
  margin-top: 14px;
  padding-top: 15px;
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
  border-top: 1px solid #dce5ef;
}

.summaryTotal span { color: #667a94; font-size: 12px; }
.summaryTotal strong { color: #1168da; font-size: 21px; }
.checkoutSummaryCard .arrivalHint { margin: 16px 0 0; display: flex; align-items: center; gap: 5px; color: #47836b; font-size: 11px; text-align: left; }
.confirmPayButton { min-width: 220px; display: inline-flex; align-items: center; justify-content: center; gap: 7px; }

:global(:root[data-theme="dark"] .rechargeIntro h2),
:global(:root[data-theme="dark"] .purchaseHead h2),
:global(:root[data-theme="dark"] .sectionHead h2),
:global(:root[data-theme="dark"] .dialogSectionTitle h3),
:global(:root[data-theme="dark"] .customAmountCopy strong),
:global(:root[data-theme="dark"] .rechargeGuide strong),
:global(:root[data-theme="dark"] .selectionSummary strong),
:global(:root[data-theme="dark"] .payMethod .methodName strong),
:global(:root[data-theme="dark"] .summaryProduct) { color: #e8f1fc; }

:global(:root[data-theme="dark"] .rechargeIntro p),
:global(:root[data-theme="dark"] .purchaseHead p),
:global(:root[data-theme="dark"] .dialogSectionTitle p),
:global(:root[data-theme="dark"] .customAmountCopy small),
:global(:root[data-theme="dark"] .rechargeGuide p),
:global(:root[data-theme="dark"] .rechargeGuide li),
:global(:root[data-theme="dark"] .sectionHead p) { color: #9eb0c7; }

:global(:root[data-theme="dark"] .purchaseSection),
:global(:root[data-theme="dark"] .redeemSection),
:global(:root[data-theme="dark"] .recordsSection),
:global(:root[data-theme="dark"] .rechargeGuide) {
  color: #d8e5f5;
  border-color: #2a3e58;
  background: #101f33;
  box-shadow: 0 14px 34px rgba(0, 0, 0, .2);
}

:global(:root[data-theme="dark"] .amountCard),
:global(:root[data-theme="dark"] .customAmount),
:global(:root[data-theme="dark"] .payMethod) {
  color: #d8e5f5;
  border-color: #304761;
  background: #13263d;
}

:global(:root[data-theme="dark"] .amountCard:hover),
:global(:root[data-theme="dark"] .payMethod:hover:not(:disabled)) {
  border-color: #537ba8;
  background: #172d48;
  box-shadow: 0 12px 28px rgba(0, 0, 0, .18);
}

:global(:root[data-theme="dark"] .amountCard.active),
:global(:root[data-theme="dark"] .customAmount.active),
:global(:root[data-theme="dark"] .payMethod.active) {
  border-color: #69a7ee;
  background: #193653;
  box-shadow: inset 0 0 0 1px #69a7ee;
}

:global(:root[data-theme="dark"] .eyebrow),
:global(:root[data-theme="dark"] .stepOverview .active),
:global(:root[data-theme="dark"] .amountCard strong),
:global(:root[data-theme="dark"] .amountInputWrap b),
:global(:root[data-theme="dark"] .selectionSummary b),
:global(:root[data-theme="dark"] .summaryPrice),
:global(:root[data-theme="dark"] .summaryTotal strong) { color: #7db5ff; }

:global(:root[data-theme="dark"] .cardType),
:global(:root[data-theme="dark"] .amountCard .planMeta),
:global(:root[data-theme="dark"] .selectionSummary span),
:global(:root[data-theme="dark"] .purchaseFootnote),
:global(:root[data-theme="dark"] .summaryLabel),
:global(:root[data-theme="dark"] .checkoutSummaryCard .summaryRows span),
:global(:root[data-theme="dark"] .summaryTotal span),
:global(:root[data-theme="dark"] .payMethod .methodName small) { color: #a4b6cc; }

:global(:root[data-theme="dark"] .amountCard em) { color: #e8f1fc; }
:global(:root[data-theme="dark"] .amountCard p) { color: #9dafc6; background: transparent; }
:global(:root[data-theme="dark"] .stepBadge) { color: #8bbcff; background: #193754; }
:global(:root[data-theme="dark"] .recommendBadge) { color: #9cc8ff; background: #1c3d61; }
:global(:root[data-theme="dark"] .customIcon) { color: #75b2ff; background: #193754; }
:global(:root[data-theme="dark"] .amountInputWrap) { border-color: #36506d; background: #0d1b2d; }
:global(:root[data-theme="dark"] .amountInputWrap input) { color: #e8f1fc; }
:global(:root[data-theme="dark"] .guideIcon) { color: #62d6b5; background: #153b39; }
:global(:root[data-theme="dark"] .checkoutBar),
:global(:root[data-theme="dark"] .checkoutSummaryCard) { color: #d8e5f5; border-color: #2b425d; background: #0d1b2d; }
:global(:root[data-theme="dark"] .rechargeGuide ul),
:global(:root[data-theme="dark"] .recordTableWrap),
:global(:root[data-theme="dark"] .checkoutSummaryCard .summaryRows),
:global(:root[data-theme="dark"] .summaryTotal) { border-color: #2a3e58; }
:global(:root[data-theme="dark"] .redeemForm label) { color: #a7b9cf; }
:global(:root[data-theme="dark"] .stepOverview b) { color: #9dafc6; border-color: #344c68; background: #12263e; }
:global(:root[data-theme="dark"] .stepOverview i) { background: #344c68; }
:global(:root[data-theme="dark"] .stepOverview .active b) { color: #f5f9ff; border-color: #5798e7; background: #2877ce; }
:global(:root[data-theme="dark"] .cardCheck) { border-color: #3b536f; background: #13263d; }
:global(:root[data-theme="dark"] .amountCard.active .cardCheck) { color: #fff; border-color: #69a7ee; background: #2877ce; }
:global(:root[data-theme="dark"] .payMethod .methodRadio) { border-color: #48617e; background: #13263d; box-shadow: inset 0 0 0 4px #13263d; }
:global(:root[data-theme="dark"] .payMethod.active .methodRadio) { border-color: #69a7ee; background: #13263d; }
:global(:root[data-theme="dark"] .payMethod.active .methodRadio i) { background: #69a7ee; }
:global(:root[data-theme="dark"] .summaryRows b) { color: #d8e5f5; }
:global(:root[data-theme="dark"] .checkoutSummaryCard .arrivalHint) { color: #6fcdae; }
:global(:root[data-theme="dark"] .recordTabs) { border-color: #304761; background: #0d1b2d; }
:global(:root[data-theme="dark"] .recordTabs button) { color: #a4b6cc; }
:global(:root[data-theme="dark"] .recordTabs button:hover) { color: #b7d8ff; background: #193754; }
:global(:root[data-theme="dark"] .recordTabs button.active) {
  color: #9cc8ff;
  background: #193653;
  box-shadow: 0 2px 8px rgba(0, 0, 0, .24);
}
:global(:root[data-theme="dark"] .redemptionType) { color: #a9d0ff; background: #193754; }
:global(:root[data-theme="dark"] .redemptionAmount.positive) { color: #75d8b7; }
:global(:root[data-theme="dark"] .redemptionAmount.negative) { color: #ff9b9b; }
:global(:root[data-theme="dark"] .redemptionAmount.neutral) { color: #9cc8ff; }
:global(:root[data-theme="dark"] .redemptionDetail) { color: #b0bfd2; }

@media (max-width: 1040px) {
  .rechargeLayout { grid-template-columns: minmax(0, 1fr); }
  .rechargeSidebar { grid-template-columns: minmax(0, .9fr) minmax(0, 1.1fr); }
  .walletIcon { margin-bottom: 18px; }
  .rechargeGuide { min-height: 100%; }
}

@media (max-width: 760px) {
  .rechargeIntro { align-items: flex-start; flex-direction: column; }
  .stepOverview { width: 100%; justify-content: flex-start; }
  .stepOverview i { flex: 1; max-width: 48px; }
  .purchaseSection { padding: 20px; }
  .redeemForm { grid-template-columns: 1fr; padding: 0 20px 20px; }
  .recordsSection .sectionHead { align-items: stretch; flex-direction: column; }
  .recordTabs { width: 100%; }
  .recordTabs button { min-width: 0; flex: 1; }
  .redeemForm .primary { width: 100%; }
  .amountGrid { grid-template-columns: 1fr; }
  .amountCard { width: 100%; min-height: 210px; }
  .customAmount { align-items: stretch; flex-direction: column; }
  .amountInputWrap { width: 100%; }
  .checkoutBar { align-items: stretch; flex-direction: column; }
  .continueButton { width: 100%; min-width: 0; }
  .purchaseFootnote { align-items: flex-start; flex-direction: column; gap: 8px; }
  .rechargeSidebar { grid-template-columns: 1fr; }
  .checkoutDialogLayout { grid-template-columns: 1fr; }
  .checkoutSummaryCard { order: -1; }
}

@media (max-width: 520px) {
  .rechargeIntro h2 { font-size: 27px; }
  .stepOverview { font-size: 12px; }
  .purchaseHead { align-items: flex-start; }
  .purchaseHead h2 { font-size: 18px; }
  .balanceHero { padding: 22px; }
}
</style>
