<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import QRCode from 'qrcode'
import UserShell from '@/components/UserShell.vue'
import Panel from '@/components/Panel.vue'
import StateBlock from '@/components/StateBlock.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import AppIcon from '@/components/AppIcon.vue'
import { financeApi, tradingApi } from '@/api'
import type { TradeListing, TradeOrder, TradingConfig, PurchaseResult } from '@/api/trading'
import { dateTime, errorMessage } from '@/utils/format'
import { useNotificationStore } from '@/stores/notifications'

type Tab = 'market' | 'listings' | 'purchases' | 'sales'

const notification = useNotificationStore()
const tab = ref<Tab>('market')
const config = ref<TradingConfig | null>(null)
const tokenAvailableBalance = ref('0')
const listings = ref<TradeListing[]>([])
const orders = ref<TradeOrder[]>([])
const loading = ref(true)
const loadError = ref('')
const busy = ref(false)
const listingDialog = ref(false)
const purchaseDialog = ref(false)
const paymentDialog = ref(false)
const confirmOpen = ref(false)
const confirmKind = ref<'listing' | 'order'>('listing')
const confirmTarget = ref<TradeListing | TradeOrder | null>(null)
const selectedListing = ref<TradeListing | null>(null)
const purchaseResult = ref<PurchaseResult | null>(null)
const qrCanvas = ref<HTMLCanvasElement | null>(null)
const qrError = ref('')
let pollTimer: ReturnType<typeof setInterval> | undefined
let loadSequence = 0

const listingForm = reactive({ quantity: '', totalPrice: '', pin: '', key: '', fingerprint: '' })
const purchaseForm = reactive({ quantity: '', method: 'cash_wallet', pin: '', key: '', fingerprint: '' })

const tabs: Array<{ value: Tab; label: string }> = [
  { value: 'market', label: '市场' },
  { value: 'listings', label: '我的挂单' },
  { value: 'purchases', label: '我的买入' },
  { value: 'sales', label: '我的卖出' }
]
const isOrderTab = computed(() => tab.value === 'purchases' || tab.value === 'sales')
const listingTotal = computed(() => Number(listingForm.totalPrice || 0))
const purchaseTotal = computed(() => Number(purchaseForm.quantity || 0) * Number(selectedListing.value?.unit_price_usd || 0))
const payment = computed(() => purchaseResult.value?.payment)

function uuid() {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const value = `${Date.now().toString(16)}${Math.random().toString(16).slice(2)}`.padEnd(32, '0').slice(0, 32)
  return `${value.slice(0, 8)}-${value.slice(8, 12)}-4${value.slice(13, 16)}-8${value.slice(17, 20)}-${value.slice(20, 32)}`
}

function listingKey() {
  const fingerprint = `${listingForm.quantity}\0${listingForm.totalPrice}`
  if (!listingForm.key || listingForm.fingerprint !== fingerprint) {
    listingForm.key = uuid(); listingForm.fingerprint = fingerprint
  }
  return listingForm.key
}

function purchaseKey() {
  const fingerprint = `${selectedListing.value?.id}\0${purchaseForm.quantity}\0${purchaseForm.method}`
  if (!purchaseForm.key || purchaseForm.fingerprint !== fingerprint) {
    purchaseForm.key = uuid(); purchaseForm.fingerprint = fingerprint
  }
  return purchaseForm.key
}

function usd(value?: string | number) { return `$${Number(value || 0).toFixed(8).replace(/\.?0+$/, '') || '0'}` }
function cny(value?: string | number) { return `¥${Number(value || 0).toFixed(2)}` }
function decimalString(value: string | number) { return String(value).trim() }
function estimatedCNY(usdAmount: number) {
  const rate = Number(config.value?.usd_to_cny_rate || 0)
  return rate > 0 ? `预计人民币 ${cny(usdAmount * rate)}` : '人民币估算汇率未配置'
}
function listingPriceTotal(item: TradeListing) { return Number(item.available_quantity) * Number(item.unit_price_usd) }
function statusLabel(value: string) {
  return ({ ACTIVE: '在售', CLOSING: '下架处理中', SOLD_OUT: '已售罄', CANCELLED: '已取消', REMOVED: '管理员下架', PENDING_PAYMENT: '待支付', PROCESSING: '结算中', COMPLETED: '已完成', EXPIRED: '已过期', FAILED: '失败' } as Record<string, string>)[value] || value
}
function methodLabel(value: string) {
  if (value === 'cash_wallet') return '资金钱包'
  const normalized = value.replace(/^online:/, '').toLowerCase()
  if (normalized.includes('alipay')) return '支付宝'
  if (normalized.includes('wxpay') || normalized.includes('wechat')) return '微信支付'
  if (normalized.includes('stripe')) return 'Stripe'
  if (normalized.includes('airwallex')) return 'Airwallex'
  return value.replace(/^online:/, '')
}

