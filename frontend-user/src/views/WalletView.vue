<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import UserShell from '@/components/UserShell.vue'
import Panel from '@/components/Panel.vue'
import StateBlock from '@/components/StateBlock.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import AppIcon from '@/components/AppIcon.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import { financeApi, redeemApi } from '@/api'
import type { RedeemResult } from '@/api/redeem'
import type { PaymentPasswordStatus, WalletSummary, WalletTransaction, Withdrawal } from '@/api/finance'
import { dateTime, errorMessage, money } from '@/utils/format'
import { useAuthStore } from '@/stores/auth'
import { useNotificationStore } from '@/stores/notifications'

type PasswordAction = 'set' | 'change' | 'reset'
type FundAction = 'allocation' | 'withdrawal'
const notification = useNotificationStore()
const auth = useAuthStore()
const loading = ref(true)
const loadError = ref('')
const busy = ref(false)
const status = ref<PaymentPasswordStatus>({ is_set: false, is_locked: false })
const summary = ref<WalletSummary | null>(null)
const transactions = ref<WalletTransaction[]>([])
const withdrawals = ref<Withdrawal[]>([])
const passwordDialog = ref(false)
const passwordAction = ref<PasswordAction>('set')
const allocationDialog = ref(false)
const withdrawalDialog = ref(false)
const redeemDialog = ref(false)
const redeemCode = ref('')
const redeeming = ref(false)
const codeCountdown = ref(0)
const pendingFundAction = ref<FundAction | null>(null)
let countdownTimer: ReturnType<typeof setInterval> | undefined

const passwordForm = reactive({ old: '', code: '', pin: '', confirm: '' })
const allocationForm = reactive<{ amount: string | number; pin: string; idempotencyKey: string; idempotencyFingerprint: string }>({ amount: '', pin: '', idempotencyKey: '', idempotencyFingerprint: '' })
const withdrawalForm = reactive<{ amount: string | number; accountKind: 'alipay_id' | 'mobile'; accountValue: string; recipientName: string; pin: string; idempotencyKey: string; idempotencyFingerprint: string }>({ amount: '', accountKind: 'alipay_id', accountValue: '', recipientName: '', pin: '', idempotencyKey: '', idempotencyFingerprint: '' })

const passwordTitle = computed(() => ({ set: '设置支付密码', change: '修改支付密码', reset: '重置支付密码' })[passwordAction.value])
const lockedText = computed(() => status.value.is_locked ? `已锁定至 ${dateTime(status.value.locked_until)}` : '')
const fundsRestricted = computed(() => status.value.is_locked || status.value.status === 'disabled')
const withdrawalEnabled = computed(() => summary.value?.withdrawal_enabled === true)
const withdrawalRate = computed(() => withdrawalEnabled.value ? Number(summary.value?.withdrawal_exchange_rate || 0) : 0)
const withdrawableCNY = computed(() => Number(summary.value?.withdrawable_amount || 0) * withdrawalRate.value)
const withdrawalWalletAmount = computed(() => withdrawalRate.value > 0 ? Number(withdrawalForm.amount || 0) / withdrawalRate.value : 0)

