<template>
  <AppLayout>
    <div class="space-y-4">
      <template v-if="mode === 'overview'">
        <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-5">
          <div v-for="item in statCards" :key="item.label" class="card p-4"><p class="text-sm text-gray-500 dark:text-gray-400">{{ item.label }}</p><strong class="mt-2 block text-2xl text-gray-900 dark:text-white">{{ item.value }}</strong></div>
        </div>
      </template>

      <template v-else>
        <div class="card p-4"><div class="flex flex-wrap items-center gap-3"><select v-model="statusFilter" class="input w-52" :aria-label="t('admin.trading.columns.status')" @change="loadList(1)"><option value="">{{ t('admin.trading.allStatuses') }}</option><option v-for="status in statuses" :key="status" :value="status">{{ statusLabel(status) }}</option></select><button type="button" class="btn btn-secondary" :disabled="loading" @click="loadList(page)"><Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />{{ t('admin.trading.refresh') }}</button></div></div>
        <div class="card overflow-hidden">
          <div v-if="loading" class="p-12 text-center text-sm text-gray-500 dark:text-gray-400">{{ t('common.loading') }}</div>
          <div v-else-if="!items.length" class="p-12 text-center text-sm text-gray-500 dark:text-gray-400">{{ t(mode === 'listings' ? 'admin.trading.emptyListings' : 'admin.trading.emptyOrders') }}</div>
          <div v-else class="overflow-x-auto">
            <table class="min-w-full divide-y divide-gray-200 dark:divide-dark-600">
              <thead class="bg-gray-50 dark:bg-dark-800"><tr><th v-for="column in columns" :key="column" class="px-4 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-400">{{ column }}</th></tr></thead>
              <tbody class="divide-y divide-gray-100 bg-white dark:divide-dark-700 dark:bg-dark-900">
                <tr v-for="item in items" :key="item.id">
                  <template v-if="mode === 'listings'">
                    <td class="px-4 py-3 text-sm text-gray-600 dark:text-gray-300">{{ formatTime(asListing(item).created_at) }}</td><td class="px-4 py-3 font-mono text-xs">{{ asListing(item).listing_no.slice(0,12) }}</td><td class="px-4 py-3 text-sm">#{{ asListing(item).seller_user_id }} · {{ asListing(item).seller_display }}</td><td class="px-4 py-3 text-sm">{{ amount(asListing(item).total_quantity) }}</td><td class="px-4 py-3 text-sm">{{ amount(asListing(item).available_quantity) }}</td><td class="px-4 py-3 text-sm">{{ usd(asListing(item).unit_price_usd) }}</td><td class="px-4 py-3"><span :class="statusClass(asListing(item).status)" class="rounded-full px-2.5 py-1 text-xs font-medium">{{ statusLabel(asListing(item).status) }}</span></td><td class="px-4 py-3"><button v-if="asListing(item).status === 'ACTIVE'" type="button" class="btn btn-danger px-3 py-1.5 text-xs" @click="openRemove(asListing(item))">{{ t('admin.trading.remove') }}</button><span v-else>—</span></td>
                  </template>
                  <template v-else>
                    <td class="px-4 py-3 text-sm text-gray-600 dark:text-gray-300">{{ formatTime(asOrder(item).created_at) }}</td><td class="px-4 py-3 font-mono text-xs">{{ asOrder(item).order_no.slice(0,12) }}</td><td class="px-4 py-3 text-sm">#{{ asOrder(item).buyer_user_id }}</td><td class="px-4 py-3 text-sm">#{{ asOrder(item).seller_user_id }}</td><td class="px-4 py-3 text-sm">{{ amount(asOrder(item).quantity) }}</td><td class="px-4 py-3 text-sm">{{ usd(asOrder(item).gross_amount_usd) }}<small class="block text-gray-500">{{ t('admin.trading.columns.fee') }} {{ usd(asOrder(item).seller_fee_usd) }}</small></td><td class="px-4 py-3 text-sm">{{ paymentLabel(asOrder(item).payment_method) }}</td><td class="px-4 py-3"><span :class="statusClass(asOrder(item).status)" class="rounded-full px-2.5 py-1 text-xs font-medium">{{ statusLabel(asOrder(item).status) }}</span></td><td class="px-4 py-3"><button type="button" class="btn btn-secondary px-3 py-1.5 text-xs" @click="openDetail(asOrder(item).id)">{{ t('admin.trading.detail') }}</button></td>
                  </template>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
        <Pagination v-if="total > 0" :page="page" :total="total" :page-size="pageSize" @update:page="loadList" />
      </template>
    </div>

    <BaseDialog :show="removeOpen" :title="t('admin.trading.removeTitle')" @close="closeRemove">
      <div class="space-y-4"><p class="text-sm text-amber-700 dark:text-amber-300">{{ t('admin.trading.confirmSensitive') }}</p><label class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('admin.trading.removeReason') }}<textarea v-model.trim="removeReason" class="input mt-2 min-h-24 w-full" :placeholder="t('admin.trading.removePlaceholder')"></textarea></label><div class="flex justify-end gap-2"><button type="button" class="btn btn-secondary" :disabled="busy" @click="closeRemove">{{ t('common.cancel') }}</button><button type="button" class="btn btn-danger" :disabled="busy || !removeReason" @click="removeListing">{{ t('admin.trading.confirmRemove') }}</button></div></div>
    </BaseDialog>

    <BaseDialog :show="detailOpen" :title="t('admin.trading.events')" width="wide" @close="detailOpen = false">
      <div v-if="detail" class="space-y-4"><div class="grid gap-3 rounded-lg bg-gray-50 p-4 text-sm dark:bg-dark-800 sm:grid-cols-3"><div><span class="text-gray-500">{{ t('admin.trading.columns.order') }}</span><p class="font-mono text-xs">{{ detail.order_no }}</p></div><div><span class="text-gray-500">{{ t('admin.trading.columns.amount') }}</span><p>{{ usd(detail.gross_amount_usd) }}</p></div><div><span class="text-gray-500">{{ t('admin.trading.columns.status') }}</span><p>{{ statusLabel(detail.status) }}</p></div></div><div v-if="!detail.events.length" class="py-8 text-center text-sm text-gray-500">{{ t('admin.trading.noEvents') }}</div><div v-else class="max-h-96 space-y-2 overflow-y-auto"><div v-for="event in detail.events" :key="event.id" class="rounded-lg border border-gray-200 p-3 text-sm dark:border-dark-600"><div class="flex flex-wrap justify-between gap-2"><strong>{{ event.event_type }}</strong><span class="text-xs text-gray-500">{{ formatTime(event.created_at) }}</span></div><p class="mt-1 text-xs text-gray-500">{{ event.actor_role }}{{ event.actor_user_id ? ` #${event.actor_user_id}` : '' }}</p><pre v-if="Object.keys(event.detail).length" class="mt-2 overflow-x-auto whitespace-pre-wrap text-xs text-gray-600 dark:text-gray-300">{{ JSON.stringify(event.detail, null, 2) }}</pre></div></div></div>
    </BaseDialog>
    <TotpStepUpDialog :controller="stepUp" />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import tradingAPI, { type TradingListing, type TradingOrder, type TradingOrderDetail, type TradingStats } from '@/api/admin/trading'