async function load() {
  const sequence = ++loadSequence
  loading.value = true
  loadError.value = ''
  try {
    let dataRequest: Promise<{ items: TradeListing[] | TradeOrder[] }>
    if (tab.value === 'market') dataRequest = tradingApi.getMarket(1, 50)
    else if (tab.value === 'listings') dataRequest = tradingApi.getMyListings(1, 50)
    else dataRequest = tradingApi.getOrders(tab.value === 'sales' ? 'seller' : 'buyer', 1, 50)
    const [nextConfig, walletSummary, data] = await Promise.all([tradingApi.getConfig(), financeApi.getWalletSummary(), dataRequest])
    if (sequence !== loadSequence) return
    config.value = nextConfig
    tokenAvailableBalance.value = walletSummary.token_wallet.available
    if (isOrderTab.value) orders.value = data.items as TradeOrder[]
    else listings.value = data.items as TradeListing[]
  } catch (error) {
    if (sequence === loadSequence) loadError.value = errorMessage(error)
  } finally {
    if (sequence === loadSequence) loading.value = false
  }
}

function openListing() {
  Object.assign(listingForm, { quantity: '', totalPrice: '', pin: '', key: '', fingerprint: '' })
  listingDialog.value = true
}

async function submitListing() {
  if (busy.value) return
  const quantity = Number(listingForm.quantity)
  const totalPrice = Number(listingForm.totalPrice)
  if (!Number.isFinite(quantity) || quantity <= 0 || quantity > Number(tokenAvailableBalance.value)) {
    notification.error('出售余额必须大于 0 且不能超过可用 Token 余额')
    return
  }
  if (!Number.isFinite(totalPrice) || totalPrice < 0.01 || listingForm.pin.length !== 6) {
    notification.error('售价总额不能低于 $0.01，并请填写 6 位支付密码')
    return
  }
  const unitPrice = totalPrice / quantity
  const unitPriceUSD = unitPrice.toFixed(8).replace(/\.?0+$/, '')
  if (!Number(unitPriceUSD)) {
    notification.error('当前出售余额对应的单价过低，请提高售价总额')
    return
  }
  busy.value = true
  try {
    await tradingApi.createListing({ quantity: decimalString(listingForm.quantity), unit_price_usd: unitPriceUSD, payment_password: listingForm.pin, idempotency_key: listingKey() })
    listingForm.pin = ''
    listingDialog.value = false
    notification.success('Token 余额已冻结，挂单已公开')
    tab.value = 'listings'
    await load()
  } catch (error) { notification.error(errorMessage(error)) } finally { busy.value = false; listingForm.pin = '' }
}

function openPurchase(item: TradeListing) {
  selectedListing.value = item
  Object.assign(purchaseForm, { quantity: item.available_quantity, method: 'cash_wallet', pin: '', key: '', fingerprint: '' })
  purchaseDialog.value = true
}

async function submitPurchase() {
  const item = selectedListing.value
  if (!item || busy.value) return
  if (!Number(purchaseForm.quantity) || Number(purchaseForm.quantity) > Number(item.available_quantity)) {
    notification.error('购买余额必须大于 0 且不能超过可购余额')
    return
  }
  if (purchaseForm.method === 'cash_wallet' && purchaseForm.pin.length !== 6) {
    notification.error('资金钱包购买需要输入 6 位支付密码')
    return
  }
  busy.value = true
  try {
    purchaseResult.value = await tradingApi.purchase(item.id, {
      quantity: decimalString(purchaseForm.quantity), payment_method: purchaseForm.method,
      payment_password: purchaseForm.method === 'cash_wallet' ? purchaseForm.pin : undefined,
      idempotency_key: purchaseKey(), return_url: `${window.location.origin}/trading`,
      is_mobile: window.matchMedia('(max-width: 760px)').matches
    })
    purchaseForm.pin = ''
    purchaseDialog.value = false
    if (purchaseForm.method === 'cash_wallet') {
      notification.success('交易已完成，Token 余额已进入钱包')
      tab.value = 'purchases'
      await load()
    } else {
      paymentDialog.value = true
      startPolling()
    }
  } catch (error) { notification.error(errorMessage(error)) } finally { busy.value = false; purchaseForm.pin = '' }
}

