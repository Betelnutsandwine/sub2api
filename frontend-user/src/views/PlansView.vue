<script setup lang="ts">
import { computed, ref } from 'vue'
import UserShell from '@/components/UserShell.vue'
import Panel from '@/components/Panel.vue'
import StateBlock from '@/components/StateBlock.vue'
import AppIcon from '@/components/AppIcon.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import { financeApi, paymentApi, subscriptionApi } from '@/api'
import { useNotificationStore } from '@/stores/notifications'
import type { WalletSummary } from '@/api/finance'
import type { CheckoutInfo, CreateOrderResult, MethodLimits, PaymentPlan, UserSubscription } from '@/types'
import { dateOnly, errorMessage, money } from '@/utils/format'

const notification = useNotificationStore()
const checkout = ref<CheckoutInfo | null>(null)
const walletSummary = ref<WalletSummary | null>(null)
const loading = ref(true)
const error = ref('')
const selectedPlan = ref<PaymentPlan | null>(null)
const selectedPayment = ref('cash_wallet')
const purchasing = ref(false)
const purchaseError = ref('')
const confirmOpen = ref(false)
const paymentOpen = ref(false)
const paymentResult = ref<CreateOrderResult | null>(null)
const idempotencyKey = ref('')
const subscriptions = ref<UserSubscription[]>([])
const subscriptionsLoading = ref(true)
const subscriptionsError = ref('')

const plans = computed(() => checkout.value?.plans || [])
const methods = computed<MethodLimits[]>(() => Object.values(checkout.value?.methods || {}))
const cashBalance = computed(() => Number(walletSummary.value?.cash_wallet.available || 0))
const cashWalletAmount = computed(() => subscriptionAmountForCurrency('CNY'))
const hasEnoughBalance = computed(() => Boolean(selectedPlan.value && walletSummary.value && cashBalance.value >= cashWalletAmount.value))
const selectedMethod = computed(() => methods.value.find((method) => method.payment_type === selectedPayment.value) || null)
const paymentAmount = computed(() => {
  if (!selectedPlan.value) return 0
  const currency = selectedMethod.value?.currency?.toUpperCase() || 'USD'
  const rate = Number(checkout.value?.subscription_usd_to_cny_rate || 0)
  return currency === 'CNY' && rate > 0 ? roundMoney(selectedPlan.value.price * rate) : selectedPlan.value.price
})
const feeAmount = computed(() => roundMoney(paymentAmount.value * Number(checkout.value?.recharge_fee_rate || 0) / 100))
const totalPayment = computed(() => roundMoney(paymentAmount.value + feeAmount.value))
const canSubmit = computed(() => {
  if (!selectedPlan.value || purchasing.value) return false
  if (selectedPayment.value === 'cash_wallet') return hasEnoughBalance.value
  if (!selectedMethod.value) return false
  return amountFitsMethod(paymentAmount.value, selectedMethod.value)
})
const activeSubscriptions = computed(() => subscriptions.value.filter((subscription) => subscription.status === 'active').length)

interface SubscriptionQuota {
  label: string
  used: number
  limit: number
  percentage: number
}

function roundMoney(value: number): number {
  return Math.round((Number(value) || 0) * 100) / 100
}

function subscriptionAmountForCurrency(currency: string): number {
  if (!selectedPlan.value) return 0
  const rate = Number(checkout.value?.subscription_usd_to_cny_rate || 0)
  return currency.toUpperCase() === 'CNY' && rate > 0 ? roundMoney(selectedPlan.value.price * rate) : selectedPlan.value.price
}

function formatCurrency(value: number, currency = 'USD'): string {
  const normalized = currency.toUpperCase()
  const symbol = normalized === 'CNY' ? '¥' : normalized === 'USD' ? '$' : `${normalized} `
  return `${symbol}${Number(value || 0).toFixed(2)}`
}

function validity(plan: PaymentPlan): string {
  const unit = ({ day: '天', days: '天', week: '周', weeks: '周', month: '个月', months: '个月', year: '年', years: '年' } as Record<string, string>)[plan.validity_unit] || plan.validity_unit
  return `${plan.validity_days} ${unit}`
}

