<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import AppIcon from '@/components/AppIcon.vue'
import StatCard from '@/components/StatCard.vue'
import StateBlock from '@/components/StateBlock.vue'
import OrganizationLimitProgress from './OrganizationLimitProgress.vue'
import OrganizationTrendChart from './OrganizationTrendChart.vue'
import { organizationsApi } from '@/api'
import type { Organization, OrganizationDashboard, OrganizationRankingItem } from '@/types'
import { dateTime, errorMessage, money } from '@/utils/format'

const props = defineProps<{ organization: Organization }>()
const range = ref<'1h' | '24h' | '7d' | '30d'>('7d')
const rangeOptions: Array<'1h' | '24h' | '7d' | '30d'> = ['1h', '24h', '7d', '30d']
const dashboard = ref<OrganizationDashboard | null>(null)
const loading = ref(true), refreshing = ref(false), error = ref('')
const elevated = computed(() => props.organization.role !== 'member')
const qualityText = computed(() => dashboard.value?.current.quality_available ? `${dashboard.value.current.success_rate.toFixed(1)}%` : '暂不可用')
const rangeLabel = computed(() => ({ '1h': '近 1 小时', '24h': '近 24 小时', '7d': '近 7 天', '30d': '近 30 天' }[range.value]))

function comparison(current = 0, previous = 0) {
  if (!previous) return current ? '上一周期无用量' : '与上一周期持平'
  const change = (current - previous) / previous * 100
  return `${change >= 0 ? '↑' : '↓'} ${Math.abs(change).toFixed(1)}% 较上一周期`
}
function formatLatencySeconds(value: number) {
  const seconds = value / 1000
  const digits = seconds >= 10 ? 1 : 2
  return `${seconds.toFixed(digits).replace(/\.?0+$/, '')}s`
}
function alertLink(action: string) { return `/organizations/${props.organization.id}/${action === 'billing' ? 'billing' : action === 'members' ? 'members' : action === 'settings' ? 'settings' : action === 'keys' ? 'keys' : 'usage'}` }
function rankingShare(item: OrganizationRankingItem, items: OrganizationRankingItem[]) { const total = items.reduce((sum, row) => sum + row.actual_cost_usd, 0); return total ? item.actual_cost_usd / total * 100 : 0 }

async function load(silent = false) {
  if (silent) refreshing.value = true
  else loading.value = true
  error.value = ''
  try { dashboard.value = await organizationsApi.dashboard(props.organization.id, range.value) }
  catch (e) { error.value = errorMessage(e) }
  finally { loading.value = false; refreshing.value = false }
}
watch([() => props.organization.id, range], () => load(), { immediate: true })
</script>