function askCancel(item: TradeListing | TradeOrder, kind: 'listing' | 'order') {
  confirmTarget.value = item; confirmKind.value = kind; confirmOpen.value = true
}

async function confirmCancel() {
  if (!confirmTarget.value || busy.value) return
  busy.value = true
  try {
    if (confirmKind.value === 'listing') {
      await tradingApi.cancelListing(confirmTarget.value.id)
      notification.success('挂单已停止新购买，未预留 Token 已释放')
    } else {
      const result = await tradingApi.cancelOrder(confirmTarget.value.id)
      if (result.already_paid) notification.warning('支付已完成，订单不能取消，请查看最新结算状态')
      else notification.success(result.release_pending ? '支付已取消，预留 Token 将在支付恢复安全期后释放' : '订单已取消')
    }
    confirmOpen.value = false
    await load()
  } catch (error) { notification.error(errorMessage(error)) } finally { busy.value = false }
}

function stopPolling() { clearInterval(pollTimer); pollTimer = undefined }
async function renderPaymentQR() {
  const value = payment.value?.qr_code?.trim()
  if (!value || !qrCanvas.value) return
  qrError.value = ''
  try {
    await QRCode.toCanvas(qrCanvas.value, value, { width: 260, margin: 1, errorCorrectionLevel: 'M' })
  } catch {
    qrError.value = '二维码生成失败，请使用支付链接继续付款'
  }
}
function startPolling() {
  stopPolling()
  const id = purchaseResult.value?.trade_order.id
  if (!id) return
  pollTimer = setInterval(async () => {
    try {
      const order = await tradingApi.getOrder(id)
      if (order.status === 'COMPLETED') {
        stopPolling(); paymentDialog.value = false; notification.success('支付成功，Token 余额已到账'); tab.value = 'purchases'; await load()
      } else if (['CANCELLED', 'EXPIRED', 'FAILED'].includes(order.status)) {
        stopPolling(); notification.warning(`订单${statusLabel(order.status)}`); await load()
      }
    } catch { /* 下一轮继续，避免临时网络错误中断支付状态恢复。 */ }
  }, 3000)
}

function closePayment() { paymentDialog.value = false; stopPolling() }

watch(tab, () => { listings.value = []; orders.value = []; void load() })
watch(() => [paymentDialog.value, payment.value?.qr_code] as const, async ([open, code]) => {
  if (!open || !code) return
  await nextTick()
  await renderPaymentQR()
})
onMounted(load)
onBeforeUnmount(() => { loadSequence += 1; stopPolling(); listingForm.pin = ''; purchaseForm.pin = '' })
</script>

