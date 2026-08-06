<template>
  <AppLayout>
    <div class="space-y-4">
      <div class="card p-4">
        <div class="flex flex-wrap items-center gap-3">
          <select v-model="statusFilter" class="input w-48" aria-label="提现状态" @change="loadList(1)">
            <option value="">全部状态</option><option v-for="item in statuses" :key="item" :value="item">{{ statusLabel(item) }}</option>
          </select>
          <button type="button" class="btn btn-secondary" :disabled="loading" @click="loadList(page)"><Icon name="refresh" size="md" :class="loading?'animate-spin':''" />刷新</button>
        </div>
      </div>
      <div class="card overflow-hidden">
        <div v-if="loading" class="p-10 text-center text-sm text-gray-500 dark:text-gray-400">正在加载提现申请…</div>
        <div v-else-if="!items.length" class="p-10 text-center text-sm text-gray-500 dark:text-gray-400">暂无提现申请</div>
        <div v-else class="overflow-x-auto">
          <table class="min-w-full divide-y divide-gray-200 dark:divide-dark-600">
            <thead class="bg-gray-50 dark:bg-dark-800"><tr><th v-for="title in ['申请时间','用户','金额','收款信息','状态','审核/付款人','操作']" :key="title" class="px-4 py-3 text-left text-xs font-medium text-gray-500">{{ title }}</th></tr></thead>
            <tbody class="divide-y divide-gray-100 bg-white dark:divide-dark-700 dark:bg-dark-900"><tr v-for="item in items" :key="item.id"><td class="px-4 py-3 text-sm text-gray-600 dark:text-gray-300">{{ formatTime(item.created_at) }}</td><td class="px-4 py-3 text-sm">#{{ item.user_id }}</td><td class="px-4 py-3 text-gray-900 dark:text-white"><strong>{{ formatWithdrawalAmount(item.amount, item.currency) }}</strong><small v-if="item.currency==='CNY'" class="mt-0.5 block text-xs font-normal text-gray-500">扣减 {{ formatWithdrawalAmount(item.wallet_amount, item.wallet_currency) }}</small></td><td class="px-4 py-3 text-sm text-gray-600 dark:text-gray-300">{{ item.recipient_name_masked }} · {{ item.account_value_masked }}</td><td class="px-4 py-3"><span :class="statusClass(item.status)" class="rounded-full px-2.5 py-1 text-xs font-medium">{{ statusLabel(item.status) }}</span></td><td class="px-4 py-3 text-xs text-gray-500">审核 {{ item.reviewed_by?`#${item.reviewed_by}`:'-' }} / 付款 {{ item.paid_by?`#${item.paid_by}`:'-' }}</td><td class="px-4 py-3"><button type="button" class="btn btn-secondary px-3 py-1.5 text-xs" @click="openDetail(item.id)">处理</button></td></tr></tbody>
          </table>
        </div>
      </div>
      <Pagination v-if="total>0" :page="page" :total="total" :page-size="pageSize" @update:page="loadList" />
    </div>

    <BaseDialog :show="detailOpen" title="人工提现处理" width="wide" @close="closeDetail">
      <div v-if="detail" class="space-y-5">
        <div class="grid gap-3 rounded-lg bg-gray-50 p-4 text-sm dark:bg-dark-800 sm:grid-cols-2 lg:grid-cols-3"><div><span class="text-gray-500">提现单</span><p class="font-mono text-xs text-gray-900 dark:text-white">{{ detail.withdrawal_no }}</p></div><div><span class="text-gray-500">到账金额</span><p class="font-semibold">{{ formatWithdrawalAmount(detail.amount, detail.currency) }}</p><p v-if="detail.currency==='CNY'" class="text-xs text-gray-500">钱包扣减 {{ formatWithdrawalAmount(detail.wallet_amount, detail.wallet_currency) }} · 1 USD = {{ formatWithdrawalAmount(detail.exchange_rate, 'CNY') }}</p></div><div><span class="text-gray-500">状态</span><p>{{ statusLabel(detail.status) }}</p></div><div><span class="text-gray-500">收款账号</span><p>{{ revealed ? revealed.account_value : detail.account_value_masked }}</p></div><div><span class="text-gray-500">收款人</span><p>{{ revealed ? revealed.recipient_name : detail.recipient_name_masked }}</p></div><div class="flex items-end"><button type="button" class="btn btn-secondary text-xs" @click="revealRecipient">二次认证查看完整信息</button></div></div>

        <div v-if="detail.status==='PENDING_REVIEW'" class="rounded-lg border border-gray-200 p-4 dark:border-dark-600"><h3 class="font-medium">审核</h3><textarea v-model="reviewNote" class="input mt-3 min-h-20 w-full" placeholder="审核备注（拒绝时请填写原因）"></textarea><div class="mt-3 flex gap-2"><button type="button" class="btn btn-primary" :disabled="busy" @click="review('approve')">审核通过</button><button type="button" class="btn btn-danger" :disabled="busy" @click="review('reject')">拒绝并解冻</button></div></div>

        <div v-if="detail.status==='APPROVED'" class="rounded-lg border border-blue-200 bg-blue-50 p-4 dark:border-blue-800 dark:bg-blue-950/20"><p class="text-sm text-blue-800 dark:text-blue-300">请先核对完整收款信息，再创建唯一的人工付款尝试。</p><button type="button" class="btn btn-primary mt-3" :disabled="busy" @click="startPayout">二次认证并开始转账</button></div>

        <div v-if="activeAttempt" class="rounded-lg border border-gray-200 p-4 dark:border-dark-600"><div class="flex flex-wrap items-center justify-between gap-2"><div><h3 class="font-medium">付款尝试 {{ activeAttempt.attempt_no }}</h3><p class="text-xs text-gray-500">{{ statusLabel(activeAttempt.status) }} · 已上传 {{ evidence.length }} 份凭证</p></div><label class="btn btn-secondary cursor-pointer text-xs">选择转账凭证<input class="sr-only" type="file" accept="image/jpeg,image/png,image/gif,image/webp,image/bmp,image/tiff,image/avif,image/heic,image/heif,application/pdf,.jpg,.jpeg,.jpe,.jfif,.png,.gif,.webp,.bmp,.tif,.tiff,.avif,.heic,.heif,.pdf" :disabled="busy||evidence.length>=5" @change="uploadEvidence" /></label></div><ul v-if="evidence.length" class="mt-3 space-y-2"><li v-for="file in evidence" :key="file.id" class="flex items-center justify-between rounded bg-gray-50 px-3 py-2 text-xs dark:bg-dark-800"><span>{{ file.original_name }} · {{ fileSize(file.byte_size) }}</span><button type="button" class="text-primary-600 hover:underline dark:text-primary-400" @click="downloadEvidence(file)">下载校验</button></li></ul>
          <div v-if="detail.status==='PROCESSING'||detail.status==='PAYMENT_UNCERTAIN'" class="mt-4 grid gap-3 sm:grid-cols-2"><label class="text-sm">登记状态<select v-model="payoutForm.status" class="input mt-1 w-full"><option value="SUCCEEDED">付款成功</option><option value="FAILED">确认未付款</option><option value="PAYMENT_UNCERTAIN">付款状态不确定</option></select></label><label class="text-sm">支付宝订单号<input v-model.trim="payoutForm.orderNo" class="input mt-1 w-full" :disabled="payoutForm.status!=='SUCCEEDED'" /></label><label class="text-sm">转账时间<input v-model="payoutForm.transferredAt" class="input mt-1 w-full" type="datetime-local" :disabled="payoutForm.status!=='SUCCEEDED'" /></label><label class="text-sm">备注<input v-model.trim="payoutForm.note" class="input mt-1 w-full" /></label></div><button v-if="detail.status==='PROCESSING'||detail.status==='PAYMENT_UNCERTAIN'" type="button" class="btn btn-primary mt-3" :disabled="busy" @click="completePayout">二次认证并提交付款结果</button>
        </div>

        <div><h3 class="mb-2 font-medium">状态记录</h3><div class="max-h-48 space-y-2 overflow-y-auto"><div v-for="event in detail.events" :key="event.id" class="rounded border border-gray-100 px-3 py-2 text-xs dark:border-dark-700"><span>{{ statusLabel(event.from_status||'') }} → {{ statusLabel(event.to_status) }}</span><span class="ml-3 text-gray-500">{{ formatTime(event.created_at) }} · {{ event.actor_role }}{{ event.actor_user_id?` #${event.actor_user_id}`:'' }}</span><p v-if="event.note" class="mt-1 text-gray-600 dark:text-gray-300">{{ event.note }}</p></div></div></div>
      </div>
    </BaseDialog>
    <TotpStepUpDialog :controller="stepUp" />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import { useAppStore } from '@/stores/app'