function usd(value?: string | number) { return money(Number(value || 0)) }
function cny(value?: string | number) { return `¥${Number(value || 0).toFixed(2)}` }
function signedUSD(value: string) { const amount=Number(value);return `${amount>0?'+':''}${usd(value)}` }
function withdrawalAmount(item:Withdrawal){return item.currency==='CNY'?cny(item.amount):usd(item.amount)}
function businessLabel(value: string) { return ({legacy_opening:'历史余额迁入',legacy_balance_adjustment:'Token 余额兑换/调整',payment_recharge:'充值入账',payment_refund_adjustment:'充值退款调整',wallet_allocation:'转入 Token 钱包',subscription_purchase:'套餐购买',withdrawal_freeze:'提现冻结',withdrawal_release:'提现解冻',withdrawal_failed_release:'提现失败解冻',withdrawal_settlement:'提现成功',api_usage:'Token 消费',batch_image_hold:'任务冻结',batch_image_capture:'任务结算',batch_image_release:'任务解冻',trade_listing_freeze:'交易挂单冻结',trade_listing_release:'交易挂单解冻',trade_token_settlement:'交易 Token 结算',trade_cash_settlement:'交易资金结算'} as Record<string,string>)[value]||value }
function withdrawalStatus(value: string) { return ({PENDING_REVIEW:'待审核',CANCELLED:'已取消',REJECTED:'已拒绝',APPROVED:'已通过',PROCESSING:'转账中',FAILED:'未付款',PAYMENT_UNCERTAIN:'付款待确认',SUCCEEDED:'已完成'} as Record<string,string>)[value]||value }
function makeIdempotencyKey() { if (typeof crypto.randomUUID === 'function') return crypto.randomUUID();const value=`${Date.now().toString(16)}${Math.random().toString(16).slice(2)}`.padEnd(32,'0').slice(0,32);return `${value.slice(0,8)}-${value.slice(8,12)}-4${value.slice(13,16)}-8${value.slice(17,20)}-${value.slice(20,32)}` }
function normalizedAmount(value:string|number){return String(value).trim()}
function allocationIdempotencyKey(){const fingerprint=normalizedAmount(allocationForm.amount);if(!allocationForm.idempotencyKey||allocationForm.idempotencyFingerprint!==fingerprint){allocationForm.idempotencyKey=makeIdempotencyKey();allocationForm.idempotencyFingerprint=fingerprint}return allocationForm.idempotencyKey}
function withdrawalIdempotencyKey(){const fingerprint=[normalizedAmount(withdrawalForm.amount),withdrawalForm.accountKind,withdrawalForm.accountValue.trim(),withdrawalForm.recipientName.trim()].join('\u0000');if(!withdrawalForm.idempotencyKey||withdrawalForm.idempotencyFingerprint!==fingerprint){withdrawalForm.idempotencyKey=makeIdempotencyKey();withdrawalForm.idempotencyFingerprint=fingerprint}return withdrawalForm.idempotencyKey}
function withdrawalRecipientError(){
  const account=withdrawalForm.accountValue.trim(),name=withdrawalForm.recipientName.trim()
  if(withdrawalForm.accountKind==='mobile'&&!/^1[3-9][0-9]{9}$/.test(account))return '支付宝绑定手机号格式无效，请输入 11 位中国大陆手机号'
  if(withdrawalForm.accountKind==='alipay_id'&&!/^[A-Za-z0-9@._+\-]{5,128}$/.test(account))return '支付宝账号格式无效，请输入 5-128 位字母、数字或 @ . _ + -'
  if(!/^[\p{L}·•.'’\- ]{2,64}$/u.test(name))return '收款人真实姓名格式无效，请输入 2-64 个中文、英文字母或姓名常用符号'
  return ''
}
function redeemSuccessMessage(result: RedeemResult) {
  if (result.type === 'subscription') return `套餐兑换成功，已开通 ${result.validity_days || 0} 天权益，Token 钱包余额不变`
  if (result.type === 'concurrency' || result.type === 'admin_concurrency') return `并发权益兑换成功，增加 ${result.value} 个并发`
  if (result.type === 'balance' || result.type === 'admin_balance') return `兑换成功，${usd(result.value)} 已进入 Token 钱包，仅用于平台消费`
  return '兑换成功，相关权益已生效'
}

async function load() {
  loading.value = true; loadError.value = ''
  try {
    const [nextStatus,nextSummary,nextTransactions,nextWithdrawals] = await Promise.all([
      financeApi.getPaymentPasswordStatus(), financeApi.getWalletSummary(),
      financeApi.getWalletTransactions(1,20), financeApi.getWithdrawals(1,20)
    ])
    status.value=nextStatus;summary.value=nextSummary;transactions.value=nextTransactions.items;withdrawals.value=nextWithdrawals.items
  } catch (error) { loadError.value=errorMessage(error) } finally { loading.value=false }
}

function clearPasswordForm(){passwordForm.old='';passwordForm.code='';passwordForm.pin='';passwordForm.confirm=''}
function openPassword(action:PasswordAction){pendingFundAction.value=null;clearPasswordForm();passwordAction.value=action;passwordDialog.value=true}
function closePassword(){if(busy.value)return;pendingFundAction.value=null;passwordDialog.value=false;clearPasswordForm()}
function digits(value:string){return value.replace(/\D/g,'').slice(0,6)}
function updatePIN(field:'old'|'pin'|'confirm',event:Event){passwordForm[field]=digits((event.target as HTMLInputElement).value)}

function requirePaymentPassword(action:FundAction){
  if(status.value.is_set)return true
  pendingFundAction.value=action;clearPasswordForm();passwordAction.value='set';passwordDialog.value=true
  notification.info(`请先设置支付密码，设置成功后将继续${action==='allocation'?'转入 Token':'申请提现'}`)
  return false
}
function fundActionTitle(cooldownUntil?:string){
  if(status.value.is_locked)return lockedText.value
  if(status.value.status==='disabled')return '支付密码功能已停用'
  if(cooldownUntil)return `安全冷静期至 ${dateTime(cooldownUntil)}`
  if(!status.value.is_set)return '需先设置支付密码，点击后将引导设置'
  return undefined
}
function withdrawalActionTitle(){
  if(!withdrawalRate.value)return '人民币提现汇率尚未配置'
  return fundActionTitle(status.value.withdrawal_cooldown_until)
}

async function sendCode(){if(codeCountdown.value||busy.value)return;busy.value=true;try{await financeApi.sendPaymentPasswordCode(passwordAction.value);notification.success('验证码已发送至当前绑定邮箱');codeCountdown.value=60;clearInterval(countdownTimer);countdownTimer=setInterval(()=>{codeCountdown.value=Math.max(0,codeCountdown.value-1);if(!codeCountdown.value)clearInterval(countdownTimer)},1000)}catch(error){notification.error(errorMessage(error))}finally{busy.value=false}}
async function submitPassword(){if(passwordForm.pin.length!==6||passwordForm.confirm!==passwordForm.pin){notification.error('请输入一致的 6 位数字支付密码');return}busy.value=true;try{const nextAction=passwordAction.value==='set'?pendingFundAction.value:null;const common={email_code:passwordForm.code,new_payment_password:passwordForm.pin,confirm_payment_password:passwordForm.confirm};if(passwordAction.value==='set')await financeApi.setPaymentPassword(common);else if(passwordAction.value==='reset')await financeApi.resetPaymentPassword(common);else await financeApi.changePaymentPassword({...common,old_payment_password:passwordForm.old});notification.success(passwordAction.value==='reset'?'支付密码已重置，资金操作进入安全冷静期':'支付密码已更新');passwordDialog.value=false;pendingFundAction.value=null;clearPasswordForm();await load();if(nextAction==='allocation'&&status.value.is_set&&!fundsRestricted.value&&!status.value.allocation_cooldown_until)showAllocation();else if(nextAction==='withdrawal'&&status.value.is_set&&!fundsRestricted.value&&!status.value.withdrawal_cooldown_until)showWithdrawal()}catch(error){notification.error(errorMessage(error))}finally{busy.value=false;clearPasswordForm()}}

function showAllocation(){Object.assign(allocationForm,{amount:'',pin:'',idempotencyKey:'',idempotencyFingerprint:''});allocationDialog.value=true}
function openAllocation(){if(!requirePaymentPassword('allocation'))return;showAllocation()}
function closeAllocation(){if(busy.value)return;allocationDialog.value=false;allocationForm.pin=''}
async function submitAllocation(){allocationForm.pin=digits(allocationForm.pin);if(allocationForm.pin.length!==6){notification.error('请输入 6 位支付密码');return}busy.value=true;try{await financeApi.allocateToToken({amount:normalizedAmount(allocationForm.amount),payment_password:allocationForm.pin,idempotency_key:allocationIdempotencyKey()});notification.success('资金已转入 Token 钱包');allocationDialog.value=false;allocationForm.pin='';allocationForm.idempotencyKey='';allocationForm.idempotencyFingerprint='';await load()}catch(error){notification.error(errorMessage(error))}finally{busy.value=false;allocationForm.pin=''}}

function showWithdrawal(){if(!withdrawalEnabled.value)return;Object.assign(withdrawalForm,{amount:'',accountKind:'alipay_id',accountValue:'',recipientName:'',pin:'',idempotencyKey:'',idempotencyFingerprint:''});withdrawalDialog.value=true}
function openWithdrawal(){if(!withdrawalEnabled.value)return;if(!withdrawalRate.value){notification.error('人民币提现汇率尚未配置，请联系管理员');return}if(!requirePaymentPassword('withdrawal'))return;showWithdrawal()}
function closeWithdrawal(){if(busy.value)return;withdrawalDialog.value=false;withdrawalForm.pin='';withdrawalForm.accountValue='';withdrawalForm.recipientName=''}
async function submitWithdrawal(){const recipientError=withdrawalRecipientError();if(recipientError){notification.error(recipientError);return}withdrawalForm.pin=digits(withdrawalForm.pin);if(withdrawalForm.pin.length!==6){notification.error('请输入 6 位支付密码');return}busy.value=true;try{await financeApi.createWithdrawal({amount:normalizedAmount(withdrawalForm.amount),account_kind:withdrawalForm.accountKind,account_value:withdrawalForm.accountValue.trim(),recipient_name:withdrawalForm.recipientName.trim(),payment_password:withdrawalForm.pin,idempotency_key:withdrawalIdempotencyKey()});notification.success('提现申请已提交，资金已冻结等待人工审核');withdrawalDialog.value=false;withdrawalForm.pin='';withdrawalForm.accountValue='';withdrawalForm.recipientName='';withdrawalForm.idempotencyKey='';withdrawalForm.idempotencyFingerprint='';await load()}catch(error){notification.error(errorMessage(error))}finally{busy.value=false;withdrawalForm.pin=''}}
async function cancelWithdrawal(item:Withdrawal){if(!window.confirm(`确认取消提现 ${withdrawalAmount(item)}？冻结的 ${usd(item.wallet_amount)} 将退回资金钱包。`))return;try{await financeApi.cancelWithdrawal(item.id);notification.success('提现申请已取消');await load()}catch(error){notification.error(errorMessage(error))}}
function openRedeem(){redeemCode.value='';redeemDialog.value=true}
function closeRedeem(){if(redeeming.value)return;redeemDialog.value=false;redeemCode.value=''}
async function submitRedeem(){const code=redeemCode.value.trim();if(!code||redeeming.value)return;redeeming.value=true;try{const result=await redeemApi.redeem(code);redeemDialog.value=false;redeemCode.value='';notification.success(redeemSuccessMessage(result));await load();try{await auth.refreshUser()}catch{notification.warning('兑换已成功，但顶部 Token 余额刷新失败，请刷新页面')}}catch(error){notification.error(errorMessage(error))}finally{redeeming.value=false}}

onMounted(load)
onBeforeUnmount(()=>{clearInterval(countdownTimer);pendingFundAction.value=null;clearPasswordForm();allocationForm.pin='';withdrawalForm.pin='';withdrawalForm.accountValue='';withdrawalForm.recipientName='';redeemCode.value=''})
</script>

<template>
  <UserShell top-title="资金钱包">
    <template #topbar-actions><button type="button" class="secondary" :disabled="loading" @click="load"><AppIcon name="refresh" :size="17" />刷新</button></template>
    <Panel v-if="loading && !summary"><StateBlock type="loading" title="正在加载钱包" /></Panel>
    <Panel v-else-if="loadError && !summary"><StateBlock type="error" :message="loadError" @retry="load" /></Panel>
    <template v-else-if="summary">
      <div class="walletGrid">
        <section class="balanceCard cash"><div class="cardIcon"><AppIcon name="currency" /></div><span>资金钱包</span><strong>{{ usd(summary.cash_wallet.available) }}</strong><small>冻结 {{ usd(summary.cash_wallet.frozen) }} · 可提现 {{ usd(summary.withdrawable_amount) }}<template v-if="withdrawalRate">（约 {{ cny(withdrawableCNY) }}）</template></small><div class="cardActions"><RouterLink class="lightButton" to="/recharge"><AppIcon name="plus" :size="16" />充值</RouterLink><RouterLink class="lightButton" to="/plans"><AppIcon name="book" :size="16" />购买套餐</RouterLink><button v-if="withdrawalEnabled" type="button" class="lightButton" :disabled="fundsRestricted || !!status.withdrawal_cooldown_until || !withdrawalRate" :title="withdrawalActionTitle()" @click="openWithdrawal">申请提现</button><button type="button" class="lightButton" :disabled="fundsRestricted || !!status.allocation_cooldown_until" :title="fundActionTitle(status.allocation_cooldown_until)" @click="openAllocation">转入 Token</button></div></section>
        <section class="balanceCard token"><div class="cardIcon"><AppIcon name="wallet" /></div><span>Token 钱包</span><strong>{{ usd(summary.token_wallet.available) }}</strong><small>冻结 {{ usd(summary.token_wallet.frozen) }} · 仅用于平台 Token 消费</small><div class="cardActions"><button type="button" class="lightButton" @click="openRedeem"><AppIcon name="plus" :size="16" />兑换码</button><RouterLink class="lightButton" to="/usage"><AppIcon name="usage" :size="16" />Token 消费记录</RouterLink><a class="lightButton" href="#wallet-transactions"><AppIcon name="book" :size="16" />钱包交易流水</a></div><div class="oneWay"><AppIcon name="shield" :size="16" />余额兑换码不可提现；资金钱包只能单向转入</div></section>
      </div>

      <Panel title="支付密码安全">
        <div class="securityRow"><div><div class="securityTitle"><AppIcon name="shield" /><strong>{{ status.is_set ? '支付密码已设置' : '尚未设置支付密码' }}</strong><StatusBadge :value="status.is_locked ? 'failed' : status.status" :text="status.is_locked ? '已锁定' : (status.is_set ? '正常' : '未设置')" /></div><p v-if="lockedText">{{ lockedText }}</p><p v-else-if="status.withdrawal_cooldown_until">提现冷静期至 {{ dateTime(status.withdrawal_cooldown_until) }}；转入 Token 冷静期至 {{ dateTime(status.allocation_cooldown_until) }}</p><p v-else>提现和转入 Token 钱包时直接校验，不提供可被重放的独立验证接口。</p></div><div class="securityActions"><button v-if="!status.is_set" type="button" class="primary" @click="openPassword('set')">设置密码</button><template v-else><button type="button" class="secondary" @click="openPassword('change')">修改密码</button><button type="button" class="secondary" @click="openPassword('reset')">忘记密码</button></template></div></div>
      </Panel>

      <Panel v-if="withdrawalEnabled" title="提现记录"><div v-if="!withdrawals.length" class="emptyText">暂无提现申请</div><div v-else class="tableWrap"><table class="table"><thead><tr><th>申请时间</th><th>到账金额</th><th>钱包扣减</th><th>收款信息</th><th>状态</th><th>操作</th></tr></thead><tbody><tr v-for="item in withdrawals" :key="item.id"><td>{{ dateTime(item.created_at) }}</td><td>{{ withdrawalAmount(item) }}</td><td><strong>{{ usd(item.wallet_amount) }}</strong><small v-if="item.currency==='CNY'" class="rateText">1 USD = {{ cny(item.exchange_rate) }}</small></td><td>{{ item.recipient_name_masked }} · {{ item.account_value_masked }}</td><td><StatusBadge :value="item.status.toLowerCase()" :text="withdrawalStatus(item.status)" /></td><td><button v-if="item.status==='PENDING_REVIEW'" type="button" class="tiny" @click="cancelWithdrawal(item)">取消</button><span v-else>-</span></td></tr></tbody></table></div></Panel>
      <div id="wallet-transactions"><Panel title="钱包交易流水"><div v-if="!transactions.length" class="emptyText">暂无钱包交易流水</div><div v-else class="tableWrap"><table class="table"><thead><tr><th>时间</th><th>业务</th><th>钱包</th><th>变动</th><th>变动后可用</th><th>流水号</th></tr></thead><tbody><tr v-for="item in transactions" :key="`${item.journal_no}-${item.wallet_kind}-${item.balance_bucket}-${item.amount}`"><td>{{ dateTime(item.posted_at) }}</td><td>{{ businessLabel(item.business_type) }}</td><td>{{ item.wallet_kind==='cash'?'资金钱包':'Token 钱包' }} · {{ item.balance_bucket==='frozen'?'冻结':'可用' }}</td><td :class="Number(item.amount)>=0?'amountIn':'amountOut'">{{ signedUSD(item.amount) }}</td><td>{{ usd(item.available_after) }}</td><td class="mono" :title="item.journal_no">{{ item.journal_no.slice(0,8) }}…</td></tr></tbody></table></div></Panel></div>
    </template>

    <BaseDialog :open="redeemDialog" title="兑换码" description="余额兑换码进入 Token 钱包；套餐兑换码只开通套餐权益。" :busy="redeeming" @close="closeRedeem"><form class="dialogForm" @submit.prevent="submitRedeem"><label>兑换码<input v-model.trim="redeemCode" autofocus class="input" autocomplete="off" maxlength="128" placeholder="请输入个人兑换码" /></label><p class="formHint">余额兑换后不可提现，仅用于平台 Token 消费；套餐码不会增加钱包余额。</p></form><template #footer><button type="button" class="secondary" :disabled="redeeming" @click="closeRedeem">取消</button><button type="button" class="primary" :disabled="redeeming||!redeemCode.trim()" @click="submitRedeem">{{ redeeming?'兑换中…':'立即兑换' }}</button></template></BaseDialog>
    <BaseDialog :open="passwordDialog" :title="passwordTitle" description="验证码仅限本次支付密码操作，10 分钟内有效。" :busy="busy" @close="closePassword"><form class="dialogForm" @submit.prevent="submitPassword"><label v-if="passwordAction==='change'">原支付密码<input autofocus class="input" type="password" inputmode="numeric" autocomplete="off" maxlength="6" :value="passwordForm.old" @input="updatePIN('old',$event)" /></label><label>邮箱验证码<div class="codeRow"><input v-model.trim="passwordForm.code" class="input" inputmode="numeric" autocomplete="one-time-code" maxlength="6" /><button type="button" class="secondary" :disabled="busy||codeCountdown>0" @click="sendCode">{{ codeCountdown ? `${codeCountdown}s` : '发送验证码' }}</button></div></label><label>新支付密码<input class="input" type="password" inputmode="numeric" autocomplete="new-password" maxlength="6" :value="passwordForm.pin" @input="updatePIN('pin',$event)" /></label><label>确认支付密码<input class="input" type="password" inputmode="numeric" autocomplete="new-password" maxlength="6" :value="passwordForm.confirm" @input="updatePIN('confirm',$event)" /></label><p class="formHint">固定 6 位数字；不能使用连续、重复或常见弱密码。</p></form><template #footer><button type="button" class="secondary" :disabled="busy" @click="closePassword">取消</button><button type="button" class="primary" :disabled="busy||!passwordForm.code" @click="submitPassword">{{ busy?'提交中…':'确认' }}</button></template></BaseDialog>
    <BaseDialog :open="allocationDialog" title="转入 Token 钱包" description="该操作单向且不可直接转回资金钱包。" :busy="busy" @close="closeAllocation"><form class="dialogForm" @submit.prevent="submitAllocation"><label>转入金额（USD）<input v-model.trim="allocationForm.amount" autofocus class="input" type="number" min="0.01" step="0.01" placeholder="0.00" /></label><label>支付密码<input v-model="allocationForm.pin" class="input" type="password" inputmode="numeric" autocomplete="off" maxlength="6" @input="allocationForm.pin=digits(allocationForm.pin)" /></label></form><template #footer><button type="button" class="secondary" :disabled="busy" @click="closeAllocation">取消</button><button type="button" class="primary" :disabled="busy||!allocationForm.amount" @click="submitAllocation">确认转入</button></template></BaseDialog>
    <BaseDialog :open="withdrawalDialog" title="申请人工提现" description="请输入希望通过支付宝收到的人民币金额，系统会按当前汇率扣减资金钱包中的美元。" :busy="busy" @close="closeWithdrawal"><form class="dialogForm" @submit.prevent="submitWithdrawal"><label>到账金额（CNY）<input v-model.trim="withdrawalForm.amount" autofocus class="input" type="number" :min="summary?.withdrawal_min_amount || '0.01'" :max="summary?.withdrawal_max_amount" step="0.01" placeholder="0.00" /></label><div class="conversionBox"><span>当前汇率：1 USD = {{ cny(withdrawalRate) }}</span><strong>预计扣减 {{ usd(withdrawalWalletAmount) }}</strong><small>最终冻结金额按提交时的汇率计算，并记录在提现单中。</small></div><label>收款账号类型<select v-model="withdrawalForm.accountKind"><option value="alipay_id">支付宝号 / 邮箱</option><option value="mobile">支付宝绑定手机号</option></select></label><label>支付宝账号或手机号<input v-model.trim="withdrawalForm.accountValue" class="input" autocomplete="off" maxlength="128" /></label><label>收款人真实姓名<input v-model.trim="withdrawalForm.recipientName" class="input" autocomplete="off" maxlength="64" /></label><label>支付密码<input v-model="withdrawalForm.pin" class="input" type="password" inputmode="numeric" autocomplete="off" maxlength="6" @input="withdrawalForm.pin=digits(withdrawalForm.pin)" /></label><p class="formHint">请核对到账人民币金额、姓名与支付宝实名信息。提交后对应美元将立即冻结。</p></form><template #footer><button type="button" class="secondary" :disabled="busy" @click="closeWithdrawal">取消</button><button type="button" class="primary" :disabled="busy||!withdrawalForm.amount||!withdrawalForm.accountValue||!withdrawalForm.recipientName" @click="submitWithdrawal">提交提现</button></template></BaseDialog>
  </UserShell>
</template>

<style scoped>
.walletGrid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:18px}.balanceCard{min-height:250px;padding:24px;border-radius:20px;color:#fff;box-shadow:0 18px 38px rgba(20,83,160,.18)}.balanceCard.cash{background:linear-gradient(145deg,#176fdf,#0b51b8)}.balanceCard.token{background:linear-gradient(145deg,#7250d8,#4d32a5)}.cardIcon{width:44px;height:44px;margin-bottom:22px;border-radius:13px;display:grid;place-items:center;background:rgba(255,255,255,.16)}.balanceCard>span{display:block;color:rgba(255,255,255,.76);font-size:13px}.balanceCard>strong{display:block;margin:5px 0 7px;font-size:36px}.balanceCard>small{color:rgba(255,255,255,.72)}.cardActions{margin-top:24px;display:flex;flex-wrap:wrap;gap:10px}.lightButton{min-height:40px;border:1px solid rgba(255,255,255,.28);border-radius:10px;padding:0 15px;display:inline-flex;align-items:center;justify-content:center;gap:6px;color:#fff;background:rgba(255,255,255,.13);font-weight:700;text-decoration:none}.lightButton:hover:not(:disabled){background:rgba(255,255,255,.22)}.lightButton:disabled{opacity:.48;cursor:not-allowed}.oneWay{margin-top:16px;display:flex;gap:7px;align-items:center;color:rgba(255,255,255,.78);font-size:13px}.securityRow{display:flex;align-items:center;justify-content:space-between;gap:20px}.securityTitle{display:flex;align-items:center;gap:9px}.securityRow p{margin:8px 0 0;color:#627796;font-size:13px}.securityActions{display:flex;gap:9px;flex:none}.emptyText{padding:26px;color:#7185a0;text-align:center}.amountIn{color:#15805e;font-weight:700}.amountOut{color:#bd4545;font-weight:700}.rateText{display:block;margin-top:3px;color:#7185a0;font-weight:400}.mono{font-family:ui-monospace,SFMono-Regular,Consolas,monospace}.dialogForm{display:grid;gap:16px}.dialogForm label{display:grid;gap:7px;color:#405878;font-size:13px;font-weight:700}.codeRow{display:grid;grid-template-columns:1fr auto;gap:9px}.conversionBox{padding:13px 15px;border:1px solid #d7e5f4;border-radius:10px;display:grid;gap:4px;color:#526985;background:#f5f9ff;font-size:13px}.conversionBox strong{color:#145fbd;font-size:18px}.conversionBox small{color:#7185a0}.formHint{margin:0;color:#7185a0;font-size:12px;line-height:1.55}#wallet-transactions{scroll-margin-top:92px}
:global(:root[data-theme="dark"] .securityRow p),:global(:root[data-theme="dark"] .formHint),:global(:root[data-theme="dark"] .emptyText),:global(:root[data-theme="dark"] .rateText){color:#a7b9cf}:global(:root[data-theme="dark"] .dialogForm label){color:#c8d7e9}:global(:root[data-theme="dark"] .conversionBox){border-color:#38506d;color:#b9c9dd;background:#1b2b40}:global(:root[data-theme="dark"] .conversionBox strong){color:#80b6ff}:global(:root[data-theme="dark"] .conversionBox small){color:#a7b9cf}:global(:root[data-theme="dark"] .amountIn){color:#75d8b7}:global(:root[data-theme="dark"] .amountOut){color:#ff9b9b}
@media(max-width:760px){.walletGrid{grid-template-columns:1fr}.securityRow{align-items:stretch;flex-direction:column}.securityActions{flex-wrap:wrap}.securityActions button{flex:1}.balanceCard{min-height:215px}.table{min-width:720px}}@media(max-width:420px){.cardActions{flex-direction:column}.lightButton{width:100%}.codeRow{grid-template-columns:1fr}.balanceCard>strong{font-size:31px}}
</style>