function planFeatures(plan: PaymentPlan): string[] {
  const features = [...(plan.features || [])]
  if (plan.daily_limit_usd) features.unshift(`每日额度 ${money(plan.daily_limit_usd)}`)
  else if (plan.weekly_limit_usd) features.unshift(`每周额度 ${money(plan.weekly_limit_usd)}`)
  else if (plan.monthly_limit_usd) features.unshift(`每月额度 ${money(plan.monthly_limit_usd)}`)
  if (!features.length && plan.description) features.push(plan.description)
  if (!features.length) features.push('套餐权益以后台配置为准')
  return features.slice(0, 7)
}

function methodLabel(type: string): string {
  const value = type.toLowerCase()
  if (value.includes('alipay')) return '支付宝'
  if (value.includes('wxpay') || value.includes('wechat')) return '微信支付'
  if (value.includes('stripe')) return 'Stripe'
  if (value.includes('airwallex')) return 'Airwallex'
  if (value.includes('easypay')) return '易支付'
  return type
}

function amountFitsMethod(amount: number, method: MethodLimits): boolean {
  return (!method.single_min || amount >= method.single_min) && (!method.single_max || amount <= method.single_max)
}

function subscriptionStatusLabel(status: string): string {
  return ({ active: '使用中', expired: '已到期', suspended: '已暂停', revoked: '已撤销' } as Record<string, string>)[status] || status
}

function subscriptionStatusTone(status: string): string {
  return ['active', 'expired', 'suspended'].includes(status) ? status : 'inactive'
}

function subscriptionQuotas(subscription: UserSubscription): SubscriptionQuota[] {
  const definitions = [
    { label: '每日额度', used: subscription.daily_usage_usd, limit: subscription.group?.daily_limit_usd },
    { label: '每周额度', used: subscription.weekly_usage_usd, limit: subscription.group?.weekly_limit_usd },
    { label: '每月额度', used: subscription.monthly_usage_usd, limit: subscription.group?.monthly_limit_usd }
  ]
  return definitions
    .filter((item): item is { label: string; used: number; limit: number } => Number(item.limit) > 0)
    .map((item) => ({
      label: item.label,
      used: Number(item.used || 0),
      limit: Number(item.limit),
      percentage: Math.min(100, Math.max(0, Number(item.used || 0) / Number(item.limit) * 100))
    }))
}

function expiresText(subscription: UserSubscription): string {
  if (subscription.status !== 'active') return dateOnly(subscription.expires_at)
  const remaining = Math.max(0, Math.ceil((new Date(subscription.expires_at).getTime() - Date.now()) / 86400000))
  return `${dateOnly(subscription.expires_at)}（剩余 ${remaining} 天）`
}

function createIdempotencyKey(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') return `plan-${crypto.randomUUID()}`
  return `plan-${Date.now()}-${Math.random().toString(36).slice(2, 14)}`
}

function openPurchase(plan: PaymentPlan) {
  selectedPlan.value = plan
  selectedPayment.value = walletSummary.value ? 'cash_wallet' : (methods.value[0]?.payment_type || 'cash_wallet')
  purchaseError.value = ''
  paymentResult.value = null
  idempotencyKey.value = createIdempotencyKey()
  confirmOpen.value = true
}

function closeConfirm() {
  if (!purchasing.value) confirmOpen.value = false
}

async function purchase() {
  const plan = selectedPlan.value
  if (!plan || !canSubmit.value) return
  purchasing.value = true
  purchaseError.value = ''
  try {
    if (selectedPayment.value === 'cash_wallet') {
      const result = await paymentApi.purchasePlanWithCashWallet(plan.id, idempotencyKey.value)
      const [refreshedSummary] = await Promise.all([
        financeApi.getWalletSummary().catch(() => null),
        loadSubscriptions()
      ])
      if (refreshedSummary) walletSummary.value = refreshedSummary
      confirmOpen.value = false
      notification.success(`${result.extended ? '套餐续期' : '套餐开通'}成功，有效期至 ${dateOnly(result.subscription_expires_at)}`)
      return
    }
    paymentResult.value = await paymentApi.createOrder({
      payment_type: selectedPayment.value,
      amount: plan.price,
      order_type: 'subscription',
      plan_id: plan.id,
      return_url: `${window.location.origin}/plans`,
      payment_source: 'frontend-user-plans'
    })
    confirmOpen.value = false
    paymentOpen.value = true
  } catch (err) {
    purchaseError.value = errorMessage(err)
  } finally {
    purchasing.value = false
  }
}