<template>
  <section class="cockpitHeader">
    <div><span class="eyebrow">企业运营驾驶舱</span><h1>{{ organization.name }}</h1><p>{{ elevated ? '掌握企业调用健康、消费结构与额度风险。' : '查看你的预算、密钥和调用健康。' }}</p></div>
    <div class="cockpitControls"><div class="rangeSwitch"><button v-for="item in rangeOptions" :key="item" :class="{active:range===item}" @click="range=item">{{ item }}</button></div><button class="secondary refreshButton" :disabled="refreshing" @click="load(true)"><AppIcon name="refresh" :size="17" />刷新</button></div>
  </section>
  <StateBlock v-if="loading" type="loading" title="正在加载运营驾驶舱" />
  <StateBlock v-else-if="error || !dashboard" type="error" :message="error" @retry="load()" />
  <template v-else>
    <div v-if="dashboard.alerts.length" class="cockpitAlerts">
      <RouterLink v-for="alert in dashboard.alerts" :key="alert.id" :to="alertLink(alert.action)" :class="`is-${alert.severity}`"><AppIcon :name="alert.severity==='critical'?'close':'alert'" :size="19"/><span><strong>{{ alert.title }}</strong><small>{{ alert.message }}</small></span><AppIcon name="chevronRight" :size="17"/></RouterLink>
    </div>

    <div class="organizationStats">
      <StatCard :label="`${rangeLabel}请求`" :value="dashboard.current.total_requests.toLocaleString()" icon="usage" tone="blue" :detail="comparison(dashboard.current.total_requests,dashboard.previous.total_requests)" />
      <StatCard :label="`${rangeLabel}消费`" :value="money(dashboard.current.actual_cost_usd)" icon="wallet" tone="green" :detail="comparison(dashboard.current.actual_cost_usd,dashboard.previous.actual_cost_usd)" />
      <StatCard :label="elevated?'企业 Token':'我的 Token'" :value="dashboard.current.total_tokens.toLocaleString()" icon="usage" tone="purple" :detail="`输入 ${dashboard.current.input_tokens.toLocaleString()} / 输出 ${dashboard.current.output_tokens.toLocaleString()}`" />
      <StatCard :label="elevated?'企业密钥':'我的密钥'" :value="dashboard.api_key_count" icon="key" tone="orange" :detail="elevated?`${dashboard.member_count} 位活跃成员`:'当前可见密钥'" />
    </div>

    <div class="healthGrid">
      <article><span>请求成功率</span><strong :class="{muted:!dashboard.current.quality_available}">{{ qualityText }}</strong><small>{{ dashboard.current.quality_available ? `${dashboard.current.failed_requests} 次失败` : '错误日志未开启，不能按 100% 展示' }}</small></article>
      <article><span>P95 延迟</span><strong>{{ dashboard.current.successful_requests ? formatLatencySeconds(dashboard.current.p95_duration_ms) : '--' }}</strong><small>平均 {{ dashboard.current.successful_requests ? `${Math.round(dashboard.current.average_duration_ms)} ms` : '--' }}</small></article>
      <article><span>空间状态</span><strong>{{ organization.status==='active'?'运行正常':'已暂停' }}</strong><small>数据更新于 {{ dateTime(dashboard.collected_at) }}</small></article>
      <article v-if="dashboard.financial"><span>余额可用天数</span><strong>{{ dashboard.financial.analytics.balance_available_days==null?'暂无预测':`${dashboard.financial.analytics.balance_available_days.toFixed(1)} 天` }}</strong><small>近 7 日均 {{ money(dashboard.financial.analytics.average_daily_spend_7d_usd) }}</small></article>
      <article v-else><span>个人预算</span><strong>{{ dashboard.member_budget?.remaining_usd==null?'不限额':money(dashboard.member_budget.remaining_usd) }}</strong><small>当前月剩余</small></article>
    </div>

    <section class="organizationPanel cockpitTrend"><header class="organizationPanelHead"><div><h2>请求与消费趋势</h2><p>成功、失败请求与实际消费同步观察。</p></div><RouterLink class="secondary" :to="`/organizations/${organization.id}/usage`">查看明细</RouterLink></header><OrganizationTrendChart :points="dashboard.trend" :show-failures="dashboard.current.quality_available" /></section>

    <div class="cockpitColumns">
      <section class="organizationPanel"><header class="organizationPanelHead"><div><h2>Top 模型</h2><p>按实际消费排序。</p></div></header><div class="rankingList"><div v-for="item in dashboard.top_models" :key="`${item.id}-${item.name}`"><span><strong>{{ item.name }}</strong><small>{{ item.total_requests }} 次请求</small></span><em><b>{{ money(item.actual_cost_usd) }}</b><i><u :style="{width:`${rankingShare(item,dashboard.top_models)}%`} "/></i></em></div><StateBlock v-if="!dashboard.top_models.length" title="暂无模型用量" /></div></section>
      <section class="organizationPanel"><header class="organizationPanelHead"><div><h2>Top 密钥</h2><p>{{ elevated?'企业密钥消费排行':'我的密钥消费排行' }}。</p></div></header><div class="rankingList"><div v-for="item in dashboard.top_api_keys" :key="item.id"><span><strong>{{ item.name }}</strong><small>{{ item.total_requests }} 次请求</small></span><em><b>{{ money(item.actual_cost_usd) }}</b><i><u :style="{width:`${rankingShare(item,dashboard.top_api_keys)}%`} "/></i></em></div><StateBlock v-if="!dashboard.top_api_keys.length" title="暂无密钥用量" /></div></section>
      <section v-if="elevated" class="organizationPanel"><header class="organizationPanelHead"><div><h2>Top 成员</h2><p>定位主要消费责任人。</p></div></header><div class="rankingList"><div v-for="item in dashboard.top_members" :key="item.id"><span><strong>{{ item.name }}</strong><small>{{ item.total_requests }} 次请求</small></span><em><b>{{ money(item.actual_cost_usd) }}</b><i><u :style="{width:`${rankingShare(item,dashboard.top_members)}%`} "/></i></em></div><StateBlock v-if="!dashboard.top_members.length" title="暂无成员用量" /></div></section>
    </div>

    <section v-if="dashboard.member_budget" class="organizationPanel"><header class="organizationPanelHead"><div><h2>我的月度预算</h2><p>实际生效额度与重置时间。</p></div></header><div class="quotaGrid single"><OrganizationLimitProgress :progress="dashboard.member_budget" /></div></section>
  </template>