import { useAppStore } from '@/stores/app'
import { useStepUp, isStepUpCancelled } from '@/composables/useStepUp'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ mode:'overview'|'listings'|'orders' }>()
const { t } = useI18n()
const appStore = useAppStore()
const stepUp = useStepUp()
const loading = ref(false)
const busy = ref(false)
const stats = ref<TradingStats | null>(null)
const items = ref<Array<TradingListing|TradingOrder>>([])
const total = ref(0)
const page = ref(1)
const pageSize = 20
const statusFilter = ref('')
const removeOpen = ref(false)
const removeTarget = ref<TradingListing|null>(null)
const removeReason = ref('')
const detailOpen = ref(false)
const detail = ref<TradingOrderDetail|null>(null)

const mode = computed(() => props.mode)
const statuses = computed(() => mode.value === 'listings' ? ['ACTIVE','CLOSING','SOLD_OUT','CANCELLED','REMOVED'] : ['PENDING_PAYMENT','PROCESSING','COMPLETED','CANCELLED','EXPIRED','FAILED'])
const columns = computed(() => mode.value === 'listings' ? [t('admin.trading.columns.createdAt'),t('admin.trading.columns.listing'),t('admin.trading.columns.seller'),t('admin.trading.columns.quantity'),t('admin.trading.columns.available'),t('admin.trading.columns.price'),t('admin.trading.columns.status'),t('admin.trading.columns.actions')] : [t('admin.trading.columns.createdAt'),t('admin.trading.columns.order'),t('admin.trading.columns.buyer'),t('admin.trading.columns.seller'),t('admin.trading.columns.quantity'),t('admin.trading.columns.amount'),t('admin.trading.columns.payment'),t('admin.trading.columns.status'),t('admin.trading.columns.actions')])
const statCards = computed(() => [{label:t('admin.trading.stats.activeListings'),value:stats.value?.active_listings ?? '—'},{label:t('admin.trading.stats.pendingOrders'),value:stats.value?.pending_orders ?? '—'},{label:t('admin.trading.stats.completedToday'),value:stats.value?.completed_today ?? '—'},{label:t('admin.trading.stats.volumeTotal'),value:usd(stats.value?.volume_total_usd)},{label:t('admin.trading.stats.feesTotal'),value:usd(stats.value?.fees_total_usd)}])