import { useStepUp, isStepUpCancelled } from '@/composables/useStepUp'
import financeAPI, { type Evidence, type PayoutAttempt, type Withdrawal, type WithdrawalDetail } from '@/api/admin/finance'
import { extractApiErrorMessage } from '@/utils/apiError'

const appStore=useAppStore();const stepUp=useStepUp();const loading=ref(false);const busy=ref(false);const items=ref<Withdrawal[]>([]);const total=ref(0);const page=ref(1);const pageSize=20;const statusFilter=ref('');const detailOpen=ref(false);const detail=ref<WithdrawalDetail|null>(null);const revealed=ref<{account_value:string;recipient_name:string}|null>(null);const reviewNote=ref('');const evidence=ref<Evidence[]>([]);const payoutForm=reactive({status:'SUCCEEDED' as 'SUCCEEDED'|'FAILED'|'PAYMENT_UNCERTAIN',orderNo:'',transferredAt:'',note:''})
const statuses=['PENDING_REVIEW','APPROVED','PROCESSING','PAYMENT_UNCERTAIN','SUCCEEDED','FAILED','REJECTED','CANCELLED']
const activeAttempt=computed<PayoutAttempt|null>(()=>detail.value?.payout_attempts.at(-1)||null)
function formatWithdrawalAmount(value:string,currency:string){const amount=Number(value).toFixed(2);if(currency==='CNY')return `¥${amount}`;if(currency==='USD')return `$${amount}`;return `${currency} ${amount}`}function formatTime(v?:string){return v?new Date(v).toLocaleString():'-'}function fileSize(v:number){return v>1024*1024?`${(v/1024/1024).toFixed(1)} MB`:`${Math.ceil(v/1024)} KB`}
function statusLabel(v:string){return ({'':'开始',PENDING_REVIEW:'待审核',APPROVED:'已通过',PROCESSING:'转账中',PAYMENT_UNCERTAIN:'付款待确认',SUCCEEDED:'付款成功',FAILED:'确认未付款',REJECTED:'已拒绝',CANCELLED:'已取消'} as Record<string,string>)[v]||v}
function statusClass(v:string){if(v==='SUCCEEDED')return'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-300';if(['FAILED','REJECTED','CANCELLED'].includes(v))return'bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-300';return'bg-yellow-100 text-yellow-800 dark:bg-yellow-900/30 dark:text-yellow-300'}
function showError(error:unknown){if(isStepUpCancelled(error))return;appStore.showError(extractApiErrorMessage(error,'操作失败，请稍后重试'))}
async function loadList(next=1){loading.value=true;try{const result=await financeAPI.list({page:next,page_size:pageSize,status:statusFilter.value||undefined});items.value=result.items;total.value=result.total;page.value=result.page}catch(error){showError(error)}finally{loading.value=false}}
async function openDetail(id:number){try{detail.value=await financeAPI.get(id);detailOpen.value=true;revealed.value=null;reviewNote.value='';await loadEvidence()}catch(error){showError(error)}}
function closeDetail(){detailOpen.value=false;detail.value=null;revealed.value=null;evidence.value=[];payoutForm.orderNo='';payoutForm.note='';payoutForm.transferredAt=''}
async function refreshDetail(){if(!detail.value)return;detail.value=await financeAPI.get(detail.value.id);await loadEvidence();await loadList(page.value)}
async function review(decision:'approve'|'reject'){if(!detail.value)return;busy.value=true;try{detail.value=await stepUp.run(()=>financeAPI.review(detail.value!.id,decision,reviewNote.value));appStore.showSuccess(decision==='approve'?'审核已通过':'已拒绝并解冻资金');await loadList(page.value)}catch(error){showError(error)}finally{busy.value=false}}
async function revealRecipient(){if(!detail.value)return;try{revealed.value=await stepUp.run(()=>financeAPI.reveal(detail.value!.id))}catch(error){showError(error)}}
async function startPayout(){if(!detail.value)return;busy.value=true;try{await stepUp.run(()=>financeAPI.startPayout(detail.value!.id));appStore.showSuccess('付款尝试已创建');await refreshDetail()}catch(error){showError(error)}finally{busy.value=false}}
async function loadEvidence(){if(!detail.value||!activeAttempt.value){evidence.value=[];return}try{evidence.value=await financeAPI.listEvidence(detail.value.id,activeAttempt.value.id)}catch(error){showError(error)}}
async function uploadEvidence(event:Event){const input=event.target as HTMLInputElement;const file=input.files?.[0];if(!file||!detail.value||!activeAttempt.value)return;busy.value=true;try{await stepUp.run(()=>financeAPI.uploadEvidence(detail.value!.id,activeAttempt.value!.id,file));appStore.showSuccess('转账凭证已上传');await refreshDetail()}catch(error){showError(error)}finally{busy.value=false;input.value=''}}
async function downloadEvidence(file:Evidence){try{const response=await stepUp.run(()=>financeAPI.downloadEvidence(file.id));const url=URL.createObjectURL(response.data);const link=document.createElement('a');link.href=url;link.download=file.original_name;link.click();URL.revokeObjectURL(url)}catch(error){showError(error)}}
async function completePayout(){if(!detail.value||!activeAttempt.value)return;if(payoutForm.status==='SUCCEEDED'&&(!payoutForm.orderNo||!payoutForm.transferredAt||!evidence.value.length)){appStore.showError('付款成功必须填写支付宝订单号、转账时间并上传至少一份凭证');return}busy.value=true;try{await stepUp.run(()=>financeAPI.completePayout(detail.value!.id,activeAttempt.value!.id,{status:payoutForm.status,alipay_order_no:payoutForm.orderNo||undefined,transferred_at:payoutForm.transferredAt?new Date(payoutForm.transferredAt).toISOString():undefined,note:payoutForm.note||undefined}));appStore.showSuccess('付款结果已登记');await refreshDetail()}catch(error){showError(error)}finally{busy.value=false}}
onMounted(()=>{void loadList()})
</script>