async function loadSubscriptions() {
  subscriptionsLoading.value = true
  subscriptionsError.value = ''
  try {
    subscriptions.value = await subscriptionApi.list()
  } catch (err) {
    subscriptionsError.value = errorMessage(err)
  } finally {
    subscriptionsLoading.value = false
  }
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [info, summary] = await Promise.all([
      paymentApi.checkoutInfo(),
      financeApi.getWalletSummary().catch(() => null)
    ])
    checkout.value = info
    walletSummary.value = summary
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    loading.value = false
  }
}

void load()
void loadSubscriptions()
</script>

<template>
  <UserShell top-title="套餐中心">
    <template #topbar-actions>
      <RouterLink class="secondary topbarLink" to="/recharge"><AppIcon name="plus" :size="17" />充值资金钱包</RouterLink>
    </template>
    <main class="plansPage">
      <Panel v-if="loading"><StateBlock type="loading" title="正在加载套餐" /></Panel>
      <Panel v-else-if="error"><StateBlock type="error" title="套餐加载失败" :message="error" @retry="load" /></Panel>
      <template v-else>
        <header class="plansHero">
          <div>
            <span>SUBSCRIPTION PLANS</span>
            <h2>选择适合你的套餐</h2>
            <p>套餐购买已从充值中独立出来，可用资金钱包余额或在线直接支付开通。</p>
          </div>
          <aside>
            <small>资金钱包余额</small>
            <strong>{{ formatCurrency(cashBalance, 'CNY') }}</strong>
            <RouterLink to="/recharge">余额不足？去充值</RouterLink>
          </aside>
        </header>

        <section class="myPlansSection" aria-label="我的套餐">
          <header class="sectionHeading">
            <div>
              <span>MY PLANS</span>
              <h2>我的套餐</h2>
            </div>
            <small v-if="subscriptions.length">共 {{ subscriptions.length }} 个套餐 · {{ activeSubscriptions }} 个使用中</small>
          </header>
          <Panel v-if="subscriptionsLoading" class="myPlansState"><StateBlock type="loading" title="正在加载我的套餐" /></Panel>
          <Panel v-else-if="subscriptionsError" class="myPlansState"><StateBlock type="error" title="我的套餐加载失败" :message="subscriptionsError" @retry="loadSubscriptions" /></Panel>
          <StateBlock v-else-if="!subscriptions.length" title="还没有购买套餐" message="从下方选择套餐，购买成功后会显示在这里。" />
          <div v-else class="ownedPlanGrid">
            <article v-for="subscription in subscriptions" :key="subscription.id" class="ownedPlanCard" :class="subscriptionStatusTone(subscription.status)">
              <header>
                <div>
                  <small>套餐 #{{ subscription.id }}</small>
                  <h3>{{ subscription.group?.name || `分组套餐 #${subscription.group_id}` }}</h3>
                </div>
                <span class="subscriptionStatus" :class="subscriptionStatusTone(subscription.status)">{{ subscriptionStatusLabel(subscription.status) }}</span>
              </header>
              <dl>
                <div><dt>生效时间</dt><dd>{{ dateOnly(subscription.starts_at) }}</dd></div>
                <div><dt>到期时间</dt><dd>{{ expiresText(subscription) }}</dd></div>
              </dl>
              <div v-if="subscriptionQuotas(subscription).length" class="ownedQuotaList">
                <div v-for="quota in subscriptionQuotas(subscription)" :key="quota.label" class="ownedQuota">
                  <p><span>{{ quota.label }}</span><small>{{ money(quota.used) }} / {{ money(quota.limit) }}</small></p>
                  <div><span :class="{ warning: quota.percentage >= 80 }" :style="{ width: `${quota.percentage}%` }" /></div>
                </div>
              </div>
              <p v-else class="noQuota">套餐权益与使用额度以后台配置为准</p>
            </article>
          </div>
        </section>

        <StateBlock v-if="!plans.length" title="暂无可购买套餐" message="管理员上架套餐后会显示在这里。" />
        <section v-else class="availablePlansSection" aria-label="可购买套餐">
          <header class="sectionHeading"><div><span>AVAILABLE PLANS</span><h2>可购买套餐</h2></div></header>
          <div class="planGrid">
            <article v-for="(plan, index) in plans" :key="plan.id" class="planCard" :class="{ featured: index === 0 }">
            <header>
              <div>
                <small>{{ plan.group_name || plan.product_name || '订阅套餐' }}</small>
                <h3>{{ plan.name }}</h3>
              </div>
              <span v-if="index === 0">推荐</span>
            </header>
            <div class="planPrice">
              <strong>{{ formatCurrency(plan.price, plan.currency || 'USD') }}</strong>
              <span>/ {{ validity(plan) }}</span>
              <del v-if="plan.original_price && plan.original_price > plan.price">{{ formatCurrency(plan.original_price, plan.currency || 'USD') }}</del>
            </div>
            <p class="description">{{ plan.description || '购买后立即开通套餐权益，不增加钱包余额。' }}</p>
            <ul>
              <li v-for="feature in planFeatures(plan)" :key="feature"><AppIcon name="check" :size="16" />{{ feature }}</li>
            </ul>
            <button type="button" class="primary buyButton" @click="openPurchase(plan)">选择套餐</button>
            </article>
          </div>
        </section>
      </template>
    </main>

    <BaseDialog :open="confirmOpen" title="确认购买套餐" :description="selectedPlan?.name || ''" size="lg" :busy="purchasing" @close="closeConfirm">
      <div v-if="selectedPlan" class="purchaseDialog">
        <section class="paymentChoices">
          <h3>选择支付方式</h3>
          <button type="button" :disabled="!walletSummary" :class="{ active: selectedPayment === 'cash_wallet' }" @click="selectedPayment = 'cash_wallet'; purchaseError = ''">
            <span class="choiceIcon"><AppIcon name="currency" /></span>
            <span><strong>资金钱包余额</strong><small>{{ walletSummary ? `当前可用 ${formatCurrency(cashBalance, 'CNY')}` : '资金钱包暂不可用' }}</small></span>
            <em :class="{ insufficient: !hasEnoughBalance }">{{ hasEnoughBalance ? '余额充足' : '余额不足' }}</em>
          </button>
          <button v-for="method in methods" :key="method.payment_type" type="button" :disabled="!amountFitsMethod(paymentAmount, method)" :class="{ active: selectedPayment === method.payment_type }" @click="selectedPayment = method.payment_type; purchaseError = ''">
            <span class="choiceIcon"><AppIcon name="shield" /></span>
            <span><strong>{{ methodLabel(method.payment_type) }}</strong><small>{{ method.currency }} 在线直接支付</small></span>
          </button>
          <p v-if="selectedPayment === 'cash_wallet' && !hasEnoughBalance" class="balanceWarning">资金钱包还差 {{ formatCurrency(Math.max(0, cashWalletAmount - cashBalance), 'CNY') }}，请先充值或选择在线直接支付。</p>
          <p v-if="purchaseError" class="purchaseError" role="alert">{{ purchaseError }}</p>
        </section>
        <aside class="orderSummary">
          <small>订单摘要</small>
          <h3>{{ selectedPlan.name }}</h3>
          <p><span>套餐时长</span><strong>{{ validity(selectedPlan) }}</strong></p>
          <p><span>套餐价格</span><strong>{{ formatCurrency(selectedPlan.price, selectedPlan.currency || 'USD') }}</strong></p>
          <p v-if="selectedPayment !== 'cash_wallet' && feeAmount > 0"><span>支付手续费</span><strong>{{ formatCurrency(feeAmount, selectedMethod?.currency || 'USD') }}</strong></p>
          <div><span>{{ selectedPayment === 'cash_wallet' ? '资金钱包扣款' : '应付合计' }}</span><strong>{{ selectedPayment === 'cash_wallet' ? formatCurrency(cashWalletAmount, 'CNY') : formatCurrency(totalPayment, selectedMethod?.currency || 'USD') }}</strong></div>
          <small>购买成功后立即开通或顺延同分组套餐。</small>
        </aside>
      </div>
      <template #footer>
        <button type="button" class="secondary" :disabled="purchasing" @click="closeConfirm">取消</button>
        <button type="button" class="primary" :disabled="!canSubmit" @click="purchase">{{ purchasing ? '正在处理...' : '确认购买' }}</button>
      </template>
    </BaseDialog>

    <BaseDialog :open="paymentOpen && !!paymentResult" title="继续完成支付" :description="paymentResult ? `订单 #${paymentResult.order_id}` : ''" size="lg" @close="paymentOpen = false">
      <div v-if="paymentResult" class="onlinePayment">
        <AppIcon name="currency" :size="34" />
        <strong>在线支付订单已创建</strong>
        <p>请在支付页面完成付款，到账后套餐会自动开通。</p>
        <a v-if="paymentResult.pay_url" class="primary" :href="paymentResult.pay_url" target="_blank" rel="noreferrer">打开支付页面</a>
        <code v-else-if="paymentResult.qr_code">{{ paymentResult.qr_code }}</code>
        <small v-else>可稍后在充值订单记录中查看处理状态。</small>
      </div>
    </BaseDialog>
  </UserShell>