<template>
  <UserShell top-title="交易市场">
    <template #topbar-actions>
      <button type="button" class="secondary" :disabled="loading" @click="load"><AppIcon name="refresh" :size="17" />刷新</button>
      <button v-if="config?.enabled" type="button" class="primary" @click="openListing">出售 Token 余额</button>
    </template>
    <div class="tradingPage">
      <Panel v-if="config && !config.enabled" class="disabledNotice">
        <AppIcon name="alert" />
        <div><strong>交易市场当前未开放</strong><p>不能创建新挂单或订单，已有订单仍可结算和取消。</p></div>
      </Panel>
      <nav class="tabs" aria-label="交易视图">
        <button v-for="item in tabs" :key="item.value" type="button" :class="{ active: tab === item.value }" @click="tab = item.value">{{ item.label }}</button>
      </nav>
      <Panel v-if="loading"><StateBlock type="loading" title="正在加载交易数据" /></Panel>
      <Panel v-else-if="loadError"><StateBlock type="error" :message="loadError" @retry="load" /></Panel>
      <Panel v-else-if="!isOrderTab && !listings.length"><StateBlock type="empty" title="暂无挂单" message="当前视图还没有可展示的挂单。" /></Panel>
      <Panel v-else-if="isOrderTab && !orders.length"><StateBlock type="empty" title="暂无交易订单" message="完成购买或售出后，订单会显示在这里。" /></Panel>

      <div v-else-if="!isOrderTab" class="cardGrid">
        <article v-for="item in listings" :key="item.id" class="tradeCard">
          <header><div><span class="muted">卖家</span><strong>{{ item.seller_display }}</strong></div><StatusBadge :status="statusLabel(item.status)" /></header>
          <div class="quote"><span>售价总额</span><strong>{{ usd(listingPriceTotal(item)) }}</strong><small>{{ estimatedCNY(listingPriceTotal(item)) }}</small></div>
          <dl><div><dt>可购 Token 余额</dt><dd>{{ usd(item.available_quantity) }}</dd></div><div><dt>已成交余额</dt><dd>{{ usd(item.sold_quantity) }}</dd></div><div><dt>创建时间</dt><dd>{{ dateTime(item.created_at) }}</dd></div></dl>
          <footer>
            <button v-if="tab === 'market'" type="button" class="primary" :disabled="!config?.enabled || item.status !== 'ACTIVE' || item.is_own" :title="item.is_own ? '不能购买自己的挂单' : undefined" @click="openPurchase(item)">{{ item.is_own ? '我的挂单' : '购买' }}</button>
            <button v-else-if="item.status === 'ACTIVE'" type="button" class="secondary dangerText" @click="askCancel(item, 'listing')">取消挂单</button>
          </footer>
        </article>
      </div>

      <div v-else class="tableWrap">
        <table>
          <thead><tr><th>订单</th><th>Token 余额（USD）</th><th>成交金额</th><th>支付方式</th><th>状态</th><th>时间</th><th>操作</th></tr></thead>
          <tbody><tr v-for="item in orders" :key="item.id"><td class="mono">{{ item.order_no.slice(0, 12) }}</td><td>{{ usd(item.quantity) }}</td><td>{{ usd(item.gross_amount_usd) }}</td><td>{{ methodLabel(item.payment_method) }}</td><td><StatusBadge :status="item.status === 'PENDING_PAYMENT' && item.cancel_reason ? '取消释放中' : statusLabel(item.status)" /></td><td>{{ dateTime(item.created_at) }}</td><td><button v-if="tab === 'purchases' && item.status === 'PENDING_PAYMENT' && !item.cancel_reason" type="button" class="linkButton" @click="askCancel(item, 'order')">取消</button><span v-else>—</span></td></tr></tbody>
        </table>
      </div>
    </div>

    <BaseDialog :open="listingDialog" title="出售 Token 余额" description="选择要出售的 Token 钱包余额；挂单公开后价格不能修改，如需改价请取消后重新上架。" :busy="busy" @close="listingDialog = false">
      <form class="dialogForm" @submit.prevent="submitListing"><label>出售余额（USD）<input v-model="listingForm.quantity" class="input" type="number" min="0.00000001" :max="tokenAvailableBalance" step="0.00000001" required /></label><label>售价总额（USD）<span class="priceInputRow"><input v-model="listingForm.totalPrice" class="input" type="number" min="0.01" step="0.01" required /><span class="currencyEstimate">{{ estimatedCNY(listingTotal) }}</span></span></label><label>支付密码<input v-model="listingForm.pin" class="input" type="password" inputmode="numeric" maxlength="6" autocomplete="off" required /></label><p class="hint">当前可用 Token 余额：{{ usd(tokenAvailableBalance) }} · 卖家平台费率：{{ config?.seller_fee_rate || '0' }}%。上架余额将转为冻结余额。</p></form>
      <template #footer><button type="button" class="secondary" :disabled="busy" @click="listingDialog = false">取消</button><button type="button" class="primary" :disabled="busy" @click="submitListing">{{ busy ? '上架中…' : '确认上架' }}</button></template>
    </BaseDialog>

    <BaseDialog :open="purchaseDialog" title="购买 Token 余额" :description="selectedListing ? `可购买 ${usd(selectedListing.available_quantity)} Token 余额` : ''" :busy="busy" @close="purchaseDialog = false">
      <form class="dialogForm" @submit.prevent="submitPurchase"><label>购买余额（USD）<input v-model="purchaseForm.quantity" class="input" type="number" min="0.00000001" :max="selectedListing?.available_quantity" step="0.00000001" required /></label><div class="totalBox"><span>预计交易额</span><div class="totalAmount"><strong>{{ usd(purchaseTotal) }}</strong><small>{{ estimatedCNY(purchaseTotal) }}</small></div></div><fieldset><legend>支付方式</legend><label class="radio"><input v-model="purchaseForm.method" type="radio" value="cash_wallet" />资金钱包</label><label v-for="method in config?.online_payment_methods || []" :key="method" class="radio"><input v-model="purchaseForm.method" type="radio" :value="method" />{{ methodLabel(method) }}</label></fieldset><label v-if="purchaseForm.method === 'cash_wallet'">支付密码<input v-model="purchaseForm.pin" class="input" type="password" inputmode="numeric" maxlength="6" autocomplete="off" required /></label><p v-else class="hint">网关手续费由买家额外承担；CNY 通道按交易汇率换算。完成交易不可退款。</p></form>
      <template #footer><button type="button" class="secondary" :disabled="busy" @click="purchaseDialog = false">返回</button><button type="button" class="primary" :disabled="busy" @click="submitPurchase">{{ busy ? '创建中…' : '确认购买' }}</button></template>
    </BaseDialog>

    <BaseDialog :open="paymentDialog && !!payment" title="在线支付" :description="purchaseResult ? `交易订单 ${purchaseResult.trade_order.order_no}` : ''" size="lg" @close="closePayment">
      <div v-if="payment" class="paymentBox"><div><span>应付金额</span><strong>{{ payment.currency || 'CNY' }} {{ Number(payment.pay_amount).toFixed(2) }}</strong></div><canvas v-if="payment.qr_code" ref="qrCanvas" aria-label="支付二维码" /><p v-if="qrError" class="paymentError">{{ qrError }}</p><a v-if="payment.pay_url" class="primary" :href="payment.pay_url" target="_blank" rel="noreferrer">打开支付页面</a><p v-if="!payment.qr_code && !payment.pay_url">支付订单已创建，请在支付应用中完成付款。</p><p>支付完成后页面会自动确认到账，请勿重复支付。</p></div>
      <template #footer><button type="button" class="secondary" @click="closePayment">稍后查看</button></template>
    </BaseDialog>

    <ConfirmDialog :open="confirmOpen" :title="confirmKind === 'listing' ? '取消挂单' : '取消待支付订单'" :message="confirmKind === 'listing' ? '取消后将停止新购买；已预留余额会在支付恢复安全期结束后释放。' : '取消支付后，预留的 Token 余额会在支付恢复安全期结束后释放。'" confirm-text="确认取消" tone="warning" :busy="busy" @cancel="confirmOpen = false" @confirm="confirmCancel" />
  </UserShell>