</template>

<style scoped>
.cockpitHeader{padding:20px;display:flex;align-items:flex-end;justify-content:space-between;gap:20px;border:1px solid var(--line);border-radius:12px;background:linear-gradient(135deg,rgba(20,105,255,.09),rgba(19,166,173,.05));}.cockpitHeader h1{margin:4px 0;font-size:25px}.cockpitHeader p{margin:0;color:#647b9d}.eyebrow{color:#1469ff;font-size:12px;font-weight:800;letter-spacing:.08em}.cockpitControls{display:flex;align-items:center;gap:9px}.rangeSwitch{padding:3px;display:flex;border:1px solid var(--line);border-radius:9px;background:var(--panel)}.rangeSwitch button{min-width:48px;height:34px;border:0;border-radius:7px;color:#647b9d;background:transparent}.rangeSwitch button.active{color:white;background:#1469ff}.cockpitAlerts{display:grid;gap:8px}.cockpitAlerts a{min-height:54px;padding:10px 14px;display:flex;align-items:center;gap:11px;border:1px solid #f0c978;border-radius:9px;color:#8d5c09;background:#fff8e6}.cockpitAlerts a.is-critical{border-color:#efb6bb;color:#a92a35;background:#fff0f1}.cockpitAlerts span{flex:1;display:grid;gap:2px}.cockpitAlerts small{color:inherit;opacity:.82}.healthGrid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px}.healthGrid article{padding:17px;display:grid;gap:6px;border:1px solid var(--line);border-radius:10px;background:var(--panel)}.healthGrid span,.healthGrid small{color:#7186a6}.healthGrid strong{font-size:21px}.healthGrid strong.muted{color:#7186a6}.cockpitTrend :deep(.organizationTrendChart){padding:12px}.cockpitColumns{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:14px}.rankingList{display:grid}.rankingList>div{padding:14px 18px;display:flex;align-items:center;gap:14px;border-bottom:1px solid var(--line)}.rankingList>div:last-child{border-bottom:0}.rankingList span{min-width:0;flex:1;display:grid;gap:3px}.rankingList strong{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.rankingList small{color:#7186a6}.rankingList em{width:100px;display:grid;gap:5px;text-align:right;font-style:normal}.rankingList i{height:5px;overflow:hidden;border-radius:99px;background:#e7eef7}.rankingList u{height:100%;display:block;border-radius:inherit;background:#1469ff}.quotaGrid{padding:18px;display:grid;grid-template-columns:repeat(5,minmax(180px,1fr));gap:12px;overflow:auto}.quotaGrid.single{grid-template-columns:minmax(260px,480px)}.quotaGrid article{padding:14px;display:grid;gap:13px;border:1px solid var(--line);border-radius:9px}.quotaGrid h3{margin:0;text-transform:capitalize}.refreshButton{min-height:42px}
@media(max-width:1100px){.cockpitColumns{grid-template-columns:1fr 1fr}.healthGrid{grid-template-columns:1fr 1fr}.quotaGrid{grid-template-columns:repeat(3,minmax(180px,1fr))}}
@media(max-width:640px){.cockpitHeader{align-items:stretch;flex-direction:column}.cockpitControls{align-items:stretch;flex-direction:column}.rangeSwitch{display:grid;grid-template-columns:repeat(4,1fr)}.rangeSwitch button{min-width:0}.healthGrid,.cockpitColumns{grid-template-columns:1fr}.cockpitAlerts a{min-height:64px}.quotaGrid,.quotaGrid.single{grid-template-columns:1fr;overflow:visible}.quotaGrid article{min-width:0}}
</style>