</template>

<style scoped>
.plansPage{max-width:1480px;margin:0 auto;padding:30px 34px 54px}.topbarLink{display:inline-flex;align-items:center;gap:7px;text-decoration:none}.plansHero{margin-bottom:26px;padding:30px 32px;border:1px solid #dbe8f6;border-radius:16px;display:flex;align-items:center;justify-content:space-between;gap:28px;background:linear-gradient(125deg,#f5f9ff 0%,#f8fbff 55%,#f6f2ff 100%);box-shadow:0 12px 30px rgba(37,75,128,.07)}.plansHero>div>span{color:#4275c8;font-size:12px;font-weight:800;letter-spacing:.16em}.plansHero h2{margin:8px 0 7px;color:#172a45;font-size:30px}.plansHero p{margin:0;color:#657a98;line-height:1.6}.plansHero aside{min-width:235px;padding:18px 20px;border:1px solid #d7e5f5;border-radius:12px;display:grid;gap:4px;background:rgba(255,255,255,.78)}.plansHero aside small{color:#7185a1}.plansHero aside strong{color:#1260cb;font-size:27px}.plansHero aside a{margin-top:4px;color:#3974ca;font-size:13px}.planGrid{display:grid;grid-template-columns:repeat(3,minmax(280px,380px));justify-content:start;gap:20px}.planCard{min-height:490px;padding:25px;border:1px solid #dce6f1;border-radius:14px;display:flex;flex-direction:column;background:var(--panel);box-shadow:0 10px 26px rgba(25,57,97,.07);transition:transform .18s,border-color .18s,box-shadow .18s}.planCard:hover{transform:translateY(-3px);border-color:#a8c6ed;box-shadow:0 16px 34px rgba(25,73,137,.12)}.planCard.featured{border-color:#a9c9f3}.planCard header{display:flex;align-items:flex-start;justify-content:space-between;gap:12px}.planCard header small{color:#7487a2}.planCard h3{margin:5px 0 0;color:#233750;font-size:20px}.planCard header>span{padding:5px 9px;border-radius:99px;color:#24704c;background:#dcf5e7;font-size:11px;font-weight:700}.planPrice{margin:28px 0 16px;display:flex;align-items:baseline;gap:7px;flex-wrap:wrap}.planPrice strong{color:#17273d;font-size:41px;line-height:1}.planPrice span{color:#687b95}.planPrice del{width:100%;color:#9aa7b8;font-size:13px}.description{min-height:42px;margin:0 0 20px;color:#687b94;font-size:13px;line-height:1.6}.planCard ul{margin:0 0 24px;padding:18px 0 0;border-top:1px solid #edf1f6;display:grid;gap:12px;list-style:none}.planCard li{display:flex;align-items:flex-start;gap:9px;color:#405672;font-size:14px;line-height:1.4}.planCard li :deep(svg){flex:none;color:#2e7ad8}.buyButton{width:100%;min-height:44px;margin-top:auto}.purchaseDialog{display:grid;grid-template-columns:minmax(0,1.15fr) minmax(280px,.85fr);gap:20px}.paymentChoices h3{margin:0 0 13px}.paymentChoices>button{width:100%;min-height:70px;margin-bottom:10px;padding:11px 13px;border:1px solid #dce5ef;border-radius:10px;display:flex;align-items:center;gap:12px;color:#29405e;background:#fff;text-align:left}.paymentChoices>button.active{border-color:#5493e7;background:#f2f7ff;box-shadow:inset 0 0 0 1px #5493e7}.paymentChoices>button:disabled{opacity:.48}.choiceIcon{width:40px;height:40px;border-radius:9px;display:grid;place-items:center;color:#286ecb;background:#e9f2ff}.paymentChoices button>span:nth-child(2){display:grid;gap:3px}.paymentChoices button small{color:#71849d}.paymentChoices button em{margin-left:auto;color:#278256;font-size:12px;font-style:normal}.paymentChoices button em.insufficient,.balanceWarning,.purchaseError{color:#bd3f3f}.balanceWarning,.purchaseError{margin:8px 0;padding:10px 12px;border-radius:8px;background:#fff2f2;font-size:13px}.orderSummary{padding:20px;border:1px solid #dae5f1;border-radius:12px;background:#f7faff}.orderSummary>small{color:#7487a2}.orderSummary h3{margin:6px 0 18px}.orderSummary p{margin:0;padding:10px 0;border-bottom:1px solid #e6edf5;display:flex;justify-content:space-between;gap:12px;color:#657993}.orderSummary p strong{color:#2b405b}.orderSummary>div{margin:16px 0;display:flex;align-items:center;justify-content:space-between}.orderSummary>div strong{color:#1260cb;font-size:24px}.onlinePayment{padding:12px;display:grid;justify-items:center;gap:12px;text-align:center}.onlinePayment :deep(svg){color:#3479d3}.onlinePayment p{margin:0;color:#687c96}.onlinePayment code{max-width:100%;padding:12px;overflow-wrap:anywhere;border-radius:8px;background:#f2f5f9}
:global(:root[data-theme="dark"] .plansHero){border-color:#2e4563;background:linear-gradient(125deg,#172337,#1a283d 55%,#28223e);box-shadow:none}:global(:root[data-theme="dark"] .plansHero h2),:global(:root[data-theme="dark"] .planCard h3),:global(:root[data-theme="dark"] .planPrice strong){color:#edf5ff}:global(:root[data-theme="dark"] .plansHero p),:global(:root[data-theme="dark"] .plansHero aside small),:global(:root[data-theme="dark"] .description){color:#aabbd0}:global(:root[data-theme="dark"] .plansHero aside){border-color:#38506e;background:#1d2d43}:global(:root[data-theme="dark"] .planCard){border-color:#30445f;background:#18273a;box-shadow:none}:global(:root[data-theme="dark"] .planCard.featured){border-color:#4d7fbd}:global(:root[data-theme="dark"] .planCard ul){border-color:#30445c}:global(:root[data-theme="dark"] .planCard li){color:#c3d1e2}:global(:root[data-theme="dark"] .paymentChoices>button){border-color:#38506d;color:#dce9f8;background:#1c2b40}:global(:root[data-theme="dark"] .paymentChoices>button.active){border-color:#69a2ed;background:#203a5d}:global(:root[data-theme="dark"] .choiceIcon){background:#27476c}:global(:root[data-theme="dark"] .orderSummary){border-color:#38506d;background:#19283c}:global(:root[data-theme="dark"] .orderSummary p){border-color:#30465f;color:#aabbd0}:global(:root[data-theme="dark"] .orderSummary p strong){color:#dce9f8}:global(:root[data-theme="dark"] .balanceWarning),:global(:root[data-theme="dark"] .purchaseError){color:#ffb4b4;background:#47272d}
@media(max-width:1050px){.planGrid{grid-template-columns:repeat(2,minmax(280px,380px))}.purchaseDialog{grid-template-columns:1fr}}@media(max-width:700px){.plansPage{padding:20px 14px 40px}.plansHero{padding:22px;align-items:stretch;flex-direction:column}.plansHero h2{font-size:25px}.plansHero aside{min-width:0}.planGrid{grid-template-columns:1fr}.planCard{min-height:0}.purchaseDialog{display:block}.orderSummary{margin-top:16px}}@media(max-width:380px){.plansPage{padding-inline:10px}.planCard{padding:20px}.planPrice strong{font-size:34px}.paymentChoices>button{padding:10px}.paymentChoices button em{display:none}}
@media(prefers-reduced-motion:reduce){.planCard{transition:none}.planCard:hover{transform:none}}
.myPlansSection{margin:6px 0 38px}.availablePlansSection{margin-top:4px}.sectionHeading{margin-bottom:16px;display:flex;align-items:flex-end;justify-content:space-between;gap:16px}.sectionHeading span{color:#4275c8;font-size:12px;font-weight:800;letter-spacing:.16em}.sectionHeading h2{margin:5px 0 0;color:#20344f;font-size:23px}.sectionHeading>small{color:#71849e}.myPlansState{min-height:120px}.ownedPlanGrid{display:grid;grid-template-columns:repeat(3,minmax(280px,380px));justify-content:start;gap:16px}.ownedPlanCard{padding:20px;border:1px solid #dbe6f2;border-left:4px solid #3b83df;border-radius:13px;background:var(--panel);box-shadow:0 7px 20px rgba(25,57,97,.06)}.ownedPlanCard.expired,.ownedPlanCard.inactive{border-left-color:#9ba9ba}.ownedPlanCard.suspended{border-left-color:#e6a23c}.ownedPlanCard>header{display:flex;align-items:flex-start;justify-content:space-between;gap:12px}.ownedPlanCard header small{color:#8191a6}.ownedPlanCard h3{margin:4px 0 0;color:#263c58;font-size:18px}.subscriptionStatus{flex:none;padding:5px 9px;border-radius:99px;color:#196940;background:#dbf4e6;font-size:11px;font-weight:700}.subscriptionStatus.expired,.subscriptionStatus.inactive{color:#68778a;background:#edf1f5}.subscriptionStatus.suspended{color:#9a6010;background:#fff0d5}.ownedPlanCard dl{margin:18px 0 0;padding:13px 0;border-block:1px solid #edf1f5;display:grid;gap:8px}.ownedPlanCard dl div{display:flex;justify-content:space-between;gap:14px}.ownedPlanCard dt{color:#7789a0;font-size:12px}.ownedPlanCard dd{margin:0;color:#405670;font-size:12px;text-align:right}.ownedQuotaList{margin-top:14px;display:grid;gap:11px}.ownedQuota p{margin:0 0 6px;display:flex;justify-content:space-between;gap:12px;color:#526982;font-size:12px}.ownedQuota p small{color:#78899e}.ownedQuota>div{height:6px;overflow:hidden;border-radius:99px;background:#e8eef5}.ownedQuota>div span{height:100%;display:block;border-radius:inherit;background:#397ed5}.ownedQuota>div span.warning{background:#dc8b2d}.noQuota{margin:14px 0 0;color:#7a8ba1;font-size:12px}
:global(:root[data-theme="dark"] .sectionHeading h2),:global(:root[data-theme="dark"] .ownedPlanCard h3){color:#edf5ff}:global(:root[data-theme="dark"] .ownedPlanCard){border-color:#30445f;border-left-color:#4d8bd8;background:#18273a;box-shadow:none}:global(:root[data-theme="dark"] .ownedPlanCard.expired),:global(:root[data-theme="dark"] .ownedPlanCard.inactive){border-left-color:#687a90}:global(:root[data-theme="dark"] .ownedPlanCard.suspended){border-left-color:#d69943}:global(:root[data-theme="dark"] .ownedPlanCard dl){border-color:#30445c}:global(:root[data-theme="dark"] .ownedPlanCard dd),:global(:root[data-theme="dark"] .ownedQuota p){color:#c3d1e2}:global(:root[data-theme="dark"] .ownedQuota>div){background:#2b3e56}
@media(max-width:1050px){.ownedPlanGrid{grid-template-columns:repeat(2,minmax(280px,380px))}}@media(max-width:700px){.sectionHeading{align-items:flex-start;flex-direction:column;gap:6px}.ownedPlanGrid{grid-template-columns:1fr}}@media(max-width:380px){.ownedPlanCard{padding:20px}}
</style>