</template>

<style scoped>
.tradingPage{max-width:1500px;margin:0 auto;padding:24px 28px 48px}.disabledNotice{margin-bottom:16px;display:flex;align-items:center;gap:12px;color:#7a4b08;background:#fff9e9;border-color:#efd08d}.disabledNotice p{margin:4px 0 0;color:#816942}.tabs{margin-bottom:18px;padding:5px;display:flex;gap:4px;border:1px solid var(--line,#dce8f6);border-radius:12px;background:var(--panel,#fff);overflow-x:auto}.tabs button{min-height:40px;padding:0 18px;border:0;border-radius:8px;color:#60728d;background:transparent;font-weight:700;white-space:nowrap}.tabs button.active{color:#0968ff;background:#eaf3ff}.cardGrid{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:16px}.tradeCard{min-width:0;padding:20px;border:1px solid #dce8f6;border-radius:14px;background:#fff;box-shadow:0 8px 24px rgba(45,91,145,.06)}.tradeCard header,.tradeCard footer{display:flex;align-items:center;justify-content:space-between;gap:12px}.tradeCard header>div{display:grid;gap:3px}.muted,.quote span,dt{color:#72839b;font-size:12px}.quote{margin:20px 0;padding:16px;border-radius:11px;background:#f3f8ff;display:grid;gap:5px}.quote strong{color:#0968ff;font-size:25px}.quote small,.totalAmount small{color:#7185a0;font-size:12px}.tradeCard dl{margin:0 0 18px;display:grid;gap:9px}.tradeCard dl div{display:flex;justify-content:space-between;gap:12px}.tradeCard dd{margin:0;color:#233c5f;text-align:right}.tableWrap{overflow-x:auto;border:1px solid #dce8f6;border-radius:14px;background:#fff}.tableWrap table{width:100%;min-width:900px;border-collapse:collapse}.tableWrap th,.tableWrap td{padding:14px 16px;border-bottom:1px solid #edf2f8;text-align:left}.tableWrap th{color:#627694;background:#f7faff;font-size:12px}.mono{font-family:ui-monospace,SFMono-Regular,Consolas,monospace}.linkButton{border:0;color:#0968ff;background:transparent}.dangerText{color:#c63b3b}.dialogForm{display:grid;gap:16px}.dialogForm>label{display:grid;gap:7px;color:#405878;font-size:13px;font-weight:700}.priceInputRow{display:grid;grid-template-columns:minmax(0,1fr) auto;align-items:center;gap:12px}.currencyEstimate{color:#60728d;font-size:13px;font-weight:600;white-space:nowrap}.dialogForm fieldset{padding:13px;border:1px solid #d7e5f4;border-radius:10px;display:flex;flex-wrap:wrap;gap:14px}.dialogForm legend{padding:0 5px;color:#405878;font-size:13px;font-weight:700}.radio{display:flex;align-items:center;gap:7px}.totalBox{padding:14px;border-radius:10px;background:#f3f8ff;display:flex;justify-content:space-between;gap:12px}.totalAmount{display:grid;gap:3px;text-align:right}.totalBox strong{color:#0968ff}.hint{margin:0;color:#7185a0;font-size:12px;line-height:1.6}.paymentBox{display:grid;place-items:center;gap:18px;text-align:center}.paymentBox>div{display:grid;gap:5px}.paymentBox strong{color:#0968ff;font-size:26px}.paymentBox canvas{width:min(260px,75vw)!important;height:min(260px,75vw)!important;padding:8px;border:1px solid #dce8f6;border-radius:10px;background:#fff}.paymentBox p{margin:0;color:#7185a0}.paymentBox .paymentError{color:#c63b3b}.paymentBox a{text-decoration:none}
:global(:root[data-theme="dark"] .disabledNotice){color:#f4c978;background:#312819;border-color:#63502a}:global(:root[data-theme="dark"] .disabledNotice p){color:#d9c28f}:global(:root[data-theme="dark"] .tabs),:global(:root[data-theme="dark"] .tradeCard),:global(:root[data-theme="dark"] .tableWrap){border-color:#344b68;background:#17263a}:global(:root[data-theme="dark"] .tabs button){color:#a8bad0}:global(:root[data-theme="dark"] .tabs button.active){color:#8dbdff;background:#233c5d}:global(:root[data-theme="dark"] .quote),:global(:root[data-theme="dark"] .totalBox){background:#1d314b}:global(:root[data-theme="dark"] .tradeCard dd),:global(:root[data-theme="dark"] .dialogForm>label),:global(:root[data-theme="dark"] .dialogForm legend){color:#cad8ea}:global(:root[data-theme="dark"] .muted),:global(:root[data-theme="dark"] .quote span),:global(:root[data-theme="dark"] .quote small),:global(:root[data-theme="dark"] .totalAmount small),:global(:root[data-theme="dark"] .currencyEstimate),:global(:root[data-theme="dark"] dt),:global(:root[data-theme="dark"] .hint),:global(:root[data-theme="dark"] .paymentBox p){color:#a7b9cf}:global(:root[data-theme="dark"] .tableWrap th){color:#b7c7da;background:#1d3048}:global(:root[data-theme="dark"] .tableWrap th),:global(:root[data-theme="dark"] .tableWrap td){border-color:#2d435e}:global(:root[data-theme="dark"] .dialogForm fieldset),:global(:root[data-theme="dark"] .paymentBox canvas){border-color:#38506d}
@media(max-width:1050px){.cardGrid{grid-template-columns:repeat(2,minmax(0,1fr))}}@media(max-width:700px){.tradingPage{padding:16px 14px 36px}.cardGrid{grid-template-columns:1fr}.tabs button{flex:1;padding:0 12px}.tradeCard{padding:17px}}@media(max-width:480px){.priceInputRow{grid-template-columns:1fr}.currencyEstimate{white-space:normal}}@media(max-width:380px){.tabs{justify-content:flex-start}.tabs button{flex:none}.tradeCard header{align-items:flex-start}.quote strong{font-size:22px}}
</style>