function asListing(item:TradingListing|TradingOrder){return item as TradingListing}
function asOrder(item:TradingListing|TradingOrder){return item as TradingOrder}
function amount(value?:string){return Number(value||0).toFixed(8).replace(/\.?0+$/,'')||'0'}
function usd(value?:string){return `$${amount(value)}`}
function formatTime(value?:string){return value?new Date(value).toLocaleString():'—'}
function statusLabel(status:string){return t(`admin.trading.status.${status}`)}
function statusClass(status:string){if(status==='COMPLETED'||status==='ACTIVE')return'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-300';if(['FAILED','REMOVED','CANCELLED','EXPIRED'].includes(status))return'bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-300';return'bg-amber-100 text-amber-800 dark:bg-amber-900/30 dark:text-amber-300'}
function paymentLabel(value:string){if(value==='cash_wallet')return t('admin.trading.cashWallet');const method=value.replace(/^online:/,'');return t(`payment.methods.${method}`,method)}
function showError(error:unknown,fallback:string){if(isStepUpCancelled(error))return;appStore.showError(extractApiErrorMessage(error,fallback))}

async function loadOverview(){loading.value=true;try{stats.value=await tradingAPI.getStats()}catch(error){showError(error,t('admin.trading.loadFailed'))}finally{loading.value=false}}
async function loadList(next=1){loading.value=true;try{const params={page:next,page_size:pageSize,status:statusFilter.value||undefined};const result=mode.value==='listings'?await tradingAPI.listListings(params):await tradingAPI.listOrders(params);items.value=result.items;total.value=result.total;page.value=result.page}catch(error){showError(error,t('admin.trading.loadFailed'))}finally{loading.value=false}}
function openRemove(item:TradingListing){removeTarget.value=item;removeReason.value='';removeOpen.value=true}
function closeRemove(){if(busy.value)return;removeOpen.value=false;removeTarget.value=null;removeReason.value=''}
async function removeListing(){if(!removeTarget.value||!removeReason.value)return;busy.value=true;try{await stepUp.run(()=>tradingAPI.removeListing(removeTarget.value!.id,removeReason.value));appStore.showSuccess(t('admin.trading.removed'));removeOpen.value=false;removeTarget.value=null;removeReason.value='';await loadList(page.value)}catch(error){showError(error,t('admin.trading.loadFailed'))}finally{busy.value=false}}
async function openDetail(id:number){try{detail.value=await tradingAPI.getOrder(id);detailOpen.value=true}catch(error){showError(error,t('admin.trading.loadFailed'))}}

watch(mode,()=>{statusFilter.value='';items.value=[];if(mode.value==='overview')void loadOverview();else void loadList(1)})
onMounted(()=>{if(mode.value==='overview')void loadOverview();else void loadList()})
</script>
